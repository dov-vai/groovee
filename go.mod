module github.com/dov-vai/govee-sync

go 1.25.12

require (
	fyne.io/systray v1.12.2
	github.com/fsnotify/fsnotify v1.10.1
	github.com/godbus/dbus/v5 v5.2.2
)

require golang.org/x/sys v0.27.0 // indirect

replace fyne.io/systray => github.com/dov-vai/systray v0.0.0-20260727194156-eccb0e08e47e
