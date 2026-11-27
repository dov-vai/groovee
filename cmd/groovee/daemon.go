package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"fyne.io/systray"
	"github.com/dov-vai/groovee/assets"
	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/daemon"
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
	systray.SetIcon(assets.TrayIcon)
	systray.SetTitle("")
	setTrayTooltip(0)
	// Every new level reaches the tooltip, whoever set it: the scroll and
	// presets here, a GUI window, or the device itself.
	d.OnBrightness(setTrayTooltip)
	// Reading the level costs a UDP round trip, so don't make the menu wait.
	go setTrayTooltip(d.Brightness())

	mConfigure := systray.AddMenuItem("Configure…", "Open the configuration window")
	systray.AddSeparator()
	// Checkbox items: the desktop's tray menu only draws a checkmark on items
	// declared as checkable.
	mVideo := systray.AddMenuItemCheckbox("Video sync", "Mirror monitor edges onto the bars", false)
	mAudio := systray.AddMenuItemCheckbox("Audio sync", "React to system audio", false)
	mDevice := systray.AddMenuItemCheckbox("Device", "Play the effect last picked on the Device tab", false)
	mOff := systray.AddMenuItemCheckbox("Off", "Stop syncing", false)
	systray.AddSeparator()
	addBrightnessMenu(d)
	systray.AddSeparator()
	mQuit := systray.AddMenuItem("Quit", "Exit groovee")

	// Reflect the running mode with a checkmark, kept current by the daemon
	// announcing each mode it applies, wherever the change came from.
	sync := func(mode string) {
		check := func(item *systray.MenuItem, on bool) {
			if on {
				item.Check()
			} else {
				item.Uncheck()
			}
		}
		check(mVideo, mode == "video")
		check(mAudio, mode == "audio")
		check(mDevice, config.IsDeviceMode(mode))
		check(mOff, mode == "off")
	}
	d.OnModeChange(sync)

	setMode := func(mode string) {
		if err := d.SetMode(mode); err != nil {
			log.Printf("switching to %q: %v", mode, err)
		}
		// A switch that failed (Scene before any scene was picked) leaves
		// the mark on the mode still running.
		sync(d.CurrentMode())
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
			case <-mDevice.ClickedCh:
				// Fails, and says so in the log, if nothing was ever picked.
				if err := d.ResumeDevice(); err != nil {
					log.Printf("playing the device effect: %v", err)
				}
				sync(d.CurrentMode())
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
		var lastScroll time.Time
		for delta := range deltas {
			// A new gesture starts from the device's actual level: it may have
			// been changed elsewhere since the daemon last set it, and starting
			// from a stale one would make the first notch jump.
			if time.Since(lastScroll) > gestureGap {
				d.RefreshBrightness()
			}
			lastScroll = time.Now()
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
			if _, err := d.AdjustBrightness(notches * brightnessStep); err != nil {
				log.Printf("adjusting brightness: %v", err)
			}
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

// gestureGap is how long the wheel must rest before the next scroll counts as a
// new gesture, which starts from a fresh read of the device's level.
const gestureGap = 2 * time.Second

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
				}
			}
		}(item, pct)
	}
}

// appName is how the app introduces itself to the desktop.
const appName = "groovee"

// guiBinary is the native Wails config window launched by the tray.
const guiBinary = appName + "-gui"

// launchGUI spawns the config GUI (the groovee-gui binary) as a detached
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
