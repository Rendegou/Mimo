package monitor

import (
	"encoding/binary"
	"sync"
	"testing"
	"time"
	"unicode/utf16"
	"unsafe"
)

func encodedName(s string) []byte {
	var b []byte
	for _, u := range utf16.Encode([]rune(s)) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return b
}

func TestFrameRankingAndIdentity(t *testing.T) {
	var f Frame
	prev := map[uint32]baseline{21: {created: 1, cpu: 999}, 22: {created: 2, cpu: 91}}
	f.compare(prev, 21, 3, 2000, nil) // reused PID
	f.compare(prev, 22, 2, 90, nil)   // regressed counter
	f.compare(prev, 23, 3, 5000, nil) // new process
	for _, pid := range []uint32{6, 5, 4, 3, 2, 1, 7, 8} {
		prev[pid] = baseline{created: 1, cpu: 100}
		cpu := uint64(105)
		if pid == 7 {
			cpu = 109
		}
		if pid == 8 {
			cpu = 100
		}
		name := encodedName("工作.exe")
		f.compare(prev, pid, 1, cpu, name)
		clear(name)
	}
	if f.New != 2 || f.Invalid != 1 || f.Compared != 8 || f.Count != 5 || f.Accounted != 39 {
		t.Fatalf("bad accounting: %+v", f)
	}
	for i, want := range []uint32{7, 1, 2, 3, 4} {
		if p := f.Top[i]; p.PID != want || p.Image() != "工作.exe" || p.Created != 1 {
			t.Errorf("slot %d = %+v", i, p)
		}
	}
}

func TestNameBoundary(t *testing.T) {
	for _, tt := range []struct {
		in, want string
		flags    uint16
	}{
		{"", "", MissingName},
		{"123456789012345678😀", "123456789012345678😀", 0},
		{"1234567890123456789😀", "1234567890123456789", TruncatedName},
		{"123456789012345678901", "12345678901234567890", TruncatedName},
	} {
		var p Process
		p.copyName(encodedName(tt.in))
		if p.Image() != tt.want || p.NameFlags != tt.flags {
			t.Errorf("name %q = %q, flags %d", tt.in, p.Image(), p.NameFlags)
		}
	}
}

func TestHistoryCapacityAgeAndIsolation(t *testing.T) {
	if unsafe.Sizeof(Frame{}) != 408 || unsafe.Sizeof(Process{}) != 64 {
		t.Fatal("history memory budget changed")
	}
	h := new(history)
	for i := 1; i <= 1801; i++ {
		h.append(Frame{Sequence: uint64(i), Elapsed: time.Duration(i) * (time.Second - time.Millisecond)})
	}
	frames := h.snapshot(0)
	if len(frames) != 1800 || frames[0].Sequence != 2 || frames[1799].Sequence != 1801 {
		t.Fatal("incorrect wraparound")
	}
	frames[1799].Sequence = 999
	tail := h.snapshot(1800)
	if len(tail) != 1 || tail[0].Sequence != 1801 {
		t.Fatal("mutable ring leaked or wrong cursor")
	}
	h.append(Frame{Sequence: 1802, Elapsed: 3601 * time.Second})
	if got := h.snapshot(0); len(got) != 1 || got[0].Sequence != 1802 {
		t.Fatal("expired samples survived a long gap")
	}
}

func TestHistoryConcurrentRead(t *testing.T) {
	h := new(history)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := uint64(1); i <= 1000; i++ {
			h.append(Frame{Sequence: i, Total: i})
		}
	}()
	for i := 0; i < 20; i++ {
		for _, f := range h.snapshot(0) {
			if f.Total != f.Sequence {
				t.Fatal("inconsistent frame")
			}
		}
	}
	wg.Wait()
}

func TestSinceRetentionAndTailCapacity(t *testing.T) {
	h := new(history)
	if first, rows := h.since(0); first != 0 || len(rows) != 0 {
		t.Fatal("unexpected initial history")
	}
	for i := uint64(1); i <= 2102; i++ {
		h.append(Frame{Sequence: i, Elapsed: time.Duration(i) * time.Second})
	}
	for _, after := range []uint64{0, 200, 302, 303, 2099, 2100, 2101, 2102, 2999} {
		first, rows := h.since(after)
		start := min(2102, max(302, after))
		if first != 303 || len(rows) != int(2102-start) || cap(rows) != len(rows) {
			t.Fatalf("after %d: oldest %d, len %d, cap %d", after, first, len(rows), cap(rows))
		}
		for i, f := range rows {
			if f.Sequence != start+1+uint64(i) {
				t.Fatalf("bad sequence after %d at %d", after, i)
			}
		}
	}
}
