package monitor

import (
	"encoding/binary"
	"math"
	"testing"
	"time"
)

func TestThreadIdentityAndWorkingSet(t *testing.T) {
	r := ResourceSampler{prev: map[threadKey]uint64{}, next: map[threadKey]uint64{}}
	now := time.Now()
	snapshot := func(second int, creation, cpu uint64) ResourceSample {
		b := ntTestRecord()
		binary.LittleEndian.PutUint64(b[144:], 123456)
		th := b[processHeaderSize:]
		binary.LittleEndian.PutUint64(th, cpu)
		binary.LittleEndian.PutUint64(th[16:], creation)
		binary.LittleEndian.PutUint32(th[48:], 77)
		r.native.buf = b
		r.native.used = uint32(len(b))
		var s ResourceSample
		r.reduce(&s, b, uint64(second+1)*1000, now.Add(time.Duration(second)*time.Second))
		return s
	}
	first := snapshot(0, 123, 100)
	if first.ThreadTop != nil || len(first.MemoryTop) != 1 || first.MemoryTop[0].Bytes != 123456 {
		t.Fatalf("baseline %+v", first)
	}
	next := snapshot(1, 123, 125)
	details, ok := r.CurrentThreads()
	if !ok || len(details.Rows) != 1 || details.Rows[0].Delta != 25 || details.Names[42] != "X" || details.Total != 1000 {
		t.Fatalf("unexpected thread details %+v", details)
	}
	if len(next.ThreadTop) != 1 || next.ThreadTop[0].TID != 77 || next.ThreadTop[0].PID != 42 || next.ThreadTop[0].CPU != 2.5 {
		t.Fatalf("delta %+v", next)
	}
	if got := snapshot(2, 124, 190); len(got.ThreadTop) > 0 {
		t.Fatal("attributed recycled TID")
	}
	if current, ok := r.CurrentThreads(); !ok || current.Rows[0].Delta != -1 || details.Rows[0].Delta != 25 {
		t.Fatal("recycled TID received a CPU value or changed frozen details")
	}
	if got := snapshot(3, 124, 100); len(got.ThreadTop) > 0 {
		t.Fatal("counter rollback")
	}
	if got := snapshot(6, 124, 160); got.ThreadTop != nil {
		t.Fatal("gap became valid")
	}
	if _, ok := r.CurrentThreads(); ok {
		t.Fatal("thread details survived a gap")
	}
	var partial ResourceSample
	r.reduce(&partial, []byte{1}, 8000, now.Add(7*time.Second))
	if partial.MemoryTop != nil || snapshot(8, 124, 250).ThreadTop != nil {
		t.Fatal("invalid snapshot retained stale baseline")
	}
}

func TestUnavailableSensorValue(t *testing.T) {
	for _, n := range []float64{-1, math.Inf(1), math.NaN()} {
		if reading(n) != nil {
			t.Fatalf("accepted %v", n)
		}
	}
	if v := reading(0); v == nil || *v != 0 {
		t.Fatal("lost valid zero")
	}
}

func TestResourceCapture(t *testing.T) {
	if testing.Short() {
		t.Skip("native capture")
	}
	r := NewResourceSampler()
	defer r.Close()
	first := r.Capture()
	if first.MemoryTotal == nil || first.MemoryUsed == nil || *first.MemoryUsed > *first.MemoryTotal || len(first.MemoryTop) == 0 {
		t.Fatal("system or process memory unavailable")
	}
	if first.ReadBPS != nil || first.ThreadTop != nil {
		t.Fatal("missing baseline was filled")
	}
	time.Sleep(time.Second)
	next := r.Capture()
	if next.ThreadTop == nil {
		t.Fatal("thread counters not initialized")
	}
	for i, v := range next.ThreadTop {
		if v.CPU <= 0 || v.CPU > 100 || i > 0 && v.CPU > next.ThreadTop[i-1].CPU {
			t.Fatalf("invalid thread rank %+v", v)
		}
	}
}
