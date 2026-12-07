package monitor

import (
	"encoding/binary"
	"os"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

func pcwFixture() []byte {
	b := make([]byte, 48+32+64)
	le := binary.LittleEndian
	for off, v := range map[int]uint32{
		0: 144, 4: 16, 8: 1, 16: 128, 20: 32, 24: 1, 32: pcwFields,
		48: 96, 52: 42, 56: 32, 60: 4, 80: 16, 84: 8 << 16, 96: 16, 100: 4<<16 | 11,
		104: 23, 112: 16, 116: 8<<16 | 13, 128: 16, 132: 4<<16 | 14, 136: 42,
	} {
		le.PutUint32(b[off:], v)
	}
	le.PutUint64(b[88:], 1<<39|100)
	le.PutUint64(b[120:], 1<<40|500)
	copy(b[64:], encodedName("测试:42"))
	return b
}

func TestPCWRecord(t *testing.T) {
	b := pcwFixture()
	calls := 0
	verify := func(pid uint32, start, cpu uint64, name []byte) {
		calls++
		if pid != 42 || start != 1<<40|500 || cpu != 1<<39|100 || len(name) != 4 || cap(name) != 4 || binary.LittleEndian.Uint16(name) != '测' {
			t.Fatal("incorrect PCW row")
		}
	}
	n, err := walkPCW(b, verify)
	if err != nil || n != 23 || calls != 1 {
		t.Fatalf("threads %d rows %d err %v", n, calls, err)
	}
	if allocs := testing.AllocsPerRun(100, func() { _, _ = walkPCW(b, verify) }); allocs != 0 {
		t.Fatalf("PCW allocations %f", allocs)
	}
	// The Idle instance must not enter the process ranking.
	clear(b[52:56])
	clear(b[136:140])
	if n, err = walkPCW(b, func(uint32, uint64, uint64, []byte) { t.Fatal("idle row") }); err != nil || n != 0 {
		t.Fatalf("idle threads=%d err=%v", n, err)
	}
}

func TestPCWRejectsDamagedRows(t *testing.T) {
	ignore := func(uint32, uint64, uint64, []byte) {}
	for _, off := range []int{0, 4, 8, 16, 20, 24, 28, 32, 48, 52, 56, 60, 80, 84, 96, 100, 112, 116, 128, 132, 136} {
		b := pcwFixture()
		binary.LittleEndian.PutUint32(b[off:], ^uint32(0))
		if _, err := walkPCW(b, ignore); err == nil {
			t.Errorf("corruption accepted at %d", off)
		}
	}
	b := pcwFixture()
	for n := range len(b) {
		if n >= 48 {
			binary.LittleEndian.PutUint32(b, uint32(n))
			binary.LittleEndian.PutUint32(b[16:], uint32(n-16))
		}
		if _, err := walkPCW(b[:n], ignore); err == nil {
			t.Errorf("truncation accepted at %d", n)
		}
	}
	b = pcwFixture()
	clear(b[120:128])
	if _, err := walkPCW(b, ignore); err == nil {
		t.Error("missing start stamp")
	}
}

func TestSourceSandwich(t *testing.T) {
	self := uint32(os.Getpid())
	before := map[uint32]baseline{self: {7, 60}, 1: {1, 2}, 2: {3, 1}, 3: {2, 1}}
	after := map[uint32]baseline{self: {7, 80}, 1: {1, 3}, 2: {4, 0}}
	valid := map[uint32]baseline{self: {100, 70}, 1: {77, 3}}
	if err := validateRows(before, valid, after); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []map[uint32]baseline{
		{1: {1, 2}}, {self: {100, 70}}, {self: {100, 81}, 1: {77, 3}}, {self: {100, 59}, 1: {77, 2}},
	} {
		if err := validateRows(before, invalid, after); err == nil {
			t.Error("incomplete coverage or inconsistent CPU accepted")
		}
	}
}

func TestMatchesCounterCreation(t *testing.T) {
	var source processSource
	defer source.close()
	_ = source.selectBest()
	if source.kind == SourceNT {
		t.Skip("Process V2 counters unavailable")
	}
	self := uint32(os.Getpid())
	var created uint64
	if _, err := source.read(func(pid uint32, start, _ uint64, _ []byte) {
		if pid == self {
			created = start
		}
	}); err != nil || created == 0 {
		t.Fatalf("sampler has no current creation identity for PID %d: %v", self, err)
	}
	if !MatchesCounterCreation(self, created) || MatchesCounterCreation(self, created+1) {
		t.Fatalf("%s creation identity not distinguished from a stale token", source.kind)
	}
	t.Logf("matched live %s creation identity", source.kind)
}

func TestLiveProcessSources(t *testing.T) {
	for _, kind := range []Source{SourcePCW, SourcePerf} {
		t.Run(kind.String(), func(t *testing.T) {
			p := processSource{kind: kind}
			defer p.close()
			if kind == SourcePCW {
				if !pcwSupported() {
					t.Skip("PCW ABI not enabled on this build")
				}
				if err := p.pcw.open(); err != nil {
					t.Fatal(err)
				}
				p.pcw.buf = make([]byte, 1024)
			} else {
				if err := p.perf.open(); err != nil {
					t.Skipf("Process V2 unavailable: %v", err)
				}
				p.perf.buf = make([]byte, 1024)
			}
			if err := p.validate(); err != nil {
				t.Fatal(err)
			}
			if len(p.pcw.buf) <= 1024 && len(p.perf.buf) <= 1024 {
				t.Fatal("expected buffer growth")
			}
		})
	}
}

func TestPCWFailureDoesNotMixBaselines(t *testing.T) {
	if !pcwSupported() {
		t.Skip("PCW ABI not enabled on this build")
	}
	var s Sampler
	if _, err := s.initialize(); err != nil {
		t.Fatal(err)
	}
	// The null query must fail and trigger NT in the same frame.
	s.source.kind = SourcePCW
	s.source.pcw.buf = make([]byte, 4096)
	f, err := s.collect(1, 0)
	if err == nil || f.Source != SourceNT || f.Quality != Gap|Baseline || f.Processes == 0 || f.New != f.Processes || f.Count != 0 || f.Compared != 0 || f.Accounted != 0 {
		t.Fatalf("failure not isolated: %+v err %v", f, err)
	}
	time.Sleep(50 * time.Millisecond)
	f, err = s.collect(2, 0)
	if err != nil || f.Quality != 0 || f.Compared == 0 || f.Source != SourceNT {
		t.Fatalf("no recovery: %+v err %v", f, err)
	}
}

func TestQoSRestore(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	get := affinityKernel.NewProc("GetThreadInformation")
	if get.Find() != nil {
		t.Skip("no thread QoS API")
	}
	read := func() [3]uint32 {
		v := [3]uint32{1, 0, 0}
		if ok, _, _ := get.Call(affinityThread, 3, uintptr(unsafe.Pointer(&v)), 12); ok == 0 {
			t.Skip("QoS state unavailable")
		}
		return v
	}
	before := read()
	restore := preferHighQoS()
	during := read()
	restore()
	if after := read(); after != before {
		t.Fatalf("QoS not restored: %v -> %v -> %v", before, during, after)
	}
	t.Logf("thread QoS %v -> %v -> %v", before, during, before)
}

func TestMinutePhases(t *testing.T) {
	origin := time.Now()
	seen := map[time.Duration]bool{}
	for i := uint64(1); i <= 60; i++ {
		d := deadline(origin, i)
		off := d.Sub(origin) - time.Duration(i)*time.Second
		if seen[off] || off.Abs() > time.Second/128 || deadline(origin, i+60).Sub(d) != time.Minute {
			t.Fatalf("unbalanced phase %d: %v", i, off)
		}
		seen[off] = true
	}
}
