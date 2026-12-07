package backend

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	monitor "github.com/Rendegou/Mimo"
)

func TestWatchCoalescingAndRecovery(t *testing.T) {
	s := &Service{session: 1, watchers: make(map[chan struct{}]struct{})}
	s.publish(monitor.Frame{}, errors.New("fallback"))
	slow, stopSlow := s.Watch()
	fast, stopFast := s.Watch()
	s.publish(frame(1, 20), errors.New("temporary"))
	if st := s.Status(); st.StartupWarning != "fallback" || st.SampleWarning != "temporary" || st.Sequence != 1 {
		t.Fatalf("status: %+v", st)
	}
	<-fast
	for i := uint64(2); i <= 100; i++ {
		s.publish(frame(i, 30), nil)
	}
	if len(slow) != 1 || len(fast) != 1 || s.Status().SampleWarning != "" {
		t.Fatal("unexpected backlog or stale warning")
	}
	stopSlow()
	stopSlow()
	if _, open := <-slow; open {
		t.Fatal("subscriber not closed")
	}
	<-fast
	stopFast()
	if n := testing.AllocsPerRun(1000, func() { s.publish(monitor.Frame{Sequence: 101}, nil) }); n != 0 {
		t.Fatalf("hidden-window publication: %v allocations", n)
	}
}

func TestConcurrentWatchStop(t *testing.T) {
	s := &Service{session: 1, watchers: make(map[chan struct{}]struct{})}
	s.publish(monitor.Frame{}, nil)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 100 {
				ch, stop := s.Watch()
				_ = s.Status()
				stop()
				if _, ok := <-ch; ok {
					t.Error("closed subscriber still active")
					return
				}
			}
		}()
	}
	for seq := uint64(1); seq <= 1000; seq++ {
		s.publish(frame(seq, 1), nil)
	}
	wg.Wait()
	if len(s.watchers) != 0 {
		t.Fatal("leaked subscriptions")
	}
}

func TestRealSamplerLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s, err := Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	slow, stopSlow := s.Watch()
	defer stopSlow()
	changes, stop := s.Watch()
	defer stop()
	live := s.Snapshot()
	if st := s.Status(); !st.Running || st.Session == 0 || st.Session != live.Session || st.Source == "" {
		t.Fatalf("initial status: %+v", st)
	}
	for len(live.Samples) < 2 {
		select {
		case _, ok := <-changes:
			if !ok {
				t.Fatalf("early shutdown: %+v", s.Status())
			}
			s.Refresh(&live)
		case <-ctx.Done():
			t.Fatal("timed out waiting for real samples")
		}
	}
	latest, _ := live.Latest()
	if !latest.Host.Valid || !latest.RankingValid || latest.Processes == 0 || latest.Sequence != uint64(len(live.Samples)) {
		t.Fatalf("unexpected real frame: %+v", latest)
	}
	t.Logf("source=%s samples=%d processes=%d comparable=%d top=%d", latest.Source, len(live.Samples), latest.Processes, latest.Compared, len(latest.Top))
	if len(slow) != 1 {
		t.Fatal("inactive watcher missed change")
	}
	stop()
	if !s.Status().Running {
		t.Fatal("closing window stopped collection")
	}
	cancel()
	select {
	case <-s.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("sampler did not stop")
	}
	s.Close()
	if _, ok := <-slow; ok {
		t.Fatal("shutdown left a subscription open")
	}
	if st := s.Status(); st.Running || st.Failure != "" {
		t.Fatalf("unexpected status: %+v", st)
	}
	after, unsubscribe := s.Watch()
	unsubscribe()
	if _, ok := <-after; ok {
		t.Fatal("watch after shutdown")
	}
	if _, ok := s.Snapshot().Find(live.Session, latest.Sequence); !ok {
		t.Fatal("final snapshot unavailable")
	}
	if _, err := Start(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled startup: %v", err)
	}
}
