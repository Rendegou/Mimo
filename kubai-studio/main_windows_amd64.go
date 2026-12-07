// Run with go run ./kubai-studio. The loopback preview is opt-in.
package main

import (
	"context"
	"embed"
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

	"threadsmonitor/backend"
)

//go:embed live.html common.js desktop.js dial.js threads.js live.js kubai.js *.css *-LICENSE.txt
var assets embed.FS

func main() {
	port := flag.Uint("port", 0, "optional loopback preview port")
	flag.Parse()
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
	registerLanguage(mux)
	mux.HandleFunc("GET /api/threads", func(w http.ResponseWriter, r *http.Request) {
		snapshot, ok := d.CurrentThreads()
		if !ok {
			http.Error(w, "thread baseline unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(snapshot)
	})
	mux.HandleFunc("GET /api/samples", func(w http.ResponseWriter, r *http.Request) {
		after, _ := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
		status, frames := d.Since(after)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(struct {
			Started string
			Status  backend.Status
			Samples []backend.ResourceFrame
		}{started, status, frames})
	})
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
	if err := desktop(ctx, stop, d, mux); err != nil {
		log.Print(err)
	}
}
