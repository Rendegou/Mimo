package monitor

import (
	"errors"
	"syscall"
	"time"
)

// A visible dashboard renews demand once a second. Pausing or closing it
// releases the expensive providers even if the WebView disappears abruptly.
const detailTTL = 5 * time.Second

type processDetail struct {
	gpuUntil, netUntil, lastNet time.Time
	gpu                         resourceCounters
	engines                     map[uint32]float64
	trace                       networkTrace
	traffic                     map[uint32]traffic
	elapsed                     float64
	netFailure                  string
	gpuValid, netValid          bool
}

func (d *processDetail) close() { d.gpu.close(); d.trace.stop() }
func (r *ResourceSampler) RequestDetail(metric string) {
	until := time.Now().Add(detailTTL)
	switch metric {
	case "GPUProcess":
		r.detail.gpuUntil = until
	case "Download", "Upload":
		r.detail.netUntil = until
	}
}
func (r *ResourceSampler) prepareDetail(now time.Time) {
	d := &r.detail
	d.gpuValid = false
	d.netValid = false
	if now.Before(d.gpuUntil) {
		if d.engines == nil {
			d.engines = make(map[uint32]float64)
		}
		clear(d.engines)
		if r.pdh.handles[6] != 0 {
			r.pdh.byPID = d.engines
		} else {
			if d.gpu.query == 0 {
				d.gpu.openGPU()
			}
			d.gpu.byPID = d.engines
		}
	} else {
		r.pdh.byPID = nil
		d.gpu.close()
		d.engines = nil
	}
	if !now.Before(d.netUntil) {
		d.trace.stop()
		d.traffic = nil
		d.netFailure = ""
		d.lastNet = time.Time{}
	}
}

func (r *ResourceSampler) collectDetail(s *ResourceSample, now time.Time) {
	d := &r.detail
	if now.Before(d.gpuUntil) {
		current := s.GPUPercent
		s.GPUState = "unavailable"
		if r.pdh.handles[6] == 0 {
			var engine ResourceSample
			ready := d.gpu.ready
			d.gpu.read(&engine)
			current = engine.GPUPercent
			if !ready && d.gpu.handles[6] != 0 {
				s.GPUState = "warming"
			}
		}
		if current != nil && r.threadTotal > 0 {
			s.GPUBusiest = current
			s.GPUState = "ready"
			d.gpuValid = true
			for pid, v := range d.engines {
				if p, ok := r.processes[pid]; ok && p.delta >= 0 {
					s.GPUProcessTop = addMetric(s.GPUProcessTop, pid, p, v)
				}
			}
		}
	}
	if !now.Before(d.netUntil) {
		return
	}
	if d.netFailure != "" {
		s.NetworkState = d.netFailure
		return
	}
	if d.trace.session == 0 {
		if err := d.trace.start(); err != nil {
			d.netFailure = "unavailable"
			if errors.Is(err, syscall.ERROR_ACCESS_DENIED) {
				d.netFailure = "denied"
			}
			s.NetworkState = d.netFailure
			return
		}
		d.traffic = make(map[uint32]traffic)
		d.lastNet = now
		s.NetworkState = "warming"
		return
	}
	select {
	case <-d.trace.done:
		d.trace.stop()
		d.netFailure = "unavailable"
		s.NetworkState = d.netFailure
		return
	default:
	}
	d.elapsed = now.Sub(d.lastNet).Seconds()
	d.lastNet = now
	if !d.trace.drain(d.traffic) || d.elapsed <= 0 || d.elapsed >= 2 || r.threadTotal == 0 {
		s.NetworkState = "gap"
		return
	}
	s.NetworkState = "ready"
	d.netValid = true
	for pid, v := range d.traffic {
		if p, ok := r.processes[pid]; ok && p.delta >= 0 && v.first >= p.created {
			s.DownloadTop = addMetric(s.DownloadTop, pid, p, float64(v.rx)/d.elapsed)
			s.UploadTop = addMetric(s.UploadTop, pid, p, float64(v.tx)/d.elapsed)
		}
	}
}

func (d *processDetail) watch(v *WatchValue, pid uint32, p processReading) {
	if p.delta < 0 {
		return
	}
	if d.gpuValid {
		if v.GPUProcess == nil {
			v.GPUProcess = new(float64)
		}
		// An application group reports its busiest process, not a sum of engines.
		*v.GPUProcess = max(*v.GPUProcess, d.engines[pid])
	}
	if d.netValid {
		t, ok := d.traffic[pid]
		if ok && t.first < p.created {
			return
		}
		if v.Download == nil {
			v.Download = new(float64)
			v.Upload = new(float64)
		}
		*v.Download += float64(t.rx) / d.elapsed
		*v.Upload += float64(t.tx) / d.elapsed
	}
}
