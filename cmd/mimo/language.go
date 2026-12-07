package main

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync/atomic"

	monitor "github.com/Rendegou/Mimo"
)

//go:embed en.json
var dictionary []byte
var english atomic.Bool
var translations map[string]string
var languageFile string

// Move the whole directory once. Never merge an older MCP key into an
// existing profile, including one where the user has disabled MCP.
func migrateDir(current, legacy string) string {
	if _, err := os.Lstat(current); os.IsNotExist(err) {
		if info, err := os.Lstat(legacy); err == nil && info.IsDir() {
			if err := os.Rename(legacy, current); err != nil {
				return legacy
			}
		}
	}
	return current
}

func loadLanguage() {
	if err := json.Unmarshal(dictionary, &translations); err != nil {
		panic(err)
	}
	if dir, err := os.UserConfigDir(); err == nil {
		languageFile = filepath.Join(migrateDir(filepath.Join(dir, "Mimo"), filepath.Join(dir, "ThreadsMonitor")), "language")
		data, _ := os.ReadFile(languageFile)
		english.Store(string(data) == "en")
	}
}

func tr(key string) string {
	if english.Load() && translations[key] != "" {
		return translations[key]
	}
	return key
}

func registerLanguage(mux *http.ServeMux) {
	mux.HandleFunc("GET /locale.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write([]byte("window.hostOS='" + runtime.GOOS + "';window.messages="))
		if english.Load() {
			w.Write(dictionary)
		} else {
			w.Write([]byte("{}"))
		}
		w.Write([]byte(";window.rateSettings="))
		json.NewEncoder(w).Encode(map[string]any{
			"current": dashboardUnits.get(),
			"Disk":    diskUnits,
			"Network": networkUnits,
			"Memory":  memoryUnits,
			"Temp":    tempUnits,
			"Power":   powerUnits,
		})
		w.Write([]byte(";window.historyLimit=" + strconv.Itoa(monitor.HistorySize) + ";"))
	})
	mux.HandleFunc("POST /api/language", func(w http.ResponseWriter, r *http.Request) {
		lang := r.Header.Get("X-Language")
		if lang != "en" && lang != "zh-CN" {
			w.WriteHeader(400)
			return
		}
		if languageFile == "" || os.MkdirAll(filepath.Dir(languageFile), 0700) != nil || os.WriteFile(languageFile, []byte(lang), 0600) != nil {
			w.WriteHeader(500)
			return
		}
		english.Store(lang == "en")
		w.WriteHeader(204)
	})
}
