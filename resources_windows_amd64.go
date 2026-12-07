package monitor

import (
	"cmp"
	"encoding/binary"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unsafe"
)

type threadKey struct {
	pid, tid uint32
	created  uint64
}

// ResourceSampler is single-owner and opt-in. Close releases the native handles.
type processReading struct {
	created, ticks uint64
	name           string
	delta          int64
}

type ResourceSampler struct {
	processes, scratch map[uint32]processReading
	native             nativeSource
	prev, next         map[threadKey]uint64
	total              uint64
	threadTotal        uint64
	last               time.Time
	pdh                resourceCounters
	gpu                gpuSensor
}

func NewResourceSampler() *ResourceSampler {
	r := &ResourceSampler{prev: make(map[threadKey]uint64, 8192), next: make(map[threadKey]uint64, 8192)}
	r.gpu.open()
	r.pdh.open(r.gpu.device == 0)
	return r
}

func (r *ResourceSampler) Close() {
	r.pdh.close()
	r.gpu.close()
}

var memoryStatus = timeKernel32.NewProc("GlobalMemoryStatusEx")

func (r *ResourceSampler) Capture() ResourceSample {
	start := time.Now()
	s := ResourceSample{CapturedMS: start.UnixMilli()}
	var mem struct {
		Length, Load     uint32
		Total, Available uint64
		Other            [5]uint64
	}
	mem.Length = uint32(unsafe.Sizeof(mem))
	if ok, _, _ := memoryStatus.Call(uintptr(unsafe.Pointer(&mem))); ok != 0 && mem.Total > 0 && mem.Available <= mem.Total {
		used := mem.Total - mem.Available
		s.MemoryTotal = &mem.Total
		s.MemoryUsed = &used
	}
	_, kernel, user, err := systemTimes()
	buf, queryErr := r.native.capture()
	if err == nil && queryErr == nil {
		r.reduce(&s, buf, kernel+user, start)
	} else {
		r.total = 0
		r.threadTotal = 0
	}
	r.pdh.read(&s)
	r.gpu.read(&s)
	s.CaptureUS = time.Since(start).Microseconds()
	return s
}

func (r *ResourceSampler) reduce(s *ResourceSample, buf []byte, total uint64, now time.Time) {
	r.threadTotal = 0
	clear(r.next)
	if r.scratch == nil {
		r.scratch = make(map[uint32]processReading)
	}
	clear(r.scratch)
	processes := make([]ThreadUsage, 0, DashboardLimit+1)
	valid := r.total > 0 && total > r.total && now.Sub(r.last) < 2*time.Second
	memory := make([]WorkingSet, 0, DashboardLimit+1)
	threads := make([]ThreadUsage, 0, DashboardLimit+1)
	u64 := binary.LittleEndian.Uint64
	_, err := walkRecords(buf, func(pid uint32, created, cpu uint64, name, record []byte) {
		// SYSTEM_PROCESS_INFORMATION.WorkingSetSize on Windows x64.
		bytes := u64(record[144:])
		old, known := r.processes[pid]
		p := processReading{created: created, ticks: cpu, delta: -1}
		if old.created == created && old.name != "" {
			p.name = old.name
		} else {
			units := make([]uint16, len(name)/2)
			for i := range units {
				units[i] = binary.LittleEndian.Uint16(name[i*2:])
			}
			p.name = string(utf16.Decode(units))
		}
		if valid && known && old.created == created && cpu >= old.ticks && cpu-old.ticks <= total-r.total {
			p.delta = int64(cpu - old.ticks)
			percent := 100 * float64(p.delta) / float64(total-r.total)
			if percent > 0 && (len(processes) < DashboardLimit || percent > processes[DashboardLimit-1].CPU) {
				processes = append(processes, ThreadUsage{PID: pid, Created: created, Name: p.name, CPU: percent})
				slices.SortFunc(processes, func(a, b ThreadUsage) int { return cmp.Compare(b.CPU, a.CPU) })
				processes = processes[:min(len(processes), DashboardLimit)]
			}
		}
		r.scratch[pid] = p
		if len(memory) < DashboardLimit || bytes > memory[DashboardLimit-1].Bytes {
			memory = append(memory, WorkingSet{pid, created, p.name, bytes})
			slices.SortFunc(memory, func(a, b WorkingSet) int { return cmp.Compare(b.Bytes, a.Bytes) })
			memory = memory[:min(len(memory), DashboardLimit)]
		}
		for rest := record[processHeaderSize:]; len(rest) > 0; rest = rest[threadInfoSize:] {
			key := threadKey{pid, binary.LittleEndian.Uint32(rest[48:]), u64(rest[16:])}
			value := u64(rest) + u64(rest[8:])
			r.next[key] = value
			old, ok := r.prev[key]
			if !valid || !ok || value <= old || value-old > total-r.total {
				continue
			}
			percent := 100 * float64(value-old) / float64(total-r.total)
			if len(threads) == DashboardLimit && percent <= threads[DashboardLimit-1].CPU {
				continue
			}
			threads = append(threads, ThreadUsage{pid, uint64(key.tid), key.created, p.name, percent})
			slices.SortFunc(threads, func(a, b ThreadUsage) int { return cmp.Compare(b.CPU, a.CPU) })
			threads = threads[:min(len(threads), DashboardLimit)]
		}
	})
	if err != nil {
		r.total = 0
		return
	}
	s.MemoryTop = memory
	if valid {
		s.ThreadTop = threads
		s.ProcessTop = processes
		r.threadTotal = total - r.total
	}
	r.processes, r.scratch = r.scratch, r.processes
	r.prev, r.next = r.next, r.prev
	r.total, r.last = total, now
}

