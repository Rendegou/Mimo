package main

import (
	"context"
	"github.com/Rendegou/Mimo/backend"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Exercise the same POST and tray model used by a live dashboard, including
// the case where the tray opens before the next WebView is created.
func TestGPUSelectionLive(t *testing.T) {
	if os.Getenv("MIMO_GPU_TEST") == "" {
		t.Skip("requires working GPU Engine counters")
	}
	d, err := backend.StartDashboard(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	old := languageFile
	languageFile = filepath.Join(t.TempDir(), "language")
	defer func() { languageFile = old }()
	mux := http.NewServeMux()
	var prefs gpuSelection
	prefs.register(mux, d)
	deadline := time.Now().Add(8 * time.Second)
	for len(latestCards(d.Recent(1))) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("missing GPU readings")
		}
		time.Sleep(150 * time.Millisecond)
	}
	for _, gpu := range latestCards(d.Recent(1)) {
		req := httptest.NewRequest("POST", "/api/gpu", nil)
		req.Header.Set("X-Mimo-GPU", gpu.ID)
		out := httptest.NewRecorder()
		mux.ServeHTTP(out, req)
		if out.Code != 204 {
			t.Fatal(out.Code)
		}
		var restored gpuSelection
		restored.register(http.NewServeMux(), d)
		frames := d.Recent(60)
		cards := latestCards(frames)
		for _, p := range []*gpuSelection{&prefs, &restored} {
			id, pinned := p.resolve(cards)
			if !pinned || id != gpu.ID {
				t.Fatal(id, pinned)
			}
			tray := cardsForGPU(frames, id)[3]
			for _, c := range cards {
				if c.ID == id && tray.primary != number(&c.Percent, "%") {
					t.Fatal(tray.primary, c.Percent)
				}
			}
			t.Log(tray.details, tray.primary)
		}
	}
}
