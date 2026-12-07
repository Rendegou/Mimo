package backend

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"testing"
	"time"

	monitor "github.com/Rendegou/Mimo"
)

func frame(seq uint64, busy uint64) monitor.Frame {
	f := monitor.Frame{
		Sequence: seq, UnixMS: int64(seq) * 1000, Elapsed: time.Duration(seq) * time.Second, Interval: time.Second,
		Source: monitor.SourcePCW, Total: 100, Busy: busy, Accounted: busy,
		Processes: 10, Compared: 8, New: 1, Invalid: 1,
	}
	if busy != 0 {
		f.Count = 1
		f.Top[0] = monitor.Process{PID: 42, Created: 1<<60 + 3, CPU: busy, NameLen: 1, Name: [20]uint16{'测'}, NameFlags: monitor.TruncatedName}
	}
	return f
}

func TestMachinePercentAndIdentity(t *testing.T) {
	f := frame(1, 80)
	f.Total, f.Accounted, f.Top[0].CPU = 320, 100, 20
	s := sample(f)
	p := s.Top[0]
	if s.Host != (Percent{25, true}) || !s.RankingValid || p.CPU != (Percent{6.25, true}) || p.CPUTimeNS != 2000 ||
		s.TopTotal != p.CPU || s.Accounted != (Percent{31.25, true}) || s.Unexplained != (Percent{-6.25, true}) {
		t.Fatalf("machine denominator or signed residual: %+v", s)
	}
	if s.Source != "pcw-v2" || p.Name != "测" || !p.TruncatedName || p.MissingName || p.Created != f.Top[0].Created || p.PID != 42 {
		t.Fatalf("identity: %+v", p)
	}
}

func TestIndependentValidity(t *testing.T) {
	for _, tt := range []struct {
		quality       monitor.Quality
		host, ranking bool
	}{
		{0, true, true},
		{monitor.Baseline, true, false}, // recovery after a process-only failure
		{monitor.ProcessesUnavailable, true, false},
		{monitor.Gap | monitor.Baseline, false, false},
		{monitor.SystemUnavailable, false, true},
		{monitor.SystemUnavailable | monitor.ProcessesUnavailable, false, false},
	} {
		f := frame(1, 40)
		f.Quality = tt.quality
		s := sample(f)
		if s.Host.Valid != tt.host || s.RankingValid != tt.ranking || (len(s.Top) > 0) != tt.ranking ||
			s.Accounted.Valid != (tt.host && tt.ranking) || tt.ranking && s.Top[0].CPU.Valid != tt.host {
			t.Fatalf("quality %d: %+v", tt.quality, s)
		}
	}
	f := frame(1, 0)
	s := sample(f)
	if !s.Host.Valid || !s.RankingValid || len(s.Top) != 0 || !s.TopTotal.Valid {
		t.Fatal("idle confused with missing")
	}
	f.Total, f.Compared = 0, 0
	if s = sample(f); s.Host.Valid || s.RankingValid {
		t.Fatal("absent denominator or comparisons")
	}
}

func TestPeaksAndGaps(t *testing.T) {
	var v View
	if _, ok := v.Latest(); ok {
		t.Fatal("empty latest")
	}
	if _, ok := v.Highest(); ok {
		t.Fatal("empty maximum")
	}
	for i, b := range []int{100, 10, 70, 70, 10, 80, 0, 70, 5, 95, -1, 96, 0, 100} {
		f := frame(uint64(i+1), uint64(max(0, b)))
		if b < 0 {
			f.Quality = monitor.Gap
		}
		v.Samples = append(v.Samples, sample(f))
	}
	v.Samples[2].IntervalNS += 500000 // first peak starts at its left neighbor's wall time
	best, ok := v.Highest()
	if !ok || best.Sequence != 14 {
		t.Fatal("highest should include endpoints and prefer latest")
	}
	peaks := v.Peaks()
	if len(peaks) != 3 || peaks[0].Summit.Sequence != 6 || peaks[1].Summit.Sequence != 8 || peaks[2].Summit.Sequence != 4 || peaks[2].StartUnixMS != 2000 {
		t.Fatalf("peaks: %+v", peaks)
	}
}

func TestMergeFreezeAndResync(t *testing.T) {
	v := View{Session: 7}
	for i := uint64(1); i <= monitor.HistorySize; i++ {
		v.merge(1, []monitor.Frame{frame(i, i%100)})
	}
	frozen := v.Clone()
	v.Samples[0].Top[0].PID = 123
	v.merge(3, []monitor.Frame{frame(monitor.HistorySize+1, 40), frame(monitor.HistorySize+2, 80)})
	if len(v.Samples) != monitor.HistorySize || v.Samples[0].Sequence != 3 {
		t.Fatal("old samples not expired")
	}
	if _, ok := v.Find(7, 1); ok {
		t.Fatal("expired selection moved")
	}
	if _, ok := v.Find(8, monitor.HistorySize+1); ok {
		t.Fatal("session mismatch accepted")
	}
	if s, ok := frozen.Find(7, 1); !ok || s.Top[0].PID != 42 {
		t.Fatal("frozen data mutated")
	}
	v.merge(monitor.HistorySize+402, []monitor.Frame{frame(monitor.HistorySize+402, 20)})
	if len(v.Samples) != 1 || v.Samples[0].Sequence != monitor.HistorySize+402 {
		t.Fatal("lagged reader failed to resync")
	}
	svc := &Service{session: 8}
	svc.Refresh(&v)
	if v.Session != 8 || len(v.Samples) != 0 {
		t.Fatal("stale data survived restart")
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestExportSelectedWindow(t *testing.T) {
	v := View{Session: 3, Samples: []Sample{sample(frame(1, 40)), sample(frame(2, 0))}}
	buf := new(bytes.Buffer)
	if err := v.WriteJSON(buf); err != nil {
		t.Fatal(err)
	}
	var saved struct {
		Version int
		View
	}
	if err := json.Unmarshal(buf.Bytes(), &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Version != 1 || !reflect.DeepEqual(v, saved.View) || !bytes.Contains(buf.Bytes(), []byte(`"Created":"1152921504606846979"`)) {
		t.Fatal("export lost identity or view data")
	}
	if err := v.WriteJSON(brokenWriter{}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("ignored export failure: %v", err)
	}
}
