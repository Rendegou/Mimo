package monitor

import (
	"errors"
	"slices"
	"strings"
	"syscall"
	"time"
)

// A visible dashboard renews demand once a second. Pausing or closing it
// releases the expensive providers even if the WebView disappears abruptly.
const detailTTL = 5 * time.Second

type processDetail struct {
	relay              *NetworkRelay
	netUntil, lastNet  time.Time
	adapters           map[string]*adapterCounter
	trace              networkTrace
	traffic            map[uint32]traffic
	elapsed            float64
	netFailure         string
	gpuValid, netValid bool
}

func (d *processDetail) close() {
	d.trace.stop()
	if d.relay != nil {
		d.relay.Close()
		d.relay = nil
	}
}
func (r *ResourceSampler) RequestDetail(metric string) {
	until := time.Now().Add(detailTTL)
	switch metric {
	case "Download", "Upload":
		r.detail.netUntil = until
	}
}
func (r *ResourceSampler) prepareDetail(now time.Time) {
	d := &r.detail
	d.gpuValid = false
	d.netValid = false
	if !now.Before(d.netUntil) {
		d.trace.stop()
		if d.relay != nil && d.relay.pause() != nil {
			d.relay.Close()
			d.relay = nil
		}
		d.traffic = nil
		d.netFailure = ""
		d.lastNet = time.Time{}
	}
}

func (r *ResourceSampler) collectDetail(s *ResourceSample, now time.Time) {
	d := &r.detail
	s.GPUState = "unavailable"
	if r.pdh.handles[6] != 0 && !r.pdh.ready {
		s.GPUState = "warming"
	}
	if s.GPUPercent != nil && r.threadTotal > 0 && len(d.adapters) > 0 {
		d.gpuValid = true
		s.GPUState = "ready"
		s.GPUBusiest = s.GPUPercent
		for id, a := range d.adapters {
			card := GPUReading{ID: id, Name: a.name, Percent: a.usage}
			for pid, v := range a.processes {
				if p, ok := r.processes[pid]; ok && p.delta >= 0 {
					card.Top = addMetric(card.Top, pid, p, v)
				}
			}
			s.GPUs = append(s.GPUs, card)
		}
		slices.SortFunc(s.GPUs, func(a, b GPUReading) int {
			if a.Name != b.Name {
				if a.Name == r.gpu.name {
					return -1
				}
				if b.Name == r.gpu.name {
					return 1
				}
			}
			return strings.Compare(a.ID, b.ID)
		})
		s.GPUProcessTop = s.GPUs[0].Top
	}
	if !now.Before(d.netUntil) {
		return
	}
	if d.netFailure != "" {
		s.NetworkState = d.netFailure
		return
	}
	if d.trace.session == 0 && d.relay == nil {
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
	var valid bool
	if d.relay != nil {
		var err error
		var state string
		if d.traffic == nil {
			d.traffic = make(map[uint32]traffic)
		}
		valid, state, err = d.relay.drain(d.traffic)
		if err != nil {
			d.close()
			d.netFailure = "denied"
			s.NetworkState = "denied"
			return
		}
		if state != "" {
			s.NetworkState = state
			return
		}
	} else {
		valid = d.trace.drain(d.traffic)
	}
	if !valid || d.elapsed <= 0 || d.elapsed >= 2 || r.threadTotal == 0 {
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
		if v.GPUs == nil {
			v.GPUs = make(map[string]float64, len(d.adapters))
		}
		for id, a := range d.adapters {
			v.GPUs[id] = max(v.GPUs[id], a.processes[pid])
		}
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
