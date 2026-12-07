package main

import (
	"context"
	_ "embed"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/Rendegou/Mimo/backend"
	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed app.ico
var appIcon []byte

func desktop(ctx context.Context, stop context.CancelFunc, d *backend.Dashboard, mux *http.ServeMux, launch *desktopLaunch) error {
	migrateStartup()
	// Keep existing WebView preferences and watch lists across the executable rename.
	var profile string
	if languageFile != "" {
		dir := filepath.Dir(languageFile)
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		profile = filepath.Join(dir, "WebView")
		for _, name := range []string{"ThreadsMonitor.exe", "Mimo.exe"} {
			legacy := filepath.Join(filepath.Dir(dir), name)
			if info, err := os.Stat(filepath.Join(legacy, "EBWebView")); err == nil && info.IsDir() {
				profile = migrateDir(profile, legacy)
				break
			}
		}
	}
	// Keep executable updates off the optional HTTP preview server.
	desktopRoutes := desktopProcessRoutes(mux, lookupProcess, desktopRevealer())
	updater := &windowsUpdate{client: releaseClient(), quit: stop, lifetime: ctx}
	desktopRoutes.Handle("/api/update", updater)
	defer updater.cleanup()
	app := application.New(application.Options{
		Name:       "Mimo",
		Icon:       appIcon,
		Assets:     application.AssetOptions{Handler: desktopRoutes},
		Windows:    application.WindowsOptions{WebviewUserDataPath: profile, DisableQuitOnLastWindowClosed: true},
		OnShutdown: stop,
	})
	newDashboard := func() *application.WebviewWindow {
		return app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name: "dashboard", Title: "Mimo", URL: "/live.html?desktop",
			Width: 1240, Height: 820, MinWidth: 600, MinHeight: 480, Frameless: true,
			BackgroundColour: application.NewRGB(22, 24, 29),
		})
	}
	if !launch.background {
		newDashboard()
	}
	var opening sync.Mutex
	open := func() {
		opening.Lock()
		defer opening.Unlock()
		if win, ok := app.Window.GetByName("dashboard"); ok {
			if win.IsMinimised() {
				win.UnMinimise()
			}
			win.Show().Focus()
			return
		}
		newDashboard().Show().Focus()
	}
	stopListening := launch.listen(open)
	defer stopListening()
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
