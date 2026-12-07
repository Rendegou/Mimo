package main

import (
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

func registerStartup(mux *http.ServeMux) {
	var mu sync.Mutex
	mux.HandleFunc("/api/startup", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var change *bool
		switch r.Method {
		case "GET":
		case "POST":
			value := r.Header.Get("X-Mimo-Startup")
			if value != "true" && value != "false" {
				w.WriteHeader(400)
				return
			}
			enabled := value == "true"
			change = &enabled
		default:
			w.WriteHeader(405)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		exe, err := os.Executable()
		if err != nil || !filepath.IsAbs(exe) {
			w.WriteHeader(500)
			return
		}
		enabled, err := startup(exe, change)
		if err != nil {
			w.WriteHeader(500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if enabled {
			w.Write([]byte("true"))
		} else {
			w.Write([]byte("false"))
		}
	})
}
