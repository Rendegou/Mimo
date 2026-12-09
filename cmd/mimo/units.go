package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

type rateUnit struct {
	Label   string
	Divisor float64 // base units per displayed unit (0 for auto or non-linear)
}

var diskUnits = []rateUnit{
	{"auto", 0}, {"KB/s", 1e3}, {"MB/s", 1e6}, {"GB/s", 1e9},
	{"KiB/s", 1 << 10}, {"MiB/s", 1 << 20}, {"GiB/s", 1 << 30},
}
var networkUnits = []rateUnit{
	{"auto", 0}, {"KB/s", 1e3}, {"MB/s", 1e6}, {"KiB/s", 1 << 10},
	{"MiB/s", 1 << 20}, {"Kbps", 1e3 / 8}, {"Mbps", 1e6 / 8}, {"Gbps", 1e9 / 8},
}
var memoryUnits = []rateUnit{
	{"auto", 0}, {"MB", 1e6}, {"GB", 1e9}, {"MiB", 1 << 20}, {"GiB", 1 << 30},
}
var tempUnits = []rateUnit{
	{"°C", 0}, {"°F", 0}, {"K", 0},
}
var powerUnits = []rateUnit{
	{"W", 1}, {"mW", 1e-3},
}

type rateUnits struct {
	Disk    string
	Network string
	Memory  string `json:",omitempty"`
	Temp    string `json:",omitempty"`
	Power   string `json:",omitempty"`
}

var defaultUnits = rateUnits{
	Disk: "auto", Network: "auto", Memory: "auto", Temp: "°C", Power: "W",
}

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
func (u rateUnits) withDefaults() rateUnits {
	if u.Disk == "" {
		u.Disk = defaultUnits.Disk
	}
	if u.Network == "" {
		u.Network = defaultUnits.Network
	}
	if u.Memory == "" {
		u.Memory = defaultUnits.Memory
	}
	if u.Temp == "" {
		u.Temp = defaultUnits.Temp
	}
	if u.Power == "" {
		u.Power = defaultUnits.Power
	}
	return u
}
func (u rateUnits) valid() bool {
	_, d := findUnit(diskUnits, u.Disk)
	_, n := findUnit(networkUnits, u.Network)
	_, m := findUnit(memoryUnits, u.Memory)
	_, t := findUnit(tempUnits, u.Temp)
	_, p := findUnit(powerUnits, u.Power)
	return d && n && m && t && p
}
func (s *unitStore) get() rateUnits {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current.withDefaults()
}
func (s *unitStore) register(mux *http.ServeMux, languagePath string) {
	path := ""
	u := defaultUnits
	if languagePath != "" {
		path = filepath.Join(filepath.Dir(languagePath), "units.json")
		if data, err := os.ReadFile(path); err == nil {
			var saved rateUnits
			if json.Unmarshal(data, &saved) == nil {
				saved = saved.withDefaults()
				if saved.valid() {
					u = saved
				}
			}
		}
	}
	s.current = u
	mux.HandleFunc("POST /api/units", func(w http.ResponseWriter, r *http.Request) {
		cur := s.get()
		next := rateUnits{
			Disk:    r.Header.Get("X-Mimo-Disk"),
			Network: r.Header.Get("X-Mimo-Network"),
			Memory:  r.Header.Get("X-Mimo-Memory"),
			Temp:    r.Header.Get("X-Mimo-Temp"),
			Power:   r.Header.Get("X-Mimo-Power"),
		}
		if next.Memory == "" {
			next.Memory = cur.Memory
		}
		switch next.Temp {
		case "":
			next.Temp = cur.Temp
		case "C", "F":
			// Temperature labels remain unchanged in the UI and saved preferences.
			next.Temp = "°" + next.Temp
		}
		if next.Power == "" {
			next.Power = cur.Power
		}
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

func formatScaled(value float64, label string) string {
	if value > 0 && value < 0.01 {
		return "<0.01 " + label
	}
	precision := 2
	if value >= 1000 || value == 0 {
		precision = 0
	} else if value >= 10 {
		precision = 1
	}
	return fmt.Sprintf("%.*f %s", precision, value, label)
}

func (u rateUnit) formatRate(v *float64) string {
	if v == nil {
		return "—"
	}
	n := *v
	if u.Divisor > 0 {
		return formatScaled(n/u.Divisor, u.Label)
	}
	for _, unit := range []string{"B/s", "KiB/s", "MiB/s", "GiB/s"} {
		if n < 1024 || unit == "GiB/s" {
			return fmt.Sprintf("%.1f %s", n, unit)
		}
		n /= 1024
	}
	return "—"
}

func (u rateUnit) formatMemory(bytes uint64) string {
	n := float64(bytes)
	if u.Divisor > 0 {
		return formatScaled(n/u.Divisor, u.Label)
	}
	if n >= 1<<30 {
		return fmt.Sprintf("%.1f GiB", n/(1<<30))
	}
	return fmt.Sprintf("%.0f MiB", n/(1<<20))
}

func (u rateUnit) formatMemoryPair(used, total uint64) string {
	div, label := float64(1<<30), "GiB"
	if u.Divisor > 0 {
		div, label = u.Divisor, u.Label
	}
	a, b := float64(used)/div, float64(total)/div
	prec := 1
	if b >= 1000 {
		prec = 0
	}
	return fmt.Sprintf("%.*f / %.*f %s", prec, a, prec, b, label)
}

func (u rateUnit) formatTemp(c *float64) string {
	if c == nil {
		return "—"
	}
	v := *c
	switch u.Label {
	case "°F":
		return fmt.Sprintf("%.1f °F", v*9/5+32)
	case "K":
		return fmt.Sprintf("%.1f K", v+273.15)
	default:
		return fmt.Sprintf("%.1f °C", v)
	}
}

func (u rateUnit) formatPower(w *float64) string {
	if w == nil {
		return "—"
	}
	if u.Label == "mW" {
		return fmt.Sprintf("%.0f mW", math.Round(*w*1000))
	}
	return fmt.Sprintf("%.1f W", *w)
}
