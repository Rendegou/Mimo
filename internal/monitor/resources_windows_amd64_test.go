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
	targets := []WatchTarget{{Name: "x"}, {PID: 42, Created: next.MemoryTop[0].Created}, {PID: 42, TID: 77, Created: 123}, {PID: 42, TID: 77, Created: 124}}
	values := r.Watch(targets, details.CapturedMS)
	if len(values) != 4 || values[0].Count != 1 || values[1].Count != 1 || values[2].CPU == nil || *values[2].CPU != 2.5 || values[3].Count != 0 || r.Watch(targets, details.CapturedMS-1) != nil {
		t.Fatalf("watch identity or time mismatch: %+v", values)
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

func TestWatchGroupAndReusedProcess(t *testing.T) {
	now := time.Now()
	r := ResourceSampler{last: now, threadTotal: 1000, processes: map[uint32]processReading{
		42: {name: "Browser.exe", created: 22, bytes: 400, delta: 40},
		43: {name: "browser.exe", created: 23, delta: 10},
		44: {name: "browser.exe", created: 24, bytes: 100, delta: -1},
		45: {name: "other.exe", created: 25, delta: 0},
	}}
	v := r.Watch([]WatchTarget{
		{Name: "BROWSER.EXE"}, {PID: 42, Created: 21}, {PID: 42, Created: 22},
		{PID: 44, Created: 24}, {PID: 45, Created: 25},
	}, now.UnixMilli())
	if v[0].Bytes == nil || *v[0].Bytes != 500 || v[1].Bytes != nil || *v[2].Bytes != 400 || *v[3].Bytes != 100 {
		t.Fatal("watch memory mismatch", v)
	}
	if v[0].Count != 3 || *v[0].CPU != 5 || v[1].Count != 0 || v[1].CPU != nil || *v[2].CPU != 4 || v[3].CPU != nil || v[3].Count != 1 || *v[4].CPU != 0 {
		t.Fatalf("group, recycled, baseline and idle values: %+v", v)
	}
}

func TestProcessMetricRankingAndWatch(t *testing.T) {
	r := ResourceSampler{prev: map[threadKey]uint64{}, next: map[threadKey]uint64{}}
	start := time.Now()
	take := func(n int, created, read, write uint64) ResourceSample {
		b := ntTestRecord()
		binary.LittleEndian.PutUint64(b[32:], created)
		binary.LittleEndian.PutUint64(b[232:], read)
		binary.LittleEndian.PutUint64(b[240:], write)
		var s ResourceSample
		r.reduce(&s, b, 1000+uint64(n)*100, start.Add(time.Duration(n)*500*time.Millisecond))
		return s
	}
	if s := take(0, 1, 100, 500); s.IOReadTop != nil || len(s.ThreadCountTop) != 1 || s.ThreadCountTop[0].Value != 1 {
		t.Fatal(s)
	}
	s := take(1, 1, 200, 550)
	if len(s.IOReadTop) != 1 || len(s.IOWriteTop) != 1 || s.IOReadTop[0].Value != 200 || s.IOWriteTop[0].Value != 100 {
		t.Fatal(s)
	}
	for _, v := range r.Watch([]WatchTarget{{Name: "x"}, {PID: 42, Created: 1}}, r.last.UnixMilli()) {
		if v.ThreadCount == nil || *v.ThreadCount != 1 || v.IORead == nil || *v.IORead != 200 || v.IOWrite == nil || *v.IOWrite != 100 {
			t.Fatal(v)
		}
	}
	if s := take(2, 1, 1, 0); len(s.IOReadTop) != 0 || len(s.IOWriteTop) != 0 {
		t.Fatal("counter rollback")
	}
	if s := take(3, 2, 100, 500); len(s.IOReadTop) != 0 || len(s.IOWriteTop) != 0 {
		t.Fatal("PID reuse")
	}
	var top []ProcessMetric
	for i := 1; i <= 50; i++ {
		top = addMetric(top, uint32(i), processReading{}, float64(i))
	}
	if len(top) != DashboardLimit || top[0].Value != 50 || top[len(top)-1].Value != 51-DashboardLimit {
		t.Fatal(top)
	}
}
