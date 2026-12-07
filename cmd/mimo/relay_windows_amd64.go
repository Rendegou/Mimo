package main

import (
	monitor "github.com/Rendegou/Mimo"
	"github.com/Rendegou/Mimo/backend"
	"net/http"
	"sync/atomic"
)

func init() {
	networkHelper = monitor.RunNetworkHelper
	registerRelay = func(mux *http.ServeMux, d *backend.Dashboard) {
		var pending atomic.Bool
		mux.HandleFunc("POST /api/network/authorize", func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Mimo-Network") != "request" || !pending.CompareAndSwap(false, true) {
				w.WriteHeader(409)
				return
			}
			defer pending.Store(false)
			frames := d.Recent(1)
			if len(frames) == 0 || frames[len(frames)-1].Resources == nil || frames[len(frames)-1].Resources.NetworkState != "denied" {
				w.WriteHeader(409)
				return
			}
			relay, err := monitor.RequestNetworkRelay()
			if err != nil {
				w.WriteHeader(403)
				return
			}
			if !d.AttachRelay(relay) {
				relay.Close()
				w.WriteHeader(409)
				return
			}
			w.WriteHeader(204)
		})
	}
}
