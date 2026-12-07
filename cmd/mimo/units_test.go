package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestIndependentUnits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prefs", "language")
	var s unitStore
	mux := http.NewServeMux()
	s.register(mux, path)
	if s.get() != (rateUnits{"auto", "auto"}) {
		t.Fatal(s.get())
	}
	for _, tc := range []struct {
		disk, network string
		status        int
	}{{"MiB/s", "Mbps", 204}, {"Mbps", "auto", 400}, {"MB/s", "bogus", 400}} {
		req := httptest.NewRequest("POST", "/api/units", nil)
		req.Header.Set("X-Mimo-Disk", tc.disk)
		req.Header.Set("X-Mimo-Network", tc.network)
		out := httptest.NewRecorder()
		mux.ServeHTTP(out, req)
		if out.Code != tc.status {
			t.Fatal(out.Code)
		}
	}
	var restored unitStore
	restored.register(http.NewServeMux(), path)
	if s.get() != (rateUnits{"MiB/s", "Mbps"}) || restored.get() != s.get() {
		t.Fatal(s.get(), restored.get())
	}
}
func TestRateConversions(t *testing.T) {
	for _, tc := range []struct {
		label string
		value float64
		want  string
	}{
		{"Mbps", 125000, "1.00 Mbps"}, {"Gbps", 125e6, "1.00 Gbps"}, {"MiB/s", 1048576, "1.00 MiB/s"}, {"MB/s", 1e6, "1.00 MB/s"}, {"MB/s", 1, "<0.01 MB/s"}, {"auto", 2048, "2.0 KiB/s"},
	} {
		u, _ := findUnit(networkUnits, tc.label)
		if got := u.formatRate(&tc.value); got != tc.want || u.formatRate(nil) != "—" {
			t.Fatal(got)
		}
	}
}
