package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"strconv"

	monitor "github.com/Rendegou/Mimo"
	"github.com/Rendegou/Mimo/backend"
)

type sampleSource interface {
	frameSource
	RequestDetail(string)
	Watch([]monitor.WatchTarget, int64) []monitor.WatchValue
}

type sampleResponseHeader struct {
	GPU       string `json:",omitempty"`
	GPUPinned bool   `json:",omitempty"`
	Watch     []monitor.WatchValue
	Started   string
	Status    backend.Status
}

func registerSamples(mux *http.ServeMux, d sampleSource, started string) {
	samples := func(w http.ResponseWriter, r *http.Request) {
		var targets []monitor.WatchTarget
		if r.Method == "POST" {
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&targets) != nil || len(targets) > 128 {
				w.WriteHeader(400)
				return
			}
		}
		after, _ := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
		for _, detail := range r.URL.Query()["detail"] {
			d.RequestDetail(detail)
		}
		status, frames := d.Since(after)
		gpuID, pinned := dashboardGPU.resolve(latestCards(frames))
		var watch []monitor.WatchValue
		if len(targets) > 0 && len(frames) > 0 {
			if last := frames[len(frames)-1].Resources; last != nil {
				watch = d.Watch(targets, last.CapturedMS)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		header := sampleResponseHeader{gpuID, pinned, watch, started, status}
		if len(frames) <= 1 {
			json.NewEncoder(w).Encode(struct {
				sampleResponseHeader
				Samples []backend.ResourceFrame
			}{header, frames})
			return
		}
		writeSampleHistory(w, header, frames)
	}
	mux.HandleFunc("GET /api/samples", samples)
	mux.HandleFunc("POST /api/samples", samples)
}

// Stream the retained window to keep the encoding buffer bounded by one frame.
// The buffered writer batches small writes without buffering the full response.
func writeSampleHistory(w http.ResponseWriter, header sampleResponseHeader, frames []backend.ResourceFrame) {
	data, err := json.Marshal(header)
	if err != nil {
		return
	}
	out := bufio.NewWriterSize(w, 64<<10)
	if _, err := out.Write(data[:len(data)-1]); err != nil {
		return
	}
	if _, err := out.WriteString(`,"Samples":[`); err != nil {
		return
	}
	enc := json.NewEncoder(out)
	for i := range frames {
		if i > 0 && out.WriteByte(',') != nil {
			return
		}
		if enc.Encode(&frames[i]) != nil {
			return
		}
	}
	if _, err := out.WriteString("]}\n"); err == nil {
		out.Flush()
	}
}
