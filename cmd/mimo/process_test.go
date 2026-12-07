package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProcessRoutes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "example program")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	lookups, opens := 0, 0
	var readArgs bool
	lookup := func(pid uint32, created *uint64, readCommandLine bool) processDetails {
		lookups++
		readArgs = readCommandLine
		switch {
		case created != nil && *created != 133820369765432100:
			return processDetails{PID: pid, Status: processExited}
		case pid == 8:
			return processDetails{PID: pid, Status: processDenied}
		case pid == 9:
			return processDetails{PID: pid, Status: processRunning, Path: path + ".missing"}
		default:
			return processDetails{PID: pid, Status: processRunning, Path: path, CommandLineDenied: true}
		}
	}
	preview := http.NewServeMux()
	registerProcessDetails(preview, lookup, false)
	desktop := desktopProcessRoutes(preview, lookup, func(got string) error {
		if got != path {
			t.Fatalf("revealed %q, want %q", got, path)
		}
		opens++
		if opens == 2 {
			return errors.New("file manager failed")
		}
		return nil
	})
	request := func(handler http.Handler, method, target, revealHeader string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, target, strings.NewReader(`{"path":"client-supplied"}`))
		if revealHeader != "" {
			r.Header.Set("X-Mimo-Reveal", revealHeader)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	for _, tt := range []struct {
		handler http.Handler
		target  string
		status  string
		reveal  bool
	}{
		{preview, "/api/process/7", processRunning, false},
		{desktop, "/api/process/7?created=133820369765432100", processRunning, true},
		{desktop, "/api/process/7?created=133820369765432101", processExited, false},
		{desktop, "/api/process/8", processDenied, false},
		{desktop, "/api/process/9", processRunning, false},
	} {
		w := request(tt.handler, http.MethodGet, tt.target, "")
		var got processDetails
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" ||
			w.Header().Get("Content-Type") != "application/json" || json.Unmarshal(w.Body.Bytes(), &got) != nil ||
			got.Status != tt.status || got.CanReveal != tt.reveal || !readArgs {
			t.Fatalf("%s: code %d, body %s", tt.target, w.Code, w.Body)
		}
		if got.Status != processRunning && (got.Path != "" || got.CommandLine != "") {
			t.Fatalf("%s returned fields from another process: %+v", tt.target, got)
		}
	}
	for _, suffix := range []string{"0", "-2", "4294967296", "x", "7?created=", "7?created=1&created=2", "7?created=%FF;", "7?created=18446744073709551616"} {
		w := request(desktop, http.MethodGet, "/api/process/"+suffix, "")
		if w.Code != 400 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("invalid input %q returned %d", suffix, w.Code)
		}
	}
	if lookups != 5 {
		t.Fatalf("invalid GET called lookup: %d lookups", lookups)
	}
	for _, tt := range []struct {
		handler http.Handler
		target  string
		header  string
		code    int
	}{
		{preview, "/api/process/7/reveal", "1", 404},
		{desktop, "/api/process/7/reveal", "", 403},
		{desktop, "/api/process/7/reveal", "2", 403},
		{desktop, "/api/process/0/reveal", "1", 404},
		{desktop, "/api/process/7/reveal?created=1", "1", 404},
		{desktop, "/api/process/7/reveal?created=%FF;", "1", 404},
		{desktop, "/api/process/8/reveal", "1", 404},
		{desktop, "/api/process/9/reveal", "1", 404},
		{desktop, "/api/process/7/reveal?created=133820369765432100&path=ignored", "1", 204},
		{desktop, "/api/process/7/reveal", "1", 500},
		{desktopProcessRoutes(preview, lookup, nil), "/api/process/7/reveal", "1", 501},
	} {
		w := request(tt.handler, http.MethodPost, tt.target, tt.header)
		if w.Code != tt.code {
			t.Fatalf("%s returned %d, want %d", tt.target, w.Code, tt.code)
		}
	}
	if lookups != 11 || readArgs || opens != 2 {
		t.Fatalf("lookups=%d, read command line=%t, opens=%d", lookups, readArgs, opens)
	}
}

func TestLocaleHistoryLimit(t *testing.T) {
	mux := http.NewServeMux()
	registerLanguage(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/locale.js", nil))
	if w.Code != 200 || !strings.HasSuffix(w.Body.String(), ";window.historyLimit=1800;") {
		t.Fatalf("unexpected locale response %d: %s", w.Code, w.Body)
	}
}
