package main

import (
	"embed"

	"github.com/dov-vai/groovee/assets"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
)

//go:embed all:frontend/dist
var frontend embed.FS

// groovee-gui is the on-demand native configuration window. It is launched
// from the daemon's tray, edits the config file, and exits; the daemon reacts
// to the change. The config file is the only contract between them.
func main() {
	app := NewApp()
	err := wails.Run(&options.App{
		Title:            "groovee",
		Width:            780,
		Height:           900,
		MinWidth:         520,
		MinHeight:        480,
		BackgroundColour: &options.RGBA{R: 0x0c, G: 0x0c, B: 0x11, A: 255},
		AssetServer: &assetserver.Options{
			Assets: frontend,
		},
		// ProgramName is the WM_CLASS the shell matches to the .desktop entry.
		Linux: &linux.Options{
			Icon:        assets.Icon,
			ProgramName: "groovee-gui",
		},
		OnStartup: app.startup,
		Bind:      []interface{}{app},
	})
	if err != nil {
		println("Error:", err.Error())
	}
}
