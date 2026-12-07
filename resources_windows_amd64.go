package monitor

import (
	"cmp"
	"encoding/binary"
	"math"
	"slices"
	"time"
	"unicode/utf16"
	"unsafe"
)

// ResourceSample is independent of the CPU sampler. Nil readings indicate a
// missing counter, a failed query or an interval without a usable baseline.
type ResourceSample struct {
	CapturedMS                             int64
	CaptureUS                              int64
	MemoryTotal, MemoryUsed                *uint64
	MemoryTop                              []WorkingSet
	ThreadTop                              []ThreadUsage
	ReadBPS, WriteBPS, ReceiveBPS, SendBPS *float64
	GPUName                                string
	GPUPercent, TemperatureC, PowerW       *float64
	PackagePowerW, ThermalZoneC            *float64
}

type WorkingSet struct {
	PID     uint32
	Created uint64 `json:",string"`
	Name    string
	Bytes   uint64
}

type ThreadUsage struct {
	PID, TID uint32
	Created  uint64 `json:",string"`
	Name     string
	CPU      float64
}

type threadKey struct {
	pid, tid uint32
	created  uint64
}

// ResourceSampler is single-owner and opt-in. Close releases the native handles.
type ResourceSampler struct {
	native      nativeSource
	prev, next  map[threadKey]uint64
	total       uint64
	threadTotal uint64
	last        time.Time
	pdh         resourceCounters
	gpu         gpuSensor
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
	valid := r.total > 0 && total > r.total && now.Sub(r.last) < 2*time.Second
	memory := make([]WorkingSet, 0, TopCount+1)
	threads := make([]ThreadUsage, 0, TopCount+1)
	u64 := binary.LittleEndian.Uint64
	_, err := walkRecords(buf, func(pid uint32, created, cpu uint64, name, record []byte) {
		// SYSTEM_PROCESS_INFORMATION.WorkingSetSize on Windows x64.
		bytes := u64(record[144:])
		var image string
		getName := func() string {
			if image == "" {
				var p Process
				p.copyName(name)
				image = p.Image()
			}
			return image
		}
		if len(memory) < TopCount || bytes > memory[TopCount-1].Bytes {
			memory = append(memory, WorkingSet{pid, created, getName(), bytes})
			slices.SortFunc(memory, func(a, b WorkingSet) int { return cmp.Compare(b.Bytes, a.Bytes) })
			memory = memory[:min(len(memory), TopCount)]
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
			if len(threads) == TopCount && percent <= threads[TopCount-1].CPU {
				continue
			}
			threads = append(threads, ThreadUsage{pid, key.tid, key.created, getName(), percent})
			slices.SortFunc(threads, func(a, b ThreadUsage) int { return cmp.Compare(b.CPU, a.CPU) })
			threads = threads[:min(len(threads), TopCount)]
		}
	})
	if err != nil {
		r.total = 0
		return
	}
	s.MemoryTop = memory
	if valid {
		s.ThreadTop = threads
		r.threadTotal = total - r.total
	}
	r.prev, r.next = r.next, r.prev
	r.total, r.last = total, now
}

// ThreadSnapshot uses one process-name entry per PID. CPU time is the
// interval delta in Windows 100 ns units. A negative delta has no baseline.
type ThreadSnapshot struct {
	CapturedMS int64
	Total      uint64
	Names      map[uint32]string
	Rows       []ThreadDetail
}

type ThreadDetail struct {
	PID, TID uint32
	Delta    int64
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
	_, err := walkRecords(r.native.buf[:r.native.used], func(pid uint32, created, cpu uint64, name, record []byte) {
		units := make([]uint16, len(name)/2)
		for i := range units {
			units[i] = binary.LittleEndian.Uint16(name[i*2:])
		}
		s.Names[pid] = string(utf16.Decode(units))
	})
	if err != nil {
		return ThreadSnapshot{}, false
	}
	// reduce swapped the maps: prev is now current and next is the baseline.
	for key, value := range r.prev {
		delta := int64(-1)
		if old, ok := r.next[key]; ok && value >= old && value-old <= r.threadTotal {
			delta = int64(value - old)
		}
		s.Rows = append(s.Rows, ThreadDetail{key.pid, key.tid, delta})
	}
	return s, true
}

func reading(v float64) *float64 {
	if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return &v
}
