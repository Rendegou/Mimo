package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

type rateUnit struct {
	Label   string
	Divisor float64 // bytes per displayed unit
}

var diskUnits = []rateUnit{{"auto", 0}, {"KB/s", 1000}, {"MB/s", 1e6}, {"KiB/s", 1024}, {"MiB/s", 1 << 20}}
var networkUnits = []rateUnit{{"auto", 0}, {"MB/s", 1e6}, {"MiB/s", 1 << 20}, {"Mbps", 1e6 / 8}, {"Gbps", 1e9 / 8}}

type rateUnits struct{ Disk, Network string }
type unitStore struct {
	mu      sync.Mutex
	current rateUnits
}

var dashboardUnits unitStore

func findUnit(options []rateUnit, label string) (rateUnit, bool) {
	for _, u := range options {
		if u.Label == label {
			return u, true
		}
	}
	return options[0], false
}
func (u rateUnits) valid() bool {
	_, d := findUnit(diskUnits, u.Disk)
	_, n := findUnit(networkUnits, u.Network)
	return d && n
}
func (s *unitStore) get() rateUnits {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current
}
func (s *unitStore) register(mux *http.ServeMux, languagePath string) {
	path := ""
	u := rateUnits{}
	if languagePath != "" {
		path = filepath.Join(filepath.Dir(languagePath), "units.json")
		data, err := os.ReadFile(path)
		if err != nil || json.Unmarshal(data, &u) != nil || !u.valid() {
			u = rateUnits{}
		}
	}
	if u.Disk == "" {
		u = rateUnits{"auto", "auto"}
	}
	s.current = u
	mux.HandleFunc("POST /api/units", func(w http.ResponseWriter, r *http.Request) {
		next := rateUnits{r.Header.Get("X-Mimo-Disk"), r.Header.Get("X-Mimo-Network")}
		if !next.valid() {
			w.WriteHeader(400)
			return
		}
		data, _ := json.Marshal(next)
		s.mu.Lock()
		defer s.mu.Unlock()
		if path == "" || os.MkdirAll(filepath.Dir(path), 0700) != nil || os.WriteFile(path, data, 0600) != nil {
			w.WriteHeader(500)
			return
		}
		s.current = next
		w.WriteHeader(204)
	})
}

func (u rateUnit) formatRate(v *float64) string {
	if v == nil {
		return "—"
	}
	n := *v
	if u.Divisor > 0 {
		n /= u.Divisor
		if n > 0 && n < 0.01 {
			return "<0.01 " + u.Label
		}
		precision := 2
		if n >= 1000 || n == 0 {
			precision = 0
		} else if n >= 10 {
			precision = 1
		}
		return fmt.Sprintf("%.*f %s", precision, n, u.Label)
	}
	for _, unit := range []string{"B/s", "KiB/s", "MiB/s", "GiB/s"} {
		if n < 1024 || unit == "GiB/s" {
			return fmt.Sprintf("%.1f %s", n, unit)
		}
		n /= 1024
	}
	return "—"
}
