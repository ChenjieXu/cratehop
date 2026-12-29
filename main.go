package main

import (
	"embed"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if err := wails.Run(desktopOptions(NewApp())); err != nil {
		println("Error:", err.Error())
		os.Exit(1)
	}
}

func desktopOptions(app *App) *options.App {
	cfg := app.cfg
	width := cfg.Window.Width
	if width <= 0 {
		width = 1024
	}
	height := cfg.Window.Height
	if height <= 0 {
		height = 768
	}

	return &options.App{
		Title:    "CrateHop",
		Width:    width,
		Height:   height,
		MinWidth: 920, MinHeight: 620,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 27, G: 38, B: 54, A: 1},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		Bind: []interface{}{
			app,
		},
	}
}
