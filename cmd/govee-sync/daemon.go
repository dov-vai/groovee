package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"

	"fyne.io/systray"
	"github.com/dov-vai/govee-sync/internal/daemon"
)

// runDaemon starts the always-on sync daemon with a system-tray icon. The
// daemon runs the effect selected in the config file and reacts to changes; the
// tray offers quick effect switches, a launcher for the config GUI, and exit.
func runDaemon(args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	d := daemon.New()
	daemonErr := make(chan error, 1)
	go func() { daemonErr <- d.Run(ctx) }()

	// A cancelled context (Ctrl-C / SIGTERM) must also unwind systray.Run,
	// which otherwise blocks until Quit.
	go func() {
		<-ctx.Done()
		systray.Quit()
	}()

	// systray.Run blocks on the calling goroutine until Quit.
	systray.Run(func() { onTrayReady(d) }, func() { stop() })

	stop()
	return <-daemonErr
}

// onTrayReady builds the tray menu and wires each item to a daemon action.
func onTrayReady(d *daemon.Daemon) {
	systray.SetIcon(trayIcon())
	systray.SetTitle("")
	systray.SetTooltip("govee-sync")

	mConfigure := systray.AddMenuItem("Configure…", "Open the configuration window")
	systray.AddSeparator()
	mVideo := systray.AddMenuItem("Video sync", "Mirror monitor edges onto the bars")
	mAudio := systray.AddMenuItem("Audio sync", "React to system audio")
	mOff := systray.AddMenuItem("Off", "Stop syncing")
	systray.AddSeparator()
	mQuit := systray.AddMenuItem("Quit", "Exit govee-sync")

	// Reflect the running mode with a checkmark.
	sync := func() {
		switch d.CurrentMode() {
		case "video":
			mVideo.Check()
			mAudio.Uncheck()
			mOff.Uncheck()
		case "audio":
			mVideo.Uncheck()
			mAudio.Check()
			mOff.Uncheck()
		default:
			mVideo.Uncheck()
			mAudio.Uncheck()
			mOff.Check()
		}
	}
	sync()

	setMode := func(mode string) {
		if err := d.SetMode(mode); err != nil {
			log.Printf("switching to %q: %v", mode, err)
		}
		sync()
	}

	go func() {
		for {
			select {
			case <-mConfigure.ClickedCh:
				launchGUI()
			case <-mVideo.ClickedCh:
				setMode("video")
			case <-mAudio.ClickedCh:
				setMode("audio")
			case <-mOff.ClickedCh:
				setMode("off")
			case <-mQuit.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()
}

// guiBinary is the native Wails config window launched by the tray.
const guiBinary = "govee-sync-gui"

// launchGUI spawns the config GUI (the govee-sync-gui binary) as a detached
// child process. It writes the config file and exits; the daemon reacts to the
// change on its own. The binary is looked up on PATH, then beside this
// executable.
func launchGUI() {
	name := guiBinary
	if _, err := exec.LookPath(name); err != nil {
		if self, e := os.Executable(); e == nil {
			name = filepath.Join(filepath.Dir(self), guiBinary)
		}
	}
	cmd := exec.Command(name)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		log.Printf("launching %s (build it: see gui/README.md): %v", guiBinary, err)
		return
	}
	go cmd.Wait() // reap the child when it exits
}

// trayIcon renders the PNG icon at runtime so no asset file is needed: two
// vertical light bars (what the H6046 is) on a transparent field, each a soft
// vertical gradient.
func trayIcon() []byte {
	const size = 22
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	drawBar(img, 5, 9, 3, 19, color.RGBA{0x22, 0xd3, 0xee, 0xff}, color.RGBA{0x3b, 0x82, 0xf6, 0xff})   // cyan→blue
	drawBar(img, 13, 17, 3, 19, color.RGBA{0xf4, 0x72, 0xb6, 0xff}, color.RGBA{0xfb, 0x92, 0x3c, 0xff}) // pink→orange

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}

// drawBar fills a rounded vertical bar in [x0,x1)×[y0,y1) with a top→bottom
// gradient from top to bot.
func drawBar(img *image.RGBA, x0, x1, y0, y1 int, top, bot color.RGBA) {
	for y := y0; y < y1; y++ {
		t := float64(y-y0) / float64(y1-y0-1)
		c := lerpRGBA(top, bot, t)
		for x := x0; x < x1; x++ {
			if (x == x0 || x == x1-1) && (y == y0 || y == y1-1) {
				continue // skip the four corners for a slight rounding
			}
			img.SetRGBA(x, y, c)
		}
	}
}

func lerpRGBA(a, b color.RGBA, t float64) color.RGBA {
	mix := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t) }
	return color.RGBA{R: mix(a.R, b.R), G: mix(a.G, b.G), B: mix(a.B, b.B), A: 0xff}
}
