package main

import (
	"bytes"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestPickerIcon(t *testing.T) {
	data := iconPNG(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"))
	image, err := png.Decode(bytes.NewReader(data))
	if err != nil || image.Bounds().Dx() != 32 || image.Bounds().Dy() != 32 {
		t.Fatalf("invalid application icon: %v", err)
	}
	mux := http.NewServeMux()
	registerIcons(mux)
	for _, id := range []string{"0", "not-a-pid", "4294967296"} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/icon/"+id, nil))
		if w.Code != http.StatusNotFound {
			t.Fatalf("invalid PID accepted: %s", id)
		}
	}
}
