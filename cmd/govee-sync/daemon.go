package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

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

	// Must be set before the event loop starts, not from onReady: the tray
	// publishes ItemIsMenu (= "every click just opens the menu") from whether a
	// tap handler exists, and it builds that property spec while onReady is
	// still running on its own goroutine. Setting it here makes left-click open
	// the config window; right-click keeps falling through to the menu.
	systray.SetOnTapped(launchGUI)
	systray.SetOnScroll(newScrollHandler(d))

	// systray.Run blocks on the calling goroutine until Quit.
	systray.Run(func() { onTrayReady(d) }, func() { stop() })

	stop()
	return <-daemonErr
}

// onTrayReady builds the tray menu and wires each item to a daemon action.
func onTrayReady(d *daemon.Daemon) {
	systray.SetIcon(trayIcon())
	systray.SetTitle("")
	setTrayTooltip(0)
	// Reading the level costs a UDP round trip, so don't make the menu wait.
	go setTrayTooltip(d.Brightness())

	mConfigure := systray.AddMenuItem("Configure…", "Open the configuration window")
	systray.AddSeparator()
	mVideo := systray.AddMenuItem("Video sync", "Mirror monitor edges onto the bars")
	mAudio := systray.AddMenuItem("Audio sync", "React to system audio")
	mOff := systray.AddMenuItem("Off", "Stop syncing")
	systray.AddSeparator()
	addBrightnessMenu(d)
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

// setTrayTooltip shows the current brightness on hover. A tray icon has no room
// for a value and its menu can't hold a slider, so the tooltip is the only place
// the level can actually be read. A non-positive pct means "not known yet".
func setTrayTooltip(pct int) {
	if pct <= 0 {
		systray.SetTooltip(appName)
		return
	}
	systray.SetTooltip(fmt.Sprintf("%s - %d%%", appName, pct))
}

// Scroll-wheel tuning. Qt-based hosts (Plasma among them) report one wheel
// notch as ±120; anything else is scaled by the same ratio so high-resolution
// wheels don't race away.
const (
	wheelNotch      = 120
	brightnessStep  = 5 // percentage points per notch
	scrollCoalesce  = 80 * time.Millisecond
	scrollQueueSize = 64
)

// newScrollHandler returns a scroll callback that adjusts device brightness.
//
// A single flick of the wheel delivers about ten events in as many hundred
// milliseconds, so the handler must not talk to the device per event. It only
// hands the delta to a worker, which gathers everything from the same flick and
// sends one command for the lot.
func newScrollHandler(d *daemon.Daemon) func(delta int32, orientation string) {
	deltas := make(chan int32, scrollQueueSize)

	go func() {
		var carry int32 // sub-notch remainder, kept so slow wheels still count
		for delta := range deltas {
			// Collect the rest of this flick before touching the device.
			timeout := time.After(scrollCoalesce)
		gather:
			for {
				select {
				case more := <-deltas:
					delta += more
				case <-timeout:
					break gather
				}
			}

			carry += delta
			notches := int(carry / wheelNotch)
			carry %= wheelNotch
			if notches == 0 {
				continue
			}
			pct, err := d.AdjustBrightness(notches * brightnessStep)
			if err != nil {
				log.Printf("adjusting brightness: %v", err)
				continue
			}
			setTrayTooltip(pct)
		}
	}()

	return func(delta int32, orientation string) {
		if orientation != "vertical" || delta == 0 {
			return
		}
		select {
		case deltas <- delta:
		default: // worker is busy on the device; dropping a notch beats blocking D-Bus
		}
	}
}

// brightnessLevels are the quick presets offered in the tray. A real slider
// isn't an option: the tray menu is a DBusMenu, whose spec has no slider widget,
// and this library stubs out the scroll-wheel gesture that would be the other
// way to do it. The GUI keeps the continuous control.
var brightnessLevels = []int{10, 25, 50, 75, 100}

// addBrightnessMenu builds the Brightness submenu. Each level is watched by its
// own goroutine, since the number of items isn't known to the main select.
func addBrightnessMenu(d *daemon.Daemon) {
	parent := systray.AddMenuItem("Brightness", "Set the device brightness")
	for _, pct := range brightnessLevels {
		item := parent.AddSubMenuItem(fmt.Sprintf("%d%%", pct), "")
		go func(item *systray.MenuItem, pct int) {
			for range item.ClickedCh {
				if err := d.SetBrightness(pct); err != nil {
					log.Printf("setting brightness to %d%%: %v", pct, err)
					continue
				}
				setTrayTooltip(pct)
			}
		}(item, pct)
	}
}

// appName is how the app introduces itself to the desktop.
const appName = "govee-sync"

// guiBinary is the native Wails config window launched by the tray.
const guiBinary = appName + "-gui"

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
