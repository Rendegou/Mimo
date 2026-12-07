package monitor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	qpc = timeKernel32.NewProc("QueryPerformanceCounter")
	qpf = timeKernel32.NewProc("QueryPerformanceFrequency")
)

type counters struct{ idle, kernel, user uint64 }

func performanceTick() uint64 {
	var t uint64
	syscall.SyscallN(qpc.Addr(), uintptr(unsafe.Pointer(&t)))
	return t
}

// Sampler is a single sampling session. Its zero value is ready to run.
// A new session starts with empty history and fresh process identities.
type Sampler struct {
	started           atomic.Bool
	records           history
	source            processSource
	system            systemSource
	mu                sync.RWMutex
	previous, scratch map[uint32]baseline
	last              counters
	validSystem       bool
	lastTime          time.Time
	origin            time.Time
	mask              atomic.Uint64
	frequency         uint64
	parts             atomic.Uint64
}

// LastQueryUS reports wall microseconds spent in the system and process
// queries for the latest collection. Call in the observer to match a frame.
func (s *Sampler) LastQueryUS() (system, processes uint32) {
	v := s.parts.Load()
	return uint32(v >> 32), uint32(v)
}

// Snapshot returns a chronological copy, excluding the initial baseline.
func (s *Sampler) Snapshot(after uint64) []Frame { return s.records.snapshot(after) }

// ReadSince also returns the oldest retained sequence (zero when empty).
// Readers can expire old points even when a long pause evicts the entire ring.
func (s *Sampler) ReadSince(after uint64) (oldest uint64, frames []Frame) {
	return s.records.since(after)
}

// PIDs returns all non-idle PIDs in the most recent valid snapshot.
// The list is empty when the last query failed.
func (s *Sampler) PIDs() []uint32 {
	return s.AppendPIDs(nil)
}

// AppendPIDs appends the same IDs as PIDs to caller-owned scratch storage.
func (s *Sampler) AppendPIDs(ids []uint32) []uint32 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids = slices.Grow(ids, len(s.previous))
	for pid := range s.previous {
		ids = append(ids, pid)
	}
	return ids
}

// AffinityMask is zero when the default scheduling policy is in use.
func (s *Sampler) AffinityMask() uint64 { return s.mask.Load() }

func (c counters) apply(old counters, f *Frame) bool {
	if c.idle < old.idle || c.kernel < old.kernel || c.user < old.user {
		return false
	}
	total := (c.kernel - old.kernel) + (c.user - old.user)
	idle := c.idle - old.idle
	if total == 0 || total < idle {
		return false
	}
	f.Total = total
	f.Busy = total - idle
	return true
}

func (s *Sampler) collect(sequence uint64, skipped uint32) (Frame, error) {
	startTick := performanceTick()
	start := time.Now()
	f := Frame{Sequence: sequence, UnixMS: start.UnixMilli(), Elapsed: start.Sub(s.origin), Skipped: skipped}
	if !s.lastTime.IsZero() {
		f.Interval = start.Sub(s.lastTime)
	}
	wallGap := start.UnixMilli() - s.lastTime.UnixMilli()
	if sequence == 0 {
		f.Quality = Baseline
	} else if skipped > 0 || f.Interval > 2500*time.Millisecond || wallGap > 2500 || wallGap < 0 {
		f.Quality = Gap | Baseline
	}
	s.lastTime = start
	sysStart := performanceTick()
	now, sysErr := s.system.read()
	sysTicks := performanceTick() - sysStart
	if sysErr != nil {
		f.Quality |= SystemUnavailable
	} else if !s.validSystem {
		f.Quality |= Baseline
	} else if f.Quality&Baseline == 0 && !now.apply(s.last, &f) {
		f.Quality |= Gap | Baseline
	}
	s.last = now
	s.validSystem = sysErr == nil

	base := f
	var warning error
	var err error
	var queryTicks uint64
	for {
		clear(s.scratch)
		f.Source = s.source.kind
		f.Threads, err = s.source.read(func(pid uint32, created, cpu uint64, name []byte) {
			f.Processes++
			s.scratch[pid] = baseline{created, cpu}
			if f.Quality&Baseline == 0 && len(s.previous) > 0 {
				f.compare(s.previous, pid, created, cpu, name)
			} else {
				f.New++
			}
		})
		queryTicks += s.source.queryTicks
		if _, hasSelf := s.scratch[uint32(os.Getpid())]; err == nil && (int(f.Processes) != len(s.scratch) || !hasSelf) {
			err = errors.New("missing self or duplicate process ID")
		}
		if err == nil || s.source.kind == SourceNT {
			break
		}
		warning = fmt.Errorf("%s failed, resetting to NT: %w", s.source.kind, err)
		s.source.close()
		f = base
		f.Quality |= Gap | Baseline
		f.Total, f.Busy = 0, 0
	}
	if err != nil {
		clear(s.scratch)
		f.Quality |= ProcessesUnavailable
		f.Processes, f.Compared, f.Invalid, f.New, f.Count, f.Accounted = 0, 0, 0, 0, 0, 0
		f.Top = [TopCount]Process{}
	} else if len(s.previous) == 0 {
		f.Quality |= Baseline
	}
	s.mu.Lock()
	s.previous, s.scratch = s.scratch, s.previous
	s.mu.Unlock()
	s.parts.Store((sysTicks*1_000_000/s.frequency)<<32 | uint64(uint32(queryTicks*1_000_000/s.frequency)))
	f.CaptureUS = uint32((performanceTick() - startTick) * 1_000_000 / s.frequency)
	if sequence > 0 {
		s.records.append(f)
	}
	return f, errors.Join(sysErr, err, warning)
}

