package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	monitor "github.com/Rendegou/Mimo"
	"github.com/Rendegou/Mimo/backend"
)

// The tray can open before the WebView. Keep one selection for both, and
// persist explicit choices only. Windows can reassign LUIDs across boots.
type gpuChoice struct{ ID, Name string }
type gpuSelection struct {
	mu             sync.Mutex
	path           string
	saved, current gpuChoice
}

var dashboardGPU gpuSelection

func latestCards(frames []backend.ResourceFrame) []monitor.GPUReading {
	for i := len(frames) - 1; i >= 0; i-- {
		if r := frames[i].Resources; r != nil && len(r.GPUs) > 0 {
			return r.GPUs
		}
	}
	return nil
}
func (p *gpuSelection) resolve(cards []monitor.GPUReading) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, choice := range []gpuChoice{p.saved, p.current} {
		if choice.ID == "" {
			continue
		}
		match, count := -1, 0
		for i, c := range cards {
			if c.Name != choice.Name {
				continue
			}
			if c.ID == choice.ID {
				p.current = choice
				return c.ID, p.saved.ID != ""
			}
			match = i
			count++
		}
		if count == 1 {
			p.current = gpuChoice{cards[match].ID, choice.Name}
			return p.current.ID, p.saved.ID != ""
		}
	}
	if len(cards) > 0 {
		best := cards[0]
		for _, c := range cards[1:] {
			if c.Percent > best.Percent {
				best = c
			}
		}
		p.current = gpuChoice{best.ID, best.Name}
	}
	return p.current.ID, p.saved.ID != ""
}
func (p *gpuSelection) choose(cards []monitor.GPUReading, id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, c := range cards {
		if c.ID != id || id == "" {
			continue
		}
		choice := gpuChoice{id, c.Name}
		if p.saved == choice {
			p.current = choice
			return nil
		}
		if p.path != "" {
			if err := os.MkdirAll(filepath.Dir(p.path), 0700); err != nil {
				return err
			}
			data, _ := json.Marshal(choice)
			if err := os.WriteFile(p.path, data, 0600); err != nil {
				return err
			}
		}
		p.saved, p.current = choice, choice
		return nil
	}
	return fmt.Errorf("unknown GPU")
}
func (p *gpuSelection) register(mux *http.ServeMux, d *backend.Dashboard) {
	if languageFile != "" {
		p.path = filepath.Join(filepath.Dir(languageFile), "gpu.json")
		if data, err := os.ReadFile(p.path); err == nil {
			if json.Unmarshal(data, &p.saved) != nil {
				p.saved = gpuChoice{}
			}
		}
	}
	mux.HandleFunc("POST /api/gpu", func(w http.ResponseWriter, r *http.Request) {
		_, frames := d.Since(0)
		if err := p.choose(latestCards(frames), r.Header.Get("X-Mimo-GPU")); err != nil {
			w.WriteHeader(409)
			return
		}
		w.WriteHeader(204)
	})
}
