package main

import (
	"embed"

	"github.com/dov-vai/groovee/assets"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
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
		// The tray respawns us on every click, so the guard lives here: a second
		// launch hands off over DBus and exits.
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "groovee-gui",
			OnSecondInstanceLaunch: func(options.SecondInstanceData) {
				// Unminimise is gtk_window_present, the only call that raises
				// and focuses, so it goes last.
				wruntime.Show(app.ctx)
				wruntime.WindowUnminimise(app.ctx)
			},
		},
		// ProgramName is the WM_CLASS the shell matches to the .desktop entry.
		Linux: &linux.Options{
			Icon:        assets.Icon,
			ProgramName: "groovee-gui",
		},
		OnStartup:     app.startup,
		OnBeforeClose: app.beforeClose,
		Bind:          []interface{}{app},
	})
	if err != nil {
		println("Error:", err.Error())
	}
}
