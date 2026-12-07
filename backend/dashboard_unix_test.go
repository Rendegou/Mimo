//go:build darwin || linux

package backend

import (
	"context"
	m "github.com/Rendegou/Mimo"
	"os"
	"testing"
	"time"
)

func TestNativeSampler(t *testing.T) {
	d, err := StartDashboard(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		status, frames := d.Since(0)
		if len(frames) == 0 {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		f := frames[len(frames)-1]
		s, ok := d.CurrentThreads()
		pid := uint32(os.Getpid())
		if !status.Running || !ok || !f.Host.Valid || f.Host.Value < 0 || f.Host.Value > 100 || f.Resources.MemoryTotal == nil || s.Names[pid] == "" {
			t.Fatalf("invalid sample %+v, self %q", f.Sample, s.Names[pid])
		}
		for _, row := range s.Rows {
			if row.PID != pid || row.Delta < 0 {
				continue
			}
			target := m.WatchTarget{PID: pid, TID: row.TID, Created: row.Created}
			values := d.Watch([]m.WatchTarget{target}, s.CapturedMS)
			if len(values) != 1 || values[0].CPU == nil {
				t.Fatal("cannot follow own thread")
			}
			t.Logf("%s: %d processes, %d threads, capture %d us", f.Source, f.Processes, f.Threads, f.CaptureUS)
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatal("no matching thread with a valid baseline")
}
func TestWatchIdentityAndReset(t *testing.T) {
	d := Dashboard{snapshot: m.ThreadSnapshot{Total: 100, CapturedMS: 1, Names: map[uint32]string{5: "Test"}, ProcessIDs: map[uint32]string{5: "12"}, ProcessDelta: map[uint32]int64{5: 4}, ProcessBytes: map[uint32]uint64{5: 1234}, ProcessIO: map[uint32][2]float64{5: {8, 12}}}}
	v := d.Watch([]m.WatchTarget{{PID: 5, Created: 10}, {Name: "test"}, {PID: 5, Created: 12}}, 1)
	if v[0].IORead != nil || v[1].IORead == nil || *v[1].IORead != 8 || v[2].IOWrite == nil || *v[2].IOWrite != 12 {
		t.Fatal(v)
	}
	if v[0].Bytes != nil || v[1].Bytes == nil || *v[1].Bytes != 1234 || *v[2].Bytes != 1234 {
		t.Fatal(v)
	}
	if v[0].Count != 0 || v[1].CPU == nil || *v[1].CPU != 4 || v[2].Count != 1 || d.Watch(nil, 2) != nil {
		t.Fatal(v)
	}
	if rate(3, 2, 1, true) != nil || rate(1, 3, 2, true) != nil || rate(0, 1, 1, false) != nil {
		t.Fatal("invalid counter delta")
	}
}
