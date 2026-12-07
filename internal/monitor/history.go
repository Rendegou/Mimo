// Package monitor samples Windows CPU time and keeps a bounded history of the busiest processes.
package monitor

import (
	"encoding/binary"
	"sync"
	"time"
	"unicode/utf16"
)

const (
	HistorySize = 1800
	TopCount    = 5
)

type Quality uint8

const (
	Baseline Quality = 1 << iota
	Gap
	SystemUnavailable
	ProcessesUnavailable
)
const (
	MissingName uint16 = 1 << iota
	TruncatedName
)

// Process contains no references into the native query buffer. CPU uses
// 100 ns units. Created is an opaque identity relative to the frame's Source.
type Process struct {
	Created, CPU       uint64
	PID                uint32
	NameLen, NameFlags uint16
	Name               [20]uint16
}

func (p Process) Image() string {
	return string(utf16.Decode(p.Name[:min(int(p.NameLen), len(p.Name))]))
}

func (p *Process) copyName(b []byte) {
	if len(b) == 0 || len(b)%2 != 0 {
		p.NameFlags = MissingName
		return
	}
	n := min(len(b)/2, len(p.Name))
	if len(b)/2 > n {
		p.NameFlags = TruncatedName
		if last := binary.LittleEndian.Uint16(b[2*n-2:]); last >= 0xd800 && last <= 0xdbff {
			n--
		}
	}
	for i := 0; i < n; i++ {
		p.Name[i] = binary.LittleEndian.Uint16(b[i*2:])
	}
	p.NameLen = uint16(n)
}

// Frame describes the interval ending at UnixMS. CPU fields share the same
// denominator Total, including idle time, across all logical processors.
type Frame struct {
	Sequence                                            uint64
	UnixMS                                              int64
	Elapsed, Interval                                   time.Duration
	Total, Busy, Accounted                              uint64
	Processes, Compared, New, Invalid, Threads, Skipped uint32
	Count                                               uint16
	Quality                                             Quality
	Source                                              Source
	CaptureUS                                           uint32
	Top                                                 [TopCount]Process
}

func (f *Frame) insert(pid uint32, created, delta uint64, name []byte) {
	for i := range f.Top {
		slot := &f.Top[i]
		if delta < slot.CPU || delta == slot.CPU && pid >= slot.PID {
			continue
		}
		copy(f.Top[i+1:], f.Top[i:])
		*slot = Process{PID: pid, Created: created, CPU: delta}
		slot.copyName(name)
		if f.Count < TopCount {
			f.Count++
		}
		return
	}
}

type baseline struct{ created, cpu uint64 }

func (f *Frame) compare(prev map[uint32]baseline, pid uint32, created, cpu uint64, name []byte) {
	old, ok := prev[pid]
	if !ok || old.created != created {
		f.New++
		return
	}
	if cpu < old.cpu {
		f.Invalid++
		return
	}
	f.Compared++
	delta := cpu - old.cpu
	f.Accounted += delta
	if delta > 0 {
		f.insert(pid, created, delta, name)
	}
}

type history struct {
	mu          sync.RWMutex
	frames      [HistorySize]Frame
	start, size int
}

func (h *history) append(f Frame) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for h.size > 0 && (h.size == len(h.frames) || f.Elapsed-h.frames[h.start].Elapsed >= HistorySize*time.Second) {
		h.start = (h.start + 1) % len(h.frames)
		h.size--
	}
	h.frames[(h.start+h.size)%len(h.frames)] = f
	h.size++
}

func (h *history) snapshot(after uint64) []Frame {
	_, frames := h.since(after)
	return frames
}

// Return the retention boundary and the requested tail from one locked read.
// A live window normally needs only the newest frame, even with a full ring.
func (h *history) since(after uint64) (uint64, []Frame) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.size == 0 {
		return 0, nil
	}
	first := h.size
	for first > 0 && h.frames[(h.start+first-1)%len(h.frames)].Sequence > after {
		first--
	}
	out := make([]Frame, h.size-first)
	start := (h.start + first) % len(h.frames)
	n := copy(out, h.frames[start:])
	copy(out[n:], h.frames[:])
	return h.frames[h.start].Sequence, out
}
