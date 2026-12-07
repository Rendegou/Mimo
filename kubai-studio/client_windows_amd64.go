package main

import (
	"context"
	"log"
	"net/http"

	"github.com/wailsapp/wails/v3/pkg/application"
	"threadsmonitor/backend"
)

func desktop(ctx context.Context, stop context.CancelFunc, d *backend.Dashboard, mux *http.ServeMux) error {
	app := application.New(application.Options{
		Name:       "ThreadsMonitor",
		Assets:     application.AssetOptions{Handler: mux},
		Windows:    application.WindowsOptions{DisableQuitOnLastWindowClosed: true},
		OnShutdown: stop,
	})
	open := func() {
		if win, ok := app.Window.GetByName("dashboard"); ok {
			if win.IsMinimised() {
				win.UnMinimise()
			}
			win.Show().Focus()
			return
		}
		win := app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name: "dashboard", Title: "ThreadsMonitor", URL: "/live.html?desktop",
			Width: 1240, Height: 820, MinWidth: 600, MinHeight: 480, Frameless: true,
			BackgroundColour: application.NewRGB(22, 24, 29),
		})
		win.Show().Focus()
	}
	go func() {
		if err := runTray(ctx, d, open); err != nil {
			log.Print(err)
			open()
			<-ctx.Done()
		}
		app.Quit()
	}()
	return app.Run()
}
func registerRuntime(mux *http.ServeMux) {
	mux.Handle("/wails/", application.BundledAssetFileServer(assets))
}
