// Run with go run ./cmd/mimo. The loopback preview is opt-in.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"time"

	monitor "github.com/Rendegou/Mimo"
	"github.com/Rendegou/Mimo/backend"
	"github.com/Rendegou/Mimo/cmd/mimo/web"
)

var assets = web.Assets

var networkHelper func(string)
var registerRelay func(*http.ServeMux, *backend.Dashboard)

func main() {
	helper := flag.String("network-helper", "", "internal network sampler")
	port := flag.Uint("port", 0, "optional loopback preview port")
	background := flag.Bool("background", false, "start in the Windows notification area")
	flag.Parse()
	if *helper != "" {
		if networkHelper != nil {
			networkHelper(*helper)
		}
		return
	}
	launch, err := claimLaunch(*background, *port)
	if err != nil {
		log.Fatal(err)
	}
	if launch == nil {
		return
	}
	defer launch.close()
	loadLanguage()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	d, err := backend.StartDashboard(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer d.Close()

	started := strconv.FormatInt(time.Now().UnixNano(), 10)
	mux := http.NewServeMux()
	dashboardUnits.register(mux, languageFile)
	registerLanguage(mux)
	dashboardGPU.register(mux, d)
	registerStartup(mux)
	if registerRelay != nil {
		registerRelay(mux, d)
	}
	closeMCP := registerMCP(mux, d)
	defer closeMCP()
	registerIcons(mux)
	mux.HandleFunc("GET /api/threads", func(w http.ResponseWriter, r *http.Request) {
		snapshot, ok := d.CurrentThreads()
		if !ok {
			http.Error(w, "thread baseline unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(snapshot)
	})
	samples := func(w http.ResponseWriter, r *http.Request) {
		var targets []monitor.WatchTarget
		if r.Method == "POST" {
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&targets) != nil || len(targets) > 128 {
				w.WriteHeader(400)
				return
			}
		}
		after, _ := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
		for _, detail := range r.URL.Query()["detail"] {
			d.RequestDetail(detail)
		}
		status, frames := d.Since(after)
		gpuID, pinned := dashboardGPU.resolve(latestCards(frames))
		var watch []monitor.WatchValue
		if len(targets) > 0 && len(frames) > 0 {
			if last := frames[len(frames)-1].Resources; last != nil {
				watch = d.Watch(targets, last.CapturedMS)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(struct {
			GPU       string `json:",omitempty"`
			GPUPinned bool   `json:",omitempty"`
			Watch     []monitor.WatchValue
			Started   string
			Status    backend.Status
			Samples   []backend.ResourceFrame
		}{gpuID, pinned, watch, started, status, frames})
	}
	mux.HandleFunc("GET /api/samples", samples)
	mux.HandleFunc("POST /api/samples", samples)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/live.html", http.StatusTemporaryRedirect)
	})
	mux.Handle("/", http.FileServerFS(assets))
	registerRuntime(mux)
	if *port != 0 {
		ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", *port))
		if err != nil {
			log.Fatal(err)
		}
		host := ln.Addr().String()
		server := http.Server{ReadHeaderTimeout: 4 * time.Second, IdleTimeout: 45 * time.Second, WriteTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Host != host || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+host) {
				http.Error(w, "local access only", http.StatusForbidden)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
			w.Header().Set("X-Frame-Options", "DENY")
			mux.ServeHTTP(w, r)
		})}
		fmt.Println("http://" + host)
		go func() {
			if err := server.Serve(ln); err != nil && err != http.ErrServerClosed {
				log.Print(err)
				stop()
			}
		}()
		defer server.Close()
	}
	if err := desktop(ctx, stop, d, mux, launch); err != nil {
		log.Print(err)
	}
}
