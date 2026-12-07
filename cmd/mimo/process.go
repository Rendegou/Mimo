package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
)

type processDetails struct {
	PID               uint32
	Status            string
	Path              string
	CommandLine       string
	CommandLineDenied bool
	CanReveal         bool
}

const (
	processRunning = "running"
	processExited  = "exited"
	processDenied  = "denied"
)

type processLookup func(pid uint32, created *uint64, readCommandLine bool) processDetails

func processIdentity(r *http.Request) (uint32, *uint64, bool) {
	pid, err := strconv.ParseUint(r.PathValue("pid"), 10, 32)
	if err != nil || pid == 0 {
		return 0, nil, false
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return 0, nil, false
	}
	if raw, ok := query["created"]; ok {
		if len(raw) != 1 {
			return 0, nil, false
		}
		created, err := strconv.ParseUint(raw[0], 10, 64)
		return uint32(pid), &created, err == nil
	}
	return uint32(pid), nil, true
}

func (p processDetails) revealable() bool {
	if p.Status != processRunning || !filepath.IsAbs(p.Path) {
		return false
	}
	info, err := os.Stat(p.Path)
	return err == nil && info.Mode().IsRegular()
}

func registerProcessDetails(mux *http.ServeMux, lookup processLookup, desktopCanReveal bool) {
	mux.HandleFunc("GET /api/process/{pid}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		pid, created, ok := processIdentity(r)
		if !ok {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		details := lookup(pid, created, true)
		details.CanReveal = desktopCanReveal && details.revealable()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(details)
	})
}

func desktopProcessRoutes(shared http.Handler, lookup processLookup, reveal func(string) error) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("/", shared)
	registerProcessDetails(mux, lookup, reveal != nil)
	mux.HandleFunc("POST /api/process/{pid}/reveal", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Mimo-Reveal") != "1" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		pid, created, ok := processIdentity(r)
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		details := lookup(pid, created, false)
		if !details.revealable() {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if reveal == nil {
			w.WriteHeader(http.StatusNotImplemented)
			return
		}
		if err := reveal(details.Path); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return mux
}
