package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"fyne.io/systray"
	"github.com/dov-vai/groovee/assets"
	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/daemon"
	"github.com/dov-vai/groovee/internal/govee"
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

// onTrayReady builds the tray menu and keeps it following the daemon's devices.
func onTrayReady(d *daemon.Daemon) {
	systray.SetIcon(assets.TrayIcon)
	systray.SetTitle("")

	t := &tray{d: d}
	// Every change reaches the tray, whoever made it: the tray itself, a GUI
	// window, a hand edit of the config, or the device. The status known so far
	// is handed over at once.
	d.OnStatus(t.update)
	// Reading the levels costs a UDP round trip, so don't make the menu wait.
	go d.RefreshBrightness()
}

// tray is the menu and its tooltip, rebuilt when the set of devices changes
// and refreshed in place otherwise.
type tray struct {
	d *daemon.Daemon

	mu    sync.Mutex
	shape []string
	built bool                  // the menu has been built at least once
	devs  []daemon.DeviceStatus // latest status, read by click handlers
	// done stops the click listeners of the menu being replaced.
	done   chan struct{}
	panels []devicePanel // one per device, same order as devs
}

// devicePanel is the four items that control one device, flat or in a submenu.
type devicePanel struct {
	video, audio, device, off *systray.MenuItem
}

// update shows the latest status. The menu is rebuilt only when its titles
// change, since a rebuild closes it under the pointer.
func (t *tray) update(devs []daemon.DeviceStatus) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.devs = slices.Clone(devs)
	if shape := menuShape(devs); needsRebuild(t.built, t.shape, shape) {
		t.shape = shape
		t.built = true
		t.rebuild(devs)
	}
	for i, p := range t.panels {
		if i < len(devs) {
			p.sync(devs[i])
		}
	}
	systray.SetTooltip(trayTooltip(devs))
}

// needsRebuild reports whether the menu must be replaced: before its first
// build, or when the titles differ. An empty set of devices has no panels, so
// the panels can't tell whether a build happened.
func needsRebuild(built bool, prev, shape []string) bool {
	return !built || !slices.Equal(prev, shape)
}

// deviceAt is the i-th device now, which a click acts on: the shape only holds
// names, so the same menu can end up pointing at a different device.
func (t *tray) deviceAt(i int) (daemon.DeviceStatus, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if i >= len(t.devs) {
		return daemon.DeviceStatus{}, false
	}
	return t.devs[i], true
}

// rebuild replaces the whole menu to match devs. Callers hold t.mu.
func (t *tray) rebuild(devs []daemon.DeviceStatus) {
	if t.done != nil {
		close(t.done)
	}
	done := make(chan struct{})
	t.done = done
	t.panels = nil
	systray.ResetMenu()

	mConfigure := systray.AddMenuItem("Configure…", "Open the configuration window")
	listen(done, mConfigure, launchGUI)
	systray.AddSeparator()

	switch {
	case len(devs) == 1:
		t.panels = append(t.panels, t.addPanel(done, 0, nil))
		systray.AddSeparator()
	case len(devs) > 1:
		for i, dev := range devs {
			sub := systray.AddMenuItem(deviceName(dev), "")
			t.panels = append(t.panels, t.addPanel(done, i, sub))
		}
		systray.AddSeparator()
		mAllOff := systray.AddMenuItem("All off", "Switch every device off")
		listen(done, mAllOff, func() { t.d.SetAllPower(false) })
		mAllOn := systray.AddMenuItem("All on", "Switch every device on")
		listen(done, mAllOn, func() { t.d.SetAllPower(true) })
		systray.AddSeparator()
	}
	if len(devs) > 0 {
		addBrightnessMenu(t.d, done)
		systray.AddSeparator()
	}

	mQuit := systray.AddMenuItem("Quit", "Exit groovee")
	listen(done, mQuit, systray.Quit)
}

