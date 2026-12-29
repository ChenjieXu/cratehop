package main

import (
	"embed"

	"github.com/chenjiexu/cratehop/config"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := NewApp()

	// Load config for window dimensions
	cfg, err := config.Load()
	if err != nil {
		cfg = config.DefaultConfig()
	}
	app.cfg = cfg

	width := cfg.Window.Width
	if width <= 0 {
		width = 1024
	}
	height := cfg.Window.Height
	if height <= 0 {
		height = 768
	}

	err = wails.Run(&options.App{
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
	})

	if err != nil {
		println("Error:", err.Error())
	}
}
