package monitor

import (
	"encoding/binary"
	"os"
	"testing"
	"unicode/utf16"
)

// Four required IDs in a deliberately different order, plus two unrelated ones.
func perfFixture(pids ...uint32) []byte {
	le := binary.LittleEndian
	b := make([]byte, 104)
	le.PutUint32(b[4:], 1)
	le.PutUint32(b[52:], 6)
	le.PutUint32(b[64:], 32)
	le.PutUint32(b[68:], 6)
	for i, id := range []uint32{14, 99, 0, 13, 11, 1} {
		le.PutUint32(b[72+4*i:], id)
	}
	le.PutUint32(b[100:], uint32(len(pids)))
	for _, pid := range pids {
		b = le.AppendUint32(b, 24)
		b = le.AppendUint32(b, pid)
		for _, c := range []uint16{'进', '程', ':', '4', '2', 0, 'x', 'y'} {
			b = le.AppendUint16(b, c)
		}
		for i, value := range []uint64{uint64(pid), 0, 1<<34 + 9, 1<<35 + 7, 19, 0} {
			width := uint32(8)
			if i == 0 || i == 4 {
				width = 4
			}
			b = le.AppendUint32(b, width)
			b = le.AppendUint32(b, 16)
			b = le.AppendUint64(b, value)
		}
	}
	le.PutUint32(b, uint32(len(b)))
	le.PutUint32(b[56:], uint32(len(b)-48))
	le.PutUint32(b[96:], uint32(len(b)-96))
	return b
}

func TestPerfReorderedCountersAndTotals(t *testing.T) {
	b := perfFixture(0, 42, ^uint32(0))
	var calls int
	threads, err := walkPerf(b, func(pid uint32, start, cpu uint64, name []byte) {
		calls++
		if pid != 42 || start != 1<<35+7 || cpu != 1<<34+9 || len(name) != 4 || cap(name) != 4 ||
			binary.LittleEndian.Uint16(name) != '进' || binary.LittleEndian.Uint16(name[2:]) != '程' {
			t.Fatalf("bad process %d %d %d %v", pid, start, cpu, name)
		}
	})
	if err != nil || calls != 1 || threads != 19 {
		t.Fatalf("calls=%d threads=%d err=%v", calls, threads, err)
	}
}

func TestPerfInvalidNamePreservesTimes(t *testing.T) {
	for _, s := range []string{"", "x:42", "x:41\x00", ":42\x00", "42\x00", "x:042\x00"} {
		b := perfFixture(42)
		for i, c := range utf16.Encode([]rune(s + "xxxxxxxx"))[:8] {
			binary.LittleEndian.PutUint16(b[112+i*2:], c)
		}
		var calls int
		_, err := walkPerf(b, func(pid uint32, start, cpu uint64, name []byte) {
			calls++
			if name != nil || start == 0 || cpu == 0 || pid != 42 {
				t.Fatal("bad name affected process data")
			}
		})
		if err != nil || calls != 1 {
			t.Fatalf("calls=%d err=%v", calls, err)
		}
	}
}

func TestPerfInvalidLayout(t *testing.T) {
	noVisit := func(uint32, uint64, uint64, []byte) { t.Fatal("invalid row published") }
	missingStart := perfFixture(42)
	clear(missingStart[184:192])
	if _, err := walkPerf(missingStart, noVisit); err == nil {
		t.Fatal("missing process identity accepted")
	}
	for _, tc := range []struct {
		offset int
		value  uint32
	}{
		{0, 1}, {4, 2}, {48, 5}, {52, 4}, {56, 0}, {64, 7}, {64, ^uint32(0)},
		{68, ^uint32(0)}, {72, 88}, {76, 14}, {96, 0}, {100, 0},
		{104, 0}, {104, 17}, {104, ^uint32(0)}, {108, 11},
		{128, 8}, {132, 0}, {132, 23}, {132, ^uint32(0)}, {160, 4}, {176, 4}, {192, 8},
	} {
		b := perfFixture(42)
		binary.LittleEndian.PutUint32(b[tc.offset:], tc.value)
		if _, err := walkPerf(b, noVisit); err == nil {
			t.Errorf("accepted offset %d value %d", tc.offset, tc.value)
		}
	}
	b := perfFixture(42)
	for n := range len(b) {
		if n >= 104 {
			binary.LittleEndian.PutUint32(b, uint32(n))
			binary.LittleEndian.PutUint32(b[56:], uint32(n-48))
			binary.LittleEndian.PutUint32(b[96:], uint32(n-96))
		}
		if _, err := walkPerf(b[:n], noVisit); err == nil {
			t.Errorf("accepted prefix length %d", n)
		}
	}
	for _, tc := range []struct {
		offset int
		value  uint32
	}{{100, 1}, {100, 3}, {200, ^uint32(0)}} {
		b = perfFixture(42, 43)
		binary.LittleEndian.PutUint32(b[tc.offset:], tc.value)
		if _, err := walkPerf(b, func(uint32, uint64, uint64, []byte) {}); err == nil {
			t.Errorf("accepted invalid count at %d", tc.offset)
		}
	}
}

func TestPerfNoAllocations(t *testing.T) {
	b := perfFixture(42)
	if path := os.Getenv("TM_PERF_FIXTURE"); path != "" {
		var err error
		b, err = os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
	}
	var rows, names int
	if n := testing.AllocsPerRun(100, func() {
		rows, names = 0, 0
		threads, err := walkPerf(b, func(_ uint32, _, _ uint64, name []byte) {
			rows++
			if len(name) > 0 {
				names++
			}
		})
		if err != nil || rows == 0 || threads == 0 {
			t.Fatalf("rows=%d threads=%d err=%v", rows, threads, err)
		}
	}); n != 0 {
		t.Fatalf("allocations per walk: %v", n)
	}
	t.Logf("rows=%d names=%d", rows, names)
}