// CurrentThreads reuses the last two CPU maps and the current NT buffer.
// Only the returned snapshot owns strings and rows. Call between captures.
func (r *ResourceSampler) CurrentThreads() (ThreadSnapshot, bool) {
	if r.threadTotal == 0 || r.native.used == 0 {
		return ThreadSnapshot{}, false
	}
	s := ThreadSnapshot{
		CapturedMS: r.last.UnixMilli(), Total: r.threadTotal,
		Names: make(map[uint32]string), Rows: make([]ThreadDetail, 0, len(r.prev)),
	}
	s.ProcessIDs = make(map[uint32]string, len(r.processes))
	s.ProcessDelta = make(map[uint32]int64, len(r.processes))
	for pid, p := range r.processes {
		s.Names[pid] = p.name
		s.ProcessIDs[pid] = strconv.FormatUint(p.created, 10)
		s.ProcessDelta[pid] = p.delta
	}
	// reduce swapped the maps: prev is now current and next is the baseline.
	for key, value := range r.prev {
		delta := int64(-1)
		if old, ok := r.next[key]; ok && value >= old && value-old <= r.threadTotal {
			delta = int64(value - old)
		}
		s.Rows = append(s.Rows, ThreadDetail{key.created, key.pid, uint64(key.tid), delta})
	}
	return s, true
}

func reading(v float64) *float64 {
	if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return &v
}

func (r *ResourceSampler) Watch(targets []WatchTarget, captured int64) []WatchValue {
	if len(targets) == 0 || r.threadTotal == 0 || r.last.UnixMilli() != captured {
		return nil
	}
	result := make([]WatchValue, len(targets))
	for i, t := range targets {
		v := &result[i]
		var ticks int64
		if t.TID != 0 {
			if t.TID > math.MaxUint32 {
				continue
			}
			key := threadKey{t.PID, uint32(t.TID), t.Created}
			now, ok := r.prev[key]
			if !ok {
				continue
			}
			v.Count = 1
			old, ok := r.next[key]
			if !ok || now < old || now-old > r.threadTotal {
				continue
			}
			ticks = int64(now - old)
		} else if t.PID != 0 {
			p, ok := r.processes[t.PID]
			if !ok || p.created != t.Created {
				continue
			}
			v.Count = 1
			ticks = p.delta
		} else {
			measured := false
			for _, p := range r.processes {
				if strings.EqualFold(p.name, t.Name) {
					v.Count++
					if p.delta >= 0 {
						ticks += p.delta
						measured = true
					}
				}
			}
			if !measured {
				continue
			}
		}
		if ticks >= 0 {
			v.CPU = reading(float64(ticks) * 100 / float64(r.threadTotal))
		}
	}
	return result
}
