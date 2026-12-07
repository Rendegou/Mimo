package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestLanguagePreference(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	loadLanguage()
	if filepath.Dir(languageFile) != filepath.Join(dir, "ThreadsMonitor") {
		t.Fatal("unexpected settings path")
	}
	mux := http.NewServeMux()
	registerLanguage(mux)
	for _, tt := range []struct {
		lang  string
		code  int
		label string
	}{
		{"en", 204, "Overview"}, {"unknown", 400, "Overview"}, {"zh-CN", 204, "系统总览"},
	} {
		req := httptest.NewRequest("POST", "/api/language", nil)
		req.Header.Set("X-Language", tt.lang)
		out := httptest.NewRecorder()
		mux.ServeHTTP(out, req)
		loadLanguage()
		if out.Code != tt.code || makeCards(nil)[0].title != tt.label {
			t.Fatalf("language %q: %d %q", tt.lang, out.Code, makeCards(nil)[0].title)
		}
	}
}
