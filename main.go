package main

import (
	"context"
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"

	"github.com/wowsims/forever-desktop/internal/app"
	"github.com/wowsims/forever-desktop/internal/store"
)

//go:embed all:frontend/dist
var assets embed.FS

// The type the UI calls as window.go.main.App: every method of app.App.
type App struct{ *app.App }

func main() {
	a := &App{app.New(store.Open(""))}
	stop := make(chan struct{})
	err := wails.Run(&options.App{
		Title:            "WoWSims",
		Width:            1280,
		Height:           880,
		MinWidth:         720,
		MinHeight:        560,
		AssetServer:      &assetserver.Options{Assets: assets},
		BackgroundColour: &options.RGBA{R: 11, G: 12, B: 16, A: 1},
		OnStartup:        func(context.Context) { app.Start(a.App, stop) },
		OnShutdown:       func(context.Context) { close(stop) },
		Bind:             []interface{}{a},
	})
	if err != nil {
		log.Fatal(err)
	}
}
