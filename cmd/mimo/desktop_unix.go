//go:build linux || darwin

package main

import (
	"context"
	"github.com/Rendegou/Mimo/backend"
	"github.com/wailsapp/wails/v3/pkg/application"
	"net/http"
)

func registerIcons(*http.ServeMux) {}
func registerRuntime(mux *http.ServeMux) {
	mux.Handle("/wails/", application.BundledAssetFileServer(assets))
}

type desktopLaunch struct{}

func claimLaunch(bool, uint) (*desktopLaunch, error) { return &desktopLaunch{}, nil }
func (*desktopLaunch) close()                        {}

func desktop(ctx context.Context, stop context.CancelFunc, _ *backend.Dashboard, mux *http.ServeMux, _ *desktopLaunch) error {
	icon, err := assets.ReadFile("mimo.png")
	if err != nil {
		return err
	}
	desktopRoutes := desktopProcessRoutes(mux, lookupProcess, desktopRevealer())
	app := application.New(application.Options{Name: "Mimo", Icon: icon, Assets: application.AssetOptions{Handler: desktopRoutes},
		Mac: application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true}, OnShutdown: stop})
	win := app.Window.NewWithOptions(application.WebviewWindowOptions{Name: "dashboard", Title: "Mimo", URL: "/live.html", Width: 1240, Height: 820, MinWidth: 600, MinHeight: 480, BackgroundColour: application.NewRGB(22, 24, 29)})
	menu := app.NewMenu()
	menu.Add(tr("打开主窗口")).OnClick(func(*application.Context) { win.UnMinimise(); win.Show().Focus() })
	menu.Add(tr("退出监控")).OnClick(func(*application.Context) { app.Quit() })
	app.SystemTray.New().SetIcon(icon).SetMenu(menu)
	quit := context.AfterFunc(ctx, app.Quit)
	defer quit()
	return app.Run()
}
