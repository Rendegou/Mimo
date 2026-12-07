package backend

import (
	"cmp"
	"context"
	"slices"
	"sync"
	"time"

	monitor "github.com/Rendegou/Mimo"
)

// Dashboard owns one CPU service and an independent extended collector.
type Dashboard struct {
	service  *Service
	done     chan struct{}
	mu       sync.RWMutex
	frames   []ResourceFrame
	sensorMu sync.Mutex
	sensors  *monitor.ResourceSampler
}

func StartDashboard(ctx context.Context) (*Dashboard, error) {
	sensors := monitor.NewResourceSampler()
	sensors.Capture()
	service, err := Start(ctx)
	if err != nil {
		sensors.Close()
		return nil, err
	}
	d := &Dashboard{service: service, sensors: sensors, done: make(chan struct{})}
	changes, stop := service.Watch()
	go func() {
		defer close(d.done)
		defer func() {
			d.sensorMu.Lock()
			sensors.Close()
			d.sensors = nil
			d.sensorMu.Unlock()
		}()
		defer stop()
		var view View
		var last uint64
		for range changes {
			service.Refresh(&view)
			latest, ok := view.Latest()
			if !ok || latest.Sequence <= last {
				continue
			}
			d.sensorMu.Lock()
			reading := sensors.Capture()
			d.sensorMu.Unlock()
			d.mu.Lock()
			first := view.Samples[0].Sequence
			n := 0
			for n < len(d.frames) && d.frames[n].Sequence < first {
				n++
			}
			d.frames = slices.Delete(d.frames, 0, n)
			next, _ := slices.BinarySearchFunc(view.Samples, last+1, func(s Sample, sequence uint64) int {
				return cmp.Compare(s.Sequence, sequence)
			})
			for _, s := range view.Samples[next:] {
				f := ResourceFrame{Sample: s}
				if s.Sequence == latest.Sequence && reading.CapturedMS-s.UnixMS < time.Second.Milliseconds() && reading.CapturedMS >= s.UnixMS-20 {
					f.Resources = &reading
				}
				d.frames = append(d.frames, f)
				last = s.Sequence
			}
			d.mu.Unlock()
		}
	}()
	return d, nil
}

func (d *Dashboard) CurrentThreads() (monitor.ThreadSnapshot, bool) {
	d.sensorMu.Lock()
	defer d.sensorMu.Unlock()
	if d.sensors == nil {
		return monitor.ThreadSnapshot{}, false
	}
	return d.sensors.CurrentThreads()
}

// Since returns a caller-owned slice. The nested readings are immutable.
func (d *Dashboard) Since(after uint64) (Status, []ResourceFrame) {
	status := d.service.Status()
	d.mu.RLock()
	defer d.mu.RUnlock()
	n := len(d.frames)
	for n > 0 && d.frames[n-1].Sequence > after {
		n--
	}
	return status, slices.Clone(d.frames[n:])
}

// Recent copies only the suffix needed by a visible tray panel.
func (d *Dashboard) Recent(limit int) []ResourceFrame {
	d.mu.RLock()
	defer d.mu.RUnlock()
	n := len(d.frames)
	return slices.Clone(d.frames[n-min(n, max(0, limit)):])
}

func (d *Dashboard) Close() {
	d.service.Close()
	<-d.done
}

func (d *Dashboard) Watch(targets []monitor.WatchTarget, captured int64) []monitor.WatchValue {
	d.sensorMu.Lock()
	defer d.sensorMu.Unlock()
	if d.sensors == nil {
		return nil
	}
	return d.sensors.Watch(targets, captured)
}

func (d *Dashboard) RequestDetail(metric string) {
	d.sensorMu.Lock()
	defer d.sensorMu.Unlock()
	if d.sensors != nil {
		d.sensors.RequestDetail(metric)
	}
}
func (d *Dashboard) AttachRelay(r *monitor.NetworkRelay) bool {
	d.sensorMu.Lock()
	defer d.sensorMu.Unlock()
	return d.sensors != nil && d.sensors.AttachRelay(r)
}

func (d *Dashboard) CanAuthorizeNetwork() bool {
	d.sensorMu.Lock()
	defer d.sensorMu.Unlock()
	return d.sensors != nil && d.sensors.CanAuthorizeNetwork()
}