// addPanel adds the items for the i-th device, under parent or at the top
// level when parent is nil, and wires them to the daemon.
func (t *tray) addPanel(done <-chan struct{}, i int, parent *systray.MenuItem) devicePanel {
	// Checkbox items: the desktop's tray menu only draws a checkmark on items
	// declared as checkable.
	add := func(title, tip string) *systray.MenuItem {
		if parent != nil {
			return parent.AddSubMenuItemCheckbox(title, tip, false)
		}
		return systray.AddMenuItemCheckbox(title, tip, false)
	}
	p := devicePanel{
		video:  add("Video sync", "Mirror monitor edges onto the bars"),
		audio:  add("Audio sync", "React to system audio"),
		device: add("Device", "Play the effect last picked on the Device tab"),
		off:    add("Off", "Switch the light off"),
	}
	// act runs f on the device this panel is for, as it is when clicked.
	act := func(f func(dev daemon.DeviceStatus)) func() {
		return func() {
			if dev, ok := t.deviceAt(i); ok {
				f(dev)
			}
		}
	}
	setMode := func(mode string) func() {
		return act(func(dev daemon.DeviceStatus) {
			if err := t.d.SetMode(dev.IP, mode); err != nil {
				log.Printf("switching %s to %q: %v", dev.IP, mode, err)
			}
		})
	}
	listen(done, p.video, setMode("video"))
	listen(done, p.audio, setMode("audio"))
	listen(done, p.device, act(func(dev daemon.DeviceStatus) {
		// Fails, and says so in the log, if nothing was ever picked.
		if err := t.d.ResumeDevice(dev.IP); err != nil {
			log.Printf("playing the device effect on %s: %v", dev.IP, err)
		}
	}))
	// Off is the power switch, so a second click switches the light back on.
	listen(done, p.off, act(func(dev daemon.DeviceStatus) { t.d.SetPower(dev.IP, !dev.On) }))
	return p
}

// sync marks the device's mode and power. The mode is kept while the light is
// off, so both marks can show at once.
func (p devicePanel) sync(dev daemon.DeviceStatus) {
	check := func(item *systray.MenuItem, on bool) {
		if on {
			item.Check()
		} else {
			item.Uncheck()
		}
	}
	check(p.video, dev.Mode == "video")
	check(p.audio, dev.Mode == "audio")
	check(p.device, config.IsDeviceMode(dev.Mode))
	check(p.off, !dev.On)
}

// listen runs f on each click of item until done closes, which is when the
// menu holding the item has been replaced. Removing the item closes its click
// channel, which is no click, so that ends it too.
func listen(done <-chan struct{}, item *systray.MenuItem, f func()) {
	go func() {
		for {
			select {
			case _, ok := <-item.ClickedCh:
				if !ok {
					return
				}
				f()
			case <-done:
				return
			}
		}
	}()
}

// deviceName is what the menu calls a device: the name given to it, else the
// product it is, else its model, else its address.
func deviceName(dev daemon.DeviceStatus) string {
	if dev.Name != "" {
		return dev.Name
	}
	if p, ok := govee.ProductFor(dev.Model); ok && p.Name != "" {
		return p.Name
	}
	if dev.Model != "" {
		return dev.Model
	}
	return dev.IP
}

// menuShape is the top-level item titles for devs. Two statuses with the same
// shape can share a menu, with only the checkmarks and tooltip updated.
func menuShape(devs []daemon.DeviceStatus) []string {
	titles := []string{"Configure…"}
	switch {
	case len(devs) == 1:
		titles = append(titles, "Video sync", "Audio sync", "Device", "Off")
	case len(devs) > 1:
		for _, dev := range devs {
			titles = append(titles, deviceName(dev))
		}
		titles = append(titles, "All off", "All on")
	}
	if len(devs) > 0 {
		titles = append(titles, "Brightness")
	}
	return append(titles, "Quit")
}

// trayTooltip is the app name, then one line per device with what it is doing.
// A tray icon has no room for a value and its menu can't hold a slider, so the
// tooltip is the only place the levels can actually be read.
func trayTooltip(devs []daemon.DeviceStatus) string {
	lines := []string{appName}
	for _, dev := range devs {
		lines = append(lines, deviceName(dev)+": "+modeLabel(dev))
	}
	return strings.Join(lines, "\n")
}

// modeLabel says what the device is doing, with its brightness once known.
func modeLabel(dev daemon.DeviceStatus) string {
	var label string
	switch {
	case !dev.On:
		label = "off"
	case dev.Mode == "video":
		label = "Video"
	case dev.Mode == "audio":
		label = "Audio"
	case config.IsDeviceMode(dev.Mode):
		label = "Device"
	default:
		label = "Idle"
	}
	if dev.Brightness > 0 {
		label += fmt.Sprintf(" · %d%%", dev.Brightness)
	}
	return label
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
			d.AdjustAllBrightness(notches * brightnessStep)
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

// addBrightnessMenu builds the Brightness submenu, which sets every device.
// Each level is watched by its own listener, since the number of items isn't
// known to the main select.
func addBrightnessMenu(d *daemon.Daemon, done <-chan struct{}) {
	parent := systray.AddMenuItem("Brightness", "Set the brightness of every device")
	for _, pct := range brightnessLevels {
		item := parent.AddSubMenuItem(fmt.Sprintf("%d%%", pct), "")
		listen(done, item, func() { d.SetAllBrightness(pct) })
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
