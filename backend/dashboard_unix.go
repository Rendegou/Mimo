//go:build linux || darwin

package backend

import (
	"cmp"
	"context"
	m "github.com/Rendegou/Mimo"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/net"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Convert both platforms' CPU clocks to the same 100 ns units used by the UI.
type task struct {
	io                       *[2]uint64
	pid                      uint32
	tid, created, ticks, rss uint64
	name                     string
}
type key struct {
	pid          uint32
	tid, created uint64
}
type counters struct {
	io                  map[key][2]uint64
	at                  time.Time
	total, idle         uint64
	diskOK, netOK       bool
	read, write, rx, tx uint64
	ticks               map[key]uint64
}
type Dashboard struct {
	mu       sync.RWMutex
	cancel   context.CancelFunc
	done     chan struct{}
	frames   []ResourceFrame
	snapshot m.ThreadSnapshot
	status   Status
}

func StartDashboard(parent context.Context) (*Dashboard, error) {
	if err := parent.Err(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(parent)
	d := &Dashboard{cancel: cancel, done: make(chan struct{}), status: Status{Session: 1, Running: true, Source: runtime.GOOS}}
	go func() {
		defer close(d.done)
		defer func() { d.mu.Lock(); d.status.Running = false; d.mu.Unlock() }()
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		var prev counters
		var origin time.Time
		for seq := uint64(0); ; seq++ {
			now, frame, snap := capture(prev, seq)
			if seq == 0 {
				origin = now.at
			} else {
				frame.ElapsedNS = int64(now.at.Sub(origin))
				d.mu.Lock()
				expired := 0
				for expired < len(d.frames) && (len(d.frames)-expired == m.HistorySize ||
					frame.ElapsedNS-d.frames[expired].ElapsedNS >= int64(m.HistorySize*time.Second)) {
					expired++
				}
				d.frames = append(slices.Delete(d.frames, 0, expired), frame)
				d.status.Sequence = seq
				d.snapshot = snap
				d.mu.Unlock()
			}
			prev = now
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return d, nil
}
func (d *Dashboard) Close() { d.cancel(); <-d.done }
func (d *Dashboard) Since(after uint64) (Status, []ResourceFrame) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	n := len(d.frames)
	for n > 0 && d.frames[n-1].Sequence > after {
		n--
	}
	return d.status, slices.Clone(d.frames[n:])
}
func (d *Dashboard) CurrentThreads() (m.ThreadSnapshot, bool) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.snapshot, d.snapshot.Total > 0 && len(d.snapshot.Names) > 0
}
func (d *Dashboard) Watch(targets []m.WatchTarget, captured int64) []m.WatchValue {
	s, ok := d.CurrentThreads()
	if !ok || s.CapturedMS != captured {
		return nil
	}
	out := make([]m.WatchValue, len(targets))
	for i, t := range targets {
		var sum int64
		measured := false
		add := func(delta int64) {
			out[i].Count++
			if delta >= 0 {
				sum += delta
				measured = true
			}
		}
		addProcess := func(pid uint32) {
			add(s.ProcessDelta[pid])
			if v, ok := s.ProcessIO[pid]; ok {
				if out[i].IORead == nil {
					out[i].IORead = new(float64)
					out[i].IOWrite = new(float64)
				}
				*out[i].IORead += v[0]
				*out[i].IOWrite += v[1]
			}
			if n, ok := s.ProcessThreads[pid]; ok {
				if out[i].ThreadCount == nil {
					out[i].ThreadCount = new(uint32)
				}
				*out[i].ThreadCount += n
			}
			if bytes, ok := s.ProcessBytes[pid]; ok {
				if out[i].Bytes == nil {
					out[i].Bytes = new(uint64)
				}
				*out[i].Bytes += bytes
			}
		}
		if t.TID != 0 {
			for _, v := range s.Rows {
				if v.PID == t.PID && v.TID == t.TID && v.Created == t.Created {
					add(v.Delta)
					break
				}
			}
		} else if t.PID != 0 {
			if s.ProcessIDs[t.PID] == strconv.FormatUint(t.Created, 10) {
				addProcess(t.PID)
			}
		} else {
			for pid, name := range s.Names {
				if strings.EqualFold(name, t.Name) {
					addProcess(pid)
				}
			}
		}
		if measured {
			pct := 100 * float64(sum) / float64(s.Total)
			out[i].CPU = &pct
		}
	}
	return out
}

func rate(a, b uint64, secs float64, ok bool) *float64 {
	if !ok || b < a || secs <= 0 || secs >= 2 {
		return nil
	}
	v := float64(b-a) / secs
	return &v
}
func capture(prev counters, seq uint64) (counters, ResourceFrame, m.ThreadSnapshot) {
	now := counters{at: time.Now()}
	elapsed := now.at.Sub(prev.at)
	sm := Sample{Sequence: seq, UnixMS: now.at.UnixMilli(), IntervalNS: int64(elapsed), Source: runtime.GOOS, Gap: elapsed >= 2*time.Second, Top: []Process{}}
	r := &m.ResourceSample{CapturedMS: sm.UnixMS}
	if times, err := cpu.Times(false); err == nil && len(times) > 0 {
		t := times[0]
		now.idle = uint64((t.Idle + t.Iowait) * 1e7)
		now.total = uint64((t.User + t.Nice + t.System + t.Idle + t.Iowait + t.Irq + t.Softirq + t.Steal) * 1e7)
	}
	var total uint64
	if !sm.Gap && prev.total > 0 && now.total > prev.total && now.idle >= prev.idle && now.idle-prev.idle <= now.total-prev.total {
		total = now.total - prev.total
		sm.Host = Percent{100 * float64(total-(now.idle-prev.idle)) / float64(total), true}
	} else {
		sm.SystemUnavailable = true
	}
	if v, err := mem.VirtualMemory(); err == nil && v.Total > 0 {
		r.MemoryTotal = &v.Total
		r.MemoryUsed = &v.Used
	}
	if values, err := disk.IOCounters(); err == nil {
		for name, v := range values {
			if physical(name) {
				now.diskOK = true
				now.read += v.ReadBytes
				now.write += v.WriteBytes
			}
		}
	}
	if v, err := net.IOCounters(false); err == nil && len(v) > 0 {
		now.netOK = true
		now.rx = v[0].BytesRecv
		now.tx = v[0].BytesSent
	}
	secs := elapsed.Seconds()
	r.ReadBPS = rate(prev.read, now.read, secs, now.diskOK && prev.diskOK)
	r.WriteBPS = rate(prev.write, now.write, secs, now.diskOK && prev.diskOK)
	r.ReceiveBPS = rate(prev.rx, now.rx, secs, now.netOK && prev.netOK)
	r.SendBPS = rate(prev.tx, now.tx, secs, now.netOK && prev.netOK)
	rows := tasks()
	now.ticks = make(map[key]uint64, len(rows))
	snap := m.ThreadSnapshot{Total: total, CapturedMS: sm.UnixMS, Names: map[uint32]string{}, ProcessIDs: map[uint32]string{}, ProcessThreads: map[uint32]uint32{}, ProcessBytes: map[uint32]uint64{}, ProcessDelta: map[uint32]int64{}, Rows: make([]m.ThreadDetail, 0, len(rows))}
	now.io = make(map[key][2]uint64)
	snap.ProcessIO = make(map[uint32][2]float64)
	var used uint64
	for _, p := range rows {
		id := key{p.pid, p.tid, p.created}
		now.ticks[id] = p.ticks
		old, found := prev.ticks[id]
		delta := int64(-1)
		if found && total > 0 && p.ticks >= old && p.ticks-old <= total {
			delta = int64(p.ticks - old)
		}
		if p.tid != 0 {
			sm.Threads++
			snap.ProcessThreads[p.pid]++
			snap.Rows = append(snap.Rows, m.ThreadDetail{PID: p.pid, TID: p.tid, Created: p.created, Delta: delta})
		} else {
			sm.Processes++
			if p.io != nil {
				now.io[id] = *p.io
				oldIO, ok := prev.io[id]
				read, write := rate(oldIO[0], p.io[0], secs, ok), rate(oldIO[1], p.io[1], secs, ok)
				if read != nil && write != nil {
					snap.ProcessIO[p.pid] = [2]float64{*read, *write}
					row := m.ProcessMetric{PID: p.pid, Created: p.created, Name: p.name, Value: *read}
					if *read > 0 {
						r.IOReadTop = append(r.IOReadTop, row)
					}
					row.Value = *write
					if *write > 0 {
						r.IOWriteTop = append(r.IOWriteTop, row)
					}
				}
			}
			snap.Names[p.pid] = p.name
			snap.ProcessIDs[p.pid] = strconv.FormatUint(p.created, 10)
			snap.ProcessDelta[p.pid] = delta
			snap.ProcessBytes[p.pid] = p.rss
			if !found {
				sm.New++
			} else if delta < 0 {
				sm.Invalid++
			} else {
				sm.Compared++
				used += uint64(delta)
			}
			r.MemoryTop = append(r.MemoryTop, m.WorkingSet{PID: p.pid, Created: p.created, Name: p.name, Bytes: p.rss})
		}
		if delta > 0 {
			u := m.ThreadUsage{PID: p.pid, TID: p.tid, Name: p.name, Created: p.created, CPU: 100 * float64(delta) / float64(total)}
			if p.tid == 0 {
				r.ProcessTop = append(r.ProcessTop, u)
			} else {
				r.ThreadTop = append(r.ThreadTop, u)
			}
		}
	}
	for pid, count := range snap.ProcessThreads {
		created, _ := strconv.ParseUint(snap.ProcessIDs[pid], 10, 64)
		r.ThreadCountTop = append(r.ThreadCountTop, m.ProcessMetric{PID: pid, Created: created, Name: snap.Names[pid], Value: float64(count)})
	}
	topCounters := func(rows []m.ProcessMetric) []m.ProcessMetric {
		slices.SortFunc(rows, func(a, b m.ProcessMetric) int {
			if a.Value == b.Value {
				return cmp.Compare(a.PID, b.PID)
			}
			return cmp.Compare(b.Value, a.Value)
		})
		return slices.Clone(rows[:min(m.DashboardLimit, len(rows))])
	}
	r.ThreadCountTop = topCounters(r.ThreadCountTop)
	r.IOReadTop = topCounters(r.IOReadTop)
	r.IOWriteTop = topCounters(r.IOWriteTop)
	if len(snap.ProcessIO) > 0 {
		if r.IOReadTop == nil {
			r.IOReadTop = []m.ProcessMetric{}
		}
		if r.IOWriteTop == nil {
			r.IOWriteTop = []m.ProcessMetric{}
		}
	}
	sm.ProcessesUnavailable = sm.Processes == 0
	sm.RankingValid = sm.Compared > 0
	slices.SortFunc(r.MemoryTop, func(a, b m.WorkingSet) int { return cmp.Compare(b.Bytes, a.Bytes) })
	r.MemoryTop = slices.Clone(r.MemoryTop[:min(m.DashboardLimit, len(r.MemoryTop))])
	top := func(v []m.ThreadUsage) []m.ThreadUsage {
		slices.SortFunc(v, func(a, b m.ThreadUsage) int { return cmp.Compare(b.CPU, a.CPU) })
		return slices.Clone(v[:min(m.DashboardLimit, len(v))])
	}
	r.ProcessTop = top(r.ProcessTop)
	r.ThreadTop = top(r.ThreadTop)
	if sm.RankingValid {
		sm.Accounted = Percent{100 * float64(used) / float64(total), true}
		sm.Unexplained = Percent{max(0, sm.Host.Value-sm.Accounted.Value), true}
		sm.TopTotal.Valid = true
		for _, p := range r.ProcessTop[:min(len(r.ProcessTop), m.TopCount)] {
			sm.TopTotal.Value += p.CPU
			sm.Top = append(sm.Top, Process{PID: p.PID, Name: p.Name, Created: p.Created, CPUTimeNS: snap.ProcessDelta[p.PID] * 100, CPU: Percent{p.CPU, true}})
		}
	}
	r.CaptureUS = time.Since(now.at).Microseconds()
	sm.CaptureUS = uint32(r.CaptureUS)
	return now, ResourceFrame{sm, r}, snap
}

// Process GPU and network counters are currently Windows-specific.
func (*Dashboard) RequestDetail(string) {}
