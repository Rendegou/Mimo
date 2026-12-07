package monitor

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"
)

func TestSystemCPU(t *testing.T) {
	old := counters{100, 300, 20}
	for _, tt := range []struct {
		now         counters
		total, busy uint64
		valid       bool
	}{
		{counters{175, 380, 40}, 100, 25, true},
		{counters{200, 400, 20}, 100, 0, true},
		{counters{100, 360, 60}, 100, 100, true},
		{counters{100, 300, 20}, 0, 0, false},
		{counters{90, 310, 20}, 0, 0, false},
		{counters{130, 320, 20}, 0, 0, false},
		{counters{100, 290, 50}, 0, 0, false},
	} {
		var f Frame
		if oldOK := tt.now.apply(old, &f); oldOK != tt.valid || f.Total != tt.total || f.Busy != tt.busy {
			t.Errorf("%+v: ok=%t total=%d busy=%d", tt.now, oldOK, f.Total, f.Busy)
		}
	}
}

func TestAbsoluteDeadline(t *testing.T) {
	origin := time.Now()
	for tick := uint64(1); tick <= 1800; tick++ {
		offset := deadline(origin, tick).Sub(origin) - time.Duration(tick)*time.Second
		if offset.Abs() > 23*time.Millisecond || tick%60 == 0 && offset != 0 {
			t.Fatalf("tick %d offset %v", tick, offset)
		}
	}
}

func TestSamplerSession(t *testing.T) {
	var s Sampler
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	seen := 0
	err := s.Run(ctx, func(f Frame, err error) {
		seen++
		if err != nil {
			t.Fatalf("frame: %v", err)
		}
		if f.Sequence == 0 {
			if f.Quality != Baseline || len(s.Snapshot(0)) != 0 {
				t.Fatal("invalid initial baseline")
			}
			return
		}
		ids := s.PIDs()
		if len(ids) != int(f.Processes) || !slices.Contains(ids, uint32(os.Getpid())) {
			t.Fatal("PID enumeration incomplete")
		}
		scratch := make([]uint32, 1, len(ids)+1)
		appended := s.AppendPIDs(scratch)
		if len(appended) != len(ids)+1 || &appended[0] != &scratch[0] || appended[0] != 0 {
			t.Fatal("failed to preserve PID buffer and prefix")
		}
		slices.Sort(appended[1:])
		slices.Sort(ids)
		if !slices.Equal(appended[1:], ids) {
			t.Fatal("different PID sets")
		}
		if f.Compared+f.New+f.Invalid != f.Processes || f.Total == 0 || f.Busy > f.Total || f.Quality != 0 {
			t.Fatalf("invalid sample %v", f)
		}
		if latest := s.Snapshot(0); len(latest) != 1 || latest[0] != f {
			t.Fatal("observer and history disagree")
		}
		cancel()
	})
	if !errors.Is(err, context.Canceled) || seen != 2 {
		t.Fatalf("run: %v, observations: %d", err, seen)
	}
	if err = s.Run(ctx, nil); err == nil || errors.Is(err, context.Canceled) {
		t.Fatal("allowed reuse of a completed session")
	}
}

func TestResumeDropsOldDeltas(t *testing.T) {
	var s Sampler
	if _, err := s.initialize(); err != nil {
		t.Fatal(err)
	}
	s.lastTime = time.Now().Add(-time.Minute)
	f, err := s.collect(1, 59)
	if err != nil {
		t.Fatal(err)
	}
	if f.Quality != Gap|Baseline || f.Skipped != 59 || f.Total != 0 || f.Count != 0 || f.New != f.Processes {
		t.Fatalf("gap included stale data: %+v", f)
	}
}
