// Package backend connects one Windows sampler to in-process desktop views.
// Start once per application. Watch only while a window is visible.
package backend

import (
	"context"
	"sync"
	"sync/atomic"

	monitor "threadsmonitor"
)

var sessions atomic.Uint64

// Status describes the sampler, independently of any selected historical sample.
type Status struct {
	Session        uint64
	Running        bool
	Source         string
	Sequence       uint64 // zero until the first interval
	StartupWarning string
	SampleWarning  string // applies only to Sequence and clears on recovery
	Failure        string // terminal failure, excluding cancellation
}

// Service is safe for concurrent use. Create it with Start and never copy it.
type Service struct {
	sampler monitor.Sampler
	session uint64
	cancel  context.CancelFunc
	done    chan struct{}

	mu       sync.Mutex
	status   Status
	watchers map[chan struct{}]struct{}
}

// Start waits for the initial baseline, not the first full second. Call off
// the UI thread. Cancel ctx or call Close when the application exits.
func Start(ctx context.Context) (*Service, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	s := &Service{
		session: sessions.Add(1), cancel: cancel, done: make(chan struct{}),
		watchers: make(map[chan struct{}]struct{}),
	}
	ready := make(chan error, 1)
	go func() {
		defer cancel()
		started := false
		err := s.sampler.Run(ctx, func(f monitor.Frame, warning error) {
			s.publish(f, warning)
			if !started {
				started = true
				ready <- nil
			}
		})
		s.mu.Lock()
		s.status.Running = false
		if err != nil && ctx.Err() == nil {
			s.status.Failure = err.Error()
		}
		for ch := range s.watchers {
			s.remove(ch)
		}
		s.mu.Unlock()
		close(s.done)
		if !started {
			ready <- err
		}
	}()
	if err := <-ready; err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Service) publish(f monitor.Frame, warning error) {
	var issue string
	if warning != nil {
		issue = warning.Error()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status.Session, s.status.Running = s.session, true
	s.status.Source, s.status.Sequence = f.Source.String(), f.Sequence
	if f.Sequence == 0 {
		s.status.StartupWarning = issue
		return
	}
	s.status.SampleWarning = issue
	for ch := range s.watchers {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

// Watch returns coalesced change hints, not frames. Subscribe before Snapshot.
// Stop is idempotent. Stopping a watcher or the service closes its channel.
func (s *Service) Watch() (changes <-chan struct{}, stop func()) {
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	if s.status.Running {
		s.watchers[ch] = struct{}{}
	} else {
		close(ch)
	}
	s.mu.Unlock()
	return ch, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.remove(ch)
	}
}

// Caller holds mu. Discard pending hints so shutdown is observable immediately.
func (s *Service) remove(ch chan struct{}) {
	if _, ok := s.watchers[ch]; !ok {
		return
	}
	delete(s.watchers, ch)
	select {
	case <-ch:
	default:
	}
	close(ch)
}

// Done closes after the native collection loop has returned.
func (s *Service) Done() <-chan struct{} { return s.done }

// Close stops collection and waits for cleanup. Final history remains readable.
func (s *Service) Close() {
	s.cancel()
	<-s.done
}
