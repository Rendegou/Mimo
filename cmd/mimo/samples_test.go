package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	monitor "github.com/Rendegou/Mimo"
	"github.com/Rendegou/Mimo/backend"
)

type retainedSamples []backend.ResourceFrame

func (f retainedSamples) Since(after uint64) (backend.Status, []backend.ResourceFrame) {
	n := len(f)
	for n > 0 && f[n-1].Sequence > after {
		n--
	}
	return backend.Status{Running: true, Sequence: uint64(len(f))}, slices.Clone(f[n:])
}

func (retainedSamples) RequestDetail(string) {}
func (retainedSamples) Watch([]monitor.WatchTarget, int64) []monitor.WatchValue {
	return nil
}

func TestSamplesHistoryRoutes(t *testing.T) {
	mux := http.NewServeMux()
	frames := make(retainedSamples, monitor.HistorySize)
	for i := range frames {
		frames[i].Sequence = uint64(i + 1)
	}
	registerSamples(mux, frames, "test-session")
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "/api/samples?after=0", strings.NewReader("[]"))
		mux.ServeHTTP(w, r)
		var body struct {
			Started string
			Samples []backend.ResourceFrame
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &body) != nil ||
			body.Started != "test-session" || len(body.Samples) != 1800 ||
			body.Samples[0].Sequence != 1 || body.Samples[1799].Sequence != 1800 {
			t.Fatalf("%s: code %d, samples %d", method, w.Code, len(body.Samples))
		}
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/samples?after=1799", nil))
	var latest struct {
		Started string
		Samples []backend.ResourceFrame
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &latest) != nil ||
		latest.Started != "test-session" || len(latest.Samples) != 1 || latest.Samples[0].Sequence != 1800 {
		t.Fatalf("unexpected incremental response %d: %s", w.Code, w.Body)
	}
}

// Benchmark the production handler with every ranking full and two GPU cards.
// Frames own their slices and share stable names as the Windows collector does.
func BenchmarkSamplesFirstPull(b *testing.B) {
	for _, count := range []int{300, monitor.HistorySize} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			var before, full runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&before)
			frames := fullRankHistory(count)
			mux := http.NewServeMux()
			registerSamples(mux, frames, "benchmark-session")
			request := httptest.NewRequest(http.MethodGet, "/api/samples?after=0", nil)
			runtime.GC()
			runtime.ReadMemStats(&full)
			payload := 0
			for b.Loop() {
				w := sampleByteCount{header: make(http.Header)}
				mux.ServeHTTP(&w, request)
				payload = w.bytes
			}
			b.ReportMetric(float64(int64(full.HeapAlloc)-int64(before.HeapAlloc)), "retained-B")
			b.ReportMetric(float64(payload), "JSON-B")
		})
	}
}

func fullRankHistory(count int) retainedSamples {
	metrics := make([]monitor.ProcessMetric, monitor.DashboardLimit)
	memory := make([]monitor.WorkingSet, len(metrics))
	usage := make([]monitor.ThreadUsage, len(metrics))
	cpu := make([]backend.Process, monitor.TopCount)
	for i := range metrics {
		pid, created, name := uint32(i+1000), uint64(133820369765432100+i), fmt.Sprintf("ExampleApplication%02d.exe", i)
		metrics[i] = monitor.ProcessMetric{PID: pid, Created: created, Name: name, Value: 15342.217}
		memory[i] = monitor.WorkingSet{PID: pid, Created: created, Name: name, Bytes: 812345678}
		usage[i] = monitor.ThreadUsage{PID: pid, TID: uint64(pid) + 1000, Created: created, Name: name, CPU: 1.2356}
		if i < len(cpu) {
			cpu[i] = backend.Process{PID: pid, Created: created, Name: name, CPU: backend.Percent{Value: 4.265, Valid: true}}
		}
	}
	frames := make(retainedSamples, count)
	for i := range frames {
		frames[i] = backend.ResourceFrame{
			Sample: backend.Sample{
				Sequence: uint64(i + 1), ElapsedNS: int64(time.Second) * int64(i+1),
				Source: "pcw-v2", RankingValid: true, Host: backend.Percent{Value: 23.45, Valid: true},
				Top: slices.Clone(cpu),
			},
			Resources: &monitor.ResourceSample{
				GPUs: []monitor.GPUReading{
					{ID: "integrated", Name: "Integrated GPU", Percent: 30.12, Top: slices.Clone(metrics)},
					{ID: "discrete", Name: "Discrete GPU", Percent: 24.81, Top: slices.Clone(metrics)},
				},
				GPUProcessTop: slices.Clone(metrics), DownloadTop: slices.Clone(metrics), UploadTop: slices.Clone(metrics),
				ThreadCountTop: slices.Clone(metrics), IOReadTop: slices.Clone(metrics), IOWriteTop: slices.Clone(metrics),
				MemoryTop: slices.Clone(memory), ThreadTop: slices.Clone(usage), ProcessTop: slices.Clone(usage),
			},
		}
	}
	return frames
}

type sampleByteCount struct {
	header http.Header
	bytes  int
}

func (w *sampleByteCount) Header() http.Header { return w.header }
func (*sampleByteCount) WriteHeader(int)       {}
func (w *sampleByteCount) Write(data []byte) (int, error) {
	w.bytes += len(data)
	return len(data), nil
}