// The first frame is checked against the documented self-process API before
// accepting the native structure layout for this build.
func (s *Sampler) initialize() (Frame, error) {
	qpf.Call(uintptr(unsafe.Pointer(&s.frequency)))
	if s.frequency == 0 {
		return Frame{}, errors.New("unavailable performance clock")
	}
	s.mu.Lock()
	s.previous = make(map[uint32]baseline, 1024)
	s.mu.Unlock()
	s.scratch = make(map[uint32]baseline, 1024)
	created, before, err := selfTimes()
	if err != nil {
		return Frame{}, err
	}
	s.origin = time.Now()
	first, err := s.collect(0, 0)
	if err != nil {
		return first, err
	}
	_, after, err := selfTimes()
	if err != nil {
		return first, err
	}
	own, ok := s.previous[uint32(os.Getpid())]
	if !ok || own.created == 0 || s.source.kind == SourceNT && own.created != created || own.cpu < before || own.cpu > after {
		return first, errors.New("process layout self-check failed")
	}
	return first, nil
}

// Cover one 15.625 ms accounting period uniformly every 60 samples. The
// 23-step permutation visits every phase, without reading the current phase
// or steering away from accounting ticks. Each minute ends at zero offset.
func deadline(origin time.Time, tick uint64) time.Time {
	phase := int64(tick%60*23+30)%60 - 30
	jitter := time.Duration(phase) * (time.Second / 64) / 60
	return origin.Add(time.Duration(tick)*time.Second + jitter)
}

// Run samples until ctx is cancelled. The optional observer receives baseline
// sequence zero and each completed frame. It must not block the sampling loop.
// Transient query failures produce explicitly flagged frames, never stale data.
func (s *Sampler) Run(ctx context.Context, observe func(Frame, error)) error {
	if !s.started.CompareAndSwap(false, true) {
		return errors.New("sampler session already started")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	mask, restore, affinityErr := preferPerformanceCores()
	defer restore()
	s.mask.Store(uint64(mask))
	if mask != 0 {
		restoreQoS := preferHighQoS()
		defer restoreQoS()
	}
	sourceErr := s.source.selectBest()
	defer s.source.close()
	first, err := s.initialize()
	if err != nil && (first.Source != SourceNT || s.source.kind != SourceNT || first.Quality&Gap != 0) {
		sourceErr = errors.Join(sourceErr, err)
		s.source.close()
		first, err = s.initialize()
	}
	if err != nil {
		return fmt.Errorf("initialize sampler: %w", err)
	}
	if observe != nil {
		observe(first, errors.Join(affinityErr, sourceErr))
	}
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	tick := uint64(1)
	for seq := uint64(1); ; seq++ {
		due := deadline(s.origin, tick)
		timer.Reset(time.Until(due))
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
		passed := uint64(time.Since(s.origin) / time.Second)
		var skipped uint32
		if passed > tick {
			skipped = uint32(passed - tick)
			tick = passed
		}
		f, problem := s.collect(seq, skipped)
		if observe != nil {
			observe(f, problem)
		}
		tick++
	}
}
