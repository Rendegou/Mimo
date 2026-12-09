package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestIndependentUnits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prefs", "language")
	var s unitStore
	mux := http.NewServeMux()
	s.register(mux, path)
	if s.get() != defaultUnits {
		t.Fatal(s.get())
	}
	for _, tc := range []struct {
		disk, network, memory, temp, power string
		status                             int
	}{
		{"MiB/s", "Mbps", "", "", "", 204},
		{"GB/s", "Kbps", "GB", "C", "mW", 204},
		{"GB/s", "Kbps", "GiB", "K", "W", 204},
		{"GB/s", "Kbps", "GB", "F", "mW", 204},
		{"Mbps", "auto", "", "", "", 400},
		{"MB/s", "bogus", "", "", "", 400},
		{"MB/s", "auto", "TB", "", "", 400},
		{"MB/s", "auto", "auto", "R", "", 400},
		{"MB/s", "auto", "auto", "°C", "kW", 400},
	} {
		req := httptest.NewRequest("POST", "/api/units", nil)
		req.Header.Set("X-Mimo-Disk", tc.disk)
		req.Header.Set("X-Mimo-Network", tc.network)
		if tc.memory != "" {
			req.Header.Set("X-Mimo-Memory", tc.memory)
		}
		if tc.temp != "" {
			req.Header.Set("X-Mimo-Temp", tc.temp)
		}
		if tc.power != "" {
			req.Header.Set("X-Mimo-Power", tc.power)
		}
		out := httptest.NewRecorder()
		mux.ServeHTTP(out, req)
		if out.Code != tc.status {
			t.Fatalf("%+v -> status %d, want %d", tc, out.Code, tc.status)
		}
	}
	var restored unitStore
	restored.register(http.NewServeMux(), path)
	want := rateUnits{Disk: "GB/s", Network: "Kbps", Memory: "GB", Temp: "°F", Power: "mW"}
	if s.get() != want || restored.get() != want {
		t.Fatal(s.get(), restored.get())
	}

	// Legacy two-field units.json still loads and fills defaults for new fields.
	legacyDir := filepath.Join(t.TempDir(), "legacy")
	os.MkdirAll(legacyDir, 0700)
	os.WriteFile(filepath.Join(legacyDir, "units.json"), []byte(`{"Disk":"MB/s","Network":"Gbps"}`), 0600)
	var legacy unitStore
	legacy.register(http.NewServeMux(), filepath.Join(legacyDir, "language"))
	wantLegacy := rateUnits{Disk: "MB/s", Network: "Gbps", Memory: "auto", Temp: "°C", Power: "W"}
	if legacy.get() != wantLegacy {
		t.Fatal(legacy.get())
	}
}

func TestRateConversions(t *testing.T) {
	for _, tc := range []struct {
		label string
		value float64
		want  string
	}{
		{"Kbps", 125, "1.00 Kbps"},
		{"Mbps", 125000, "1.00 Mbps"},
		{"Gbps", 125e6, "1.00 Gbps"},
		{"KB/s", 2500, "2.50 KB/s"},
		{"MiB/s", 1048576, "1.00 MiB/s"},
		{"MB/s", 1e6, "1.00 MB/s"},
		{"MB/s", 1, "<0.01 MB/s"},
		{"auto", 2048, "2.0 KiB/s"},
	} {
		u, _ := findUnit(networkUnits, tc.label)
		if got := u.formatRate(&tc.value); got != tc.want || u.formatRate(nil) != "—" {
			t.Fatalf("%s(%v)=%q want %q", tc.label, tc.value, got, tc.want)
		}
	}
	uGB, _ := findUnit(diskUnits, "GB/s")
	v := 2.5e9
	if got := uGB.formatRate(&v); got != "2.50 GB/s" {
		t.Fatal(got)
	}
	uMemGB, _ := findUnit(memoryUnits, "GB")
	if got := uMemGB.formatMemory(2e9); got != "2.00 GB" {
		t.Fatal(got)
	}
	if got := uMemGB.formatMemoryPair(4e9, 16e9); got != "4.0 / 16.0 GB" {
		t.Fatal(got)
	}
	uTempF, _ := findUnit(tempUnits, "°F")
	c := 50.0
	if got := uTempF.formatTemp(&c); got != "122.0 °F" {
		t.Fatal(got)
	}
	uTempK, _ := findUnit(tempUnits, "K")
	if got := uTempK.formatTemp(&c); got != "323.1 K" && got != "323.2 K" {
		t.Fatal(got)
	}
	uPowerMW, _ := findUnit(powerUnits, "mW")
	w := 14.3
	if got := uPowerMW.formatPower(&w); got != "14300 mW" {
		t.Fatal(got)
	}
}
