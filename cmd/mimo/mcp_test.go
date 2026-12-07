package main

import (
	"bytes"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	monitor "github.com/Rendegou/Mimo"
	"github.com/Rendegou/Mimo/backend"
)

type testFrames []backend.ResourceFrame

func (f testFrames) Since(uint64) (backend.Status, []backend.ResourceFrame) {
	return backend.Status{}, f
}

func TestMCPPeakWindow(t *testing.T) {
	frames := testFrames{
		{Sample: backend.Sample{Sequence: 1, ElapsedNS: int64(time.Second), Host: backend.Percent{Value: 90, Valid: true}}},
		{Sample: backend.Sample{Sequence: 2, ElapsedNS: int64(1800 * time.Second), Host: backend.Percent{Value: 10, Valid: true}}},
	}
	for _, tt := range []struct {
		seconds int
		want    uint64
	}{{-1, 0}, {0, 2}, {1, 2}, {1799, 2}, {1800, 1}, {1801, 0}} {
		got, err := peakFrame(frames, peakQuery{Metric: "cpu", Seconds: tt.seconds})
		if (err != nil) != (tt.want == 0) || got.Sequence != tt.want {
			t.Errorf("seconds=%d: sequence=%d, err=%v, want=%d", tt.seconds, got.Sequence, err, tt.want)
		}
	}
}

func TestMCPHistory(t *testing.T) {
	frames := testFrames{}
	for i, v := range []float64{95, 40, 20, 80} {
		frames = append(frames, backend.ResourceFrame{Sample: backend.Sample{Sequence: uint64(i + 1), ElapsedNS: int64(i) * int64(time.Second), Gap: i == 3}, Resources: &monitor.ResourceSample{GPUs: []monitor.GPUReading{{ID: "a", Percent: v}, {ID: "b", Percent: 100 - v}}}})
	}
	for _, tc := range []struct {
		id   string
		want uint64
	}{{"a", 2}, {"b", 3}, {"", 3}} {
		f, err := peakFrame(frames, peakQuery{Metric: "gpu", GPU: tc.id, Seconds: 3})
		if err != nil || f.Sequence != tc.want {
			t.Fatal(tc, f.Sequence, err)
		}
	}
	if _, err := peakFrame(frames, peakQuery{Metric: "gpu", GPU: "missing"}); err == nil {
		t.Fatal("fabricated reading")
	}
	h := monitorHandler(frames)
	for _, method := range []string{"tools/list", "tools/call"} {
		body := `{"jsonrpc":"2.0","id":1,"method":"` + method + `","params":`
		if method == "tools/list" {
			body += "{}"
		} else {
			body += `{"name":"mimo_peak","arguments":{"metric":"gpu","gpu":"a","seconds":3}}`
		}
		r := httptest.NewRequest("POST", "http://127.0.0.1/mcp", bytes.NewBufferString(body+"}"))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 || !strings.Contains(w.Body.String(), map[string]string{"tools/list": "mimo_snapshot", "tools/call": `Sequence\":2`}[method]) {
			t.Fatal(w.Body.String())
		}
	}
}
func TestMCPDisabled(t *testing.T) {
	a := &mcpAccess{}
	for _, action := range []string{"", "copy"} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/api/mcp", nil)
		if action != "" {
			r.Method = "POST"
			r.Header.Set("X-Mimo-MCP", action)
		}
		a.settings(w, r)
		if action == "" && !strings.Contains(w.Body.String(), `"enabled":false`) || action != "" && w.Code != 409 || a.server != nil {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}
