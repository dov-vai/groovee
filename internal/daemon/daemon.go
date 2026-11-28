// Package daemon drives the setup's devices and reacts to config-file changes.
// It's the long-lived half of the app; the GUI is spawned on demand and the
// config file is the only contract between them.
//
// Every device has its own runner (see device), and they all borrow the screen
// cast and audio recording from one shared capture hub. Run's goroutine owns
// the set of runners and each one's lifecycle. Everything that could start or
// stop a pipeline — a config change, a tray click, the screen locking, the
// machine suspending — is funnelled into that one loop, so starts and stops
// can't interleave and stopping never has to happen while holding a lock a
// running pipeline might want.
package daemon

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/dov-vai/groovee/internal/app"
	"github.com/dov-vai/groovee/internal/capture"
	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/govee"
	"github.com/dov-vai/groovee/internal/ipc"
	"github.com/dov-vai/groovee/internal/mathx"
	"github.com/dov-vai/groovee/internal/session"
	"github.com/fsnotify/fsnotify"
)

// debounce coalesces bursts of filesystem events (an atomic save can emit
// several) into a single reload.
const debounce = 200 * time.Millisecond

// Daemon runs every device in the setup and reshapes the set when the config
// changes.
type Daemon struct {
	ctx context.Context // base context, cancelled on shutdown
	hub *capture.Hub    // the screen cast and audio recording every device shares

	// Requests from outside Run's loop, each for the loop to carry out.
	reloads chan chan struct{} // re-read the config file
	powers  chan powerReq      // the power switch, from the tray or a window
	repicks chan string        // a mode picked again (the tray), which switches that device on
	blinks  chan blinkReq      // flash a device, from a window
	tokens  chan string        // portal restore tokens from the capture hub
	ended   chan ending        // a device's pipeline gave up by itself

	// newPipeline builds a device's pipeline; tests swap in one that streams
	// nothing.
	newPipeline func(config.DeviceConfig, app.Captures) pipeline

	// settle is how long a device is given between a stream starting or ending
	// and the power command or handshake that follows; powerSettle, shortened in
	// tests.
	settle time.Duration

	// lights sends one-off device commands; sessionEvents watches lock and
	// sleep. Both are replaced in tests.
	lights        lights
	sessionEvents func(context.Context) (<-chan session.Event, error)

	// notifyMu serializes the status announcements, which come from Run's loop
	// and from brightness changes on other goroutines: held from taking the
	// snapshot until onStatus has heard it, so the tray hears them in order and
	// the last one it hears is the latest status. Taken before mu, never while
	// holding it.
	notifyMu sync.Mutex

	// mu guards the fields the tray and windows read from their own goroutines.
	// It is never held while waiting on a pipeline.
	mu         sync.Mutex
	applied    config.Config // config currently running
	hasApplied bool          // whether applied has been set yet
	// status is what the tray shows of each device, in config order.
	status []DeviceStatus
	// channel is the local socket open GUI windows connect to (nil if it
	// couldn't be opened); onStatus tells the tray about a new status.
	channel  *ipc.Server
	onStatus func([]DeviceStatus)

	// Owned by Run's goroutine; no locking.
	devices  map[string]*device // by IP, one for each device in applied
	locked   bool               // screen is locked
	sleeping bool               // machine is suspending or shutting down
}

// DeviceStatus is what the tray shows of one device.
type DeviceStatus struct {
	IP, Name, Model string
	Mode            string // the mode in the config, kept while switched off
	// On is false while the person has switched the device off with its power
	// switch.
	On         bool
	Brightness int // 1-100, 0 while unknown
}

// powerReq is the power switch for the device at ip, or every device when ip
// is "".
type powerReq struct {
	ip string
	on bool
}

// blinkReq asks to flash segments of the device at ip; none means all of them.
type blinkReq struct {
	ip       string
	segments []int
}

// lights is how the daemon sends one-off commands to a device, outside its
// running pipeline.
type lights interface {
	SetPower(dev config.DeviceConfig, on bool) error
	SetPieces(dev config.DeviceConfig, mask byte) error
}

// lanLights sends them over the LAN, binding an ephemeral port each time so
// they never contend for :4002.
type lanLights struct{}

func (lanLights) controller(dev config.DeviceConfig) (*govee.LANController, error) {
	return govee.NewLANController(
		govee.Device{IP: dev.IP, Model: dev.Model},
		govee.WithListenPort(0),
	)
}

func (l lanLights) SetPower(dev config.DeviceConfig, on bool) error {
	c, err := l.controller(dev)
	if err != nil {
		return err
	}
	defer c.Close()
	return c.SetPower(on)
}

func (l lanLights) SetPieces(dev config.DeviceConfig, mask byte) error {
	c, err := l.controller(dev)
	if err != nil {
		return err
	}
	defer c.Close()
	return c.SetPieces(mask)
}

func watchSession(ctx context.Context) (<-chan session.Event, error) {
	w, err := session.Watch(ctx)
	if err != nil {
		return nil, err
	}
	return w.C, nil
}

// pipeline is what a device runs: app.Pipeline, as far as the daemon needs.
type pipeline interface {
	Run(ctx context.Context) error
	Apply(next config.DeviceConfig) bool
	Blink(segments []int) bool
}

// New creates an idle daemon. Call Run to start it.
func New() *Daemon {
	d := &Daemon{
		reloads: make(chan chan struct{}, 8),
		powers:  make(chan powerReq, 8),
		repicks: make(chan string, 4),
		blinks:  make(chan blinkReq, 4),
		tokens:  make(chan string, 4),
		ended:   make(chan ending),
		lights:  lanLights{},
		devices: map[string]*device{},
		settle:  powerSettle,

		sessionEvents: watchSession,
		newPipeline: func(dev config.DeviceConfig, caps app.Captures) pipeline {
			return app.New(dev, caps)
		},
	}
	d.hub = capture.NewHub(d.reportToken)
	return d
}

// Run applies the current config, watches for changes, and reacts until ctx is
// cancelled. It blocks until then, tearing every device down on return.
func (d *Daemon) Run(ctx context.Context) error {
	// Under the lock: the tray may already be calling Reload, which needs it.
	d.mu.Lock()
	d.ctx = ctx
	d.mu.Unlock()

	// The local channel to open GUI windows. Without it everything still
	// works; windows just talk to the devices directly.
	if ch, err := ipc.Listen(ipc.Path(), d.handleMessage); err != nil {
		log.Printf("local channel unavailable: %v", err)
	} else {
		defer ch.Close()
		d.mu.Lock()
		d.channel = ch
		d.mu.Unlock()
	}

	path, err := config.Path()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	// Apply the starting config (missing file → defaults, i.e. no devices).
	cfg, err := config.Load()
	if err != nil {
		log.Printf("config load failed, starting idle: %v", err)
		cfg = config.Default()
	}
	d.applyConfig(cfg)
	// Now that the devices are known, read their brightness once, for the
	// tray's tooltip; the reads are announced like any change.
	go d.RefreshBrightness()

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer watcher.Close()
	// Watch the directory, not the file: atomic saves replace the file via
	// rename, which would break a watch on the file itself.
	if err := watcher.Add(dir); err != nil {
		return err
	}
	log.Printf("watching %s", path)

	// A nil channel blocks forever in select, so a desktop with no lock or sleep
	// signals simply never takes that branch.
	events, err := d.sessionEvents(ctx)
	if err != nil {
		log.Printf("session events unavailable, lights stay as-is on lock/sleep: %v", err)
	}

	var timer *time.Timer
	timerC := make(<-chan time.Time) // nil until a timer is armed
	for {
		select {
		case <-ctx.Done():
			d.shutdown()
			return nil

		case event, ok := <-watcher.Events:
			if !ok {
				d.shutdown()
				return nil
			}
			if filepath.Clean(event.Name) != path {
				continue // some other file in the directory
			}
			if event.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename) == 0 {
				continue
			}
			if timer != nil {
				timer.Stop()
			}
			timer = time.NewTimer(debounce)
			timerC = timer.C

		case err, ok := <-watcher.Errors:
			if !ok {
				d.shutdown()
				return nil
			}
			log.Printf("watch error: %v", err)

		case <-timerC:
			timerC = nil
			d.reload()

		case ack := <-d.reloads:
			d.reload()
			if ack != nil {
				close(ack)
			}

		case req := <-d.powers:
			s := d.session()
			for _, dev := range d.targets(req.ip) {
				// All on is for the devices switched off; one already on is
				// left streaming. Switching one device on still restarts it,
				// which is how to revive lights switched off outside groovee.
				if req.ip == "" && req.on && !dev.userOff {
					continue
				}
				dev.power(req.on, s)
			}
			d.publishStatus()

		case ip := <-d.repicks:
			// Picking the mode already selected writes no change, so the
			// reload doesn't see a pick; it still means "play this".
			if dev, ok := d.devices[ip]; ok && dev.userOff {
				dev.power(true, d.session())
				d.publishStatus()
			}

		case req := <-d.blinks:
			dev, ok := d.devices[req.ip]
			if !ok {
				log.Printf("asked to blink %s, which isn't in the setup", req.ip)
				continue
			}
			// Off the loop: handing the blink to a stream can wait a frame,
			// and blinking the device directly takes about two seconds.
			go blink(dev.pipeline, dev.cfg, req.segments)

		case e := <-d.ended:
			e.dev.ended(e.done)

		case token := <-d.tokens:
			d.persistToken(token)

		case ev := <-events:
			d.handleSession(ev)
		}
	}
}

// Reload re-reads the config file and reshapes the running devices if it
// changed. A parse error keeps the last-good config running (logged, never
// fatal). Safe to call from another goroutine (e.g. the tray); it returns once
// the reload has been applied, so the caller can read Status straight after.
func (d *Daemon) Reload() {
	ctx := d.baseCtx()
	if ctx == nil {
		// Not started yet — the tray can be up before Run is. Nothing to do:
		// Run's initial load reads the same file this caller just wrote.
		return
	}
	ack := make(chan struct{})
	select {
	case d.reloads <- ack:
	case <-ctx.Done():
		return
	}
	select {
	case <-ack:
	case <-ctx.Done():
	}
}

// baseCtx returns the context Run was given, or nil if it hasn't started.
func (d *Daemon) baseCtx() context.Context {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.ctx
}

// SetMode switches the device at ip to mode: it rewrites the config file (so
// the GUI reflects the change) and applies it immediately, switching the device
// back on if the person had switched it off. Used by the tray quick actions.
func (d *Daemon) SetMode(ip, mode string) error {
	cfg := d.current()
	i := slices.IndexFunc(cfg.Devices, func(dev config.DeviceConfig) bool { return dev.IP == ip })
	if i < 0 {
		return fmt.Errorf("device %s isn't in the setup", ip)
	}
	cfg.Devices[i].Mode = mode
	if err := config.Save(cfg); err != nil {
		return err
	}
	d.Reload()
	if mode != "off" {
		select {
		case d.repicks <- ip:
		default:
		}
	}
	return nil
}

// ResumeDevice plays the device effect last picked on the device's Device tab
// again (the tray's Device item). Configs from before the tab only know a
// scene.
func (d *Daemon) ResumeDevice(ip string) error {
	dev, ok := d.current().Device(ip)
	if !ok {
		return fmt.Errorf("device %s isn't in the setup", ip)
	}
	mode := dev.DeviceMode
	if mode == "" && dev.Scene != nil {
		mode = "scene"
	}
	if mode == "" {
		return errors.New("no device effect picked yet")
	}
	return d.SetMode(ip, mode)
}

// current returns the config to edit: the file, or the config running when the
// file can't be read. The device list is the caller's own to change.
func (d *Daemon) current() config.Config {
	if cfg, err := config.Load(); err == nil {
		return cfg
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	cfg := d.applied
	cfg.Devices = slices.Clone(cfg.Devices)
	return cfg
}

// SetPower switches the device at ip on or off, keeping its mode: off parks
// whatever runs, on resumes it.
func (d *Daemon) SetPower(ip string, on bool) { d.requestPower(powerReq{ip, on}) }

// SetAllPower switches every device on or off, as SetPower does one.
func (d *Daemon) SetAllPower(on bool) { d.requestPower(powerReq{"", on}) }

// requestPower hands a power switch to Run's loop, which owns the pipelines
// and the power state.
func (d *Daemon) requestPower(req powerReq) {
	select {
	case d.powers <- req:
	default:
		log.Printf("dropped a power switch request; too many queued")
	}
}

// targets returns the device at ip, or every device in config order when ip
// is "". Runs on Run's goroutine.
func (d *Daemon) targets(ip string) []*device {
	if ip == "" {
		return d.ordered()
	}
	dev, ok := d.devices[ip]
	if !ok {
		log.Printf("power switch for %s, which isn't in the setup", ip)
		return nil
	}
	return []*device{dev}
}

// ordered returns the devices in config order. Runs on Run's goroutine.
func (d *Daemon) ordered() []*device {
	d.mu.Lock()
	defer d.mu.Unlock()
	devs := make([]*device, 0, len(d.applied.Devices))
	for _, c := range d.applied.Devices {
		devs = append(devs, d.devices[c.IP])
	}
	return devs
}

// session returns the session state devices run under. Runs on Run's
// goroutine.
func (d *Daemon) session() sessionState {
	d.mu.Lock()
	prefs := d.applied.Session
	d.mu.Unlock()
	return sessionState{prefs: prefs, locked: d.locked, sleeping: d.sleeping}
}

// Status reports every device in config order.
func (d *Daemon) Status() []DeviceStatus {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.status)
}

// OnStatus registers f to hear the status each time it changes — a mode, the
// power switch, a brightness, the set of devices — so the tray can follow it,
// whoever changed it: the tray, a GUI window, a hand edit, the device itself.
// The status already known is handed over at once, since the first reads may
// have happened before f was registered.
func (d *Daemon) OnStatus(f func([]DeviceStatus)) {
	d.notifyMu.Lock()
	defer d.notifyMu.Unlock()
	d.mu.Lock()
	d.onStatus = f
	known := slices.Clone(d.status)
	d.mu.Unlock()
	f(known)
}

// publishStatus rebuilds the status from the devices and announces it if it
// changed. Runs on Run's goroutine, after anything that may change a mode, the
// power switch or the set of devices.
func (d *Daemon) publishStatus() {
	d.notifyMu.Lock()
	defer d.notifyMu.Unlock()
	d.mu.Lock()
	brightness := map[string]int{}
	for _, s := range d.status {
		brightness[s.IP] = s.Brightness
	}
	next := make([]DeviceStatus, 0, len(d.applied.Devices))
	for _, c := range d.applied.Devices {
		next = append(next, DeviceStatus{
			IP: c.IP, Name: c.Name, Model: c.Model, Mode: c.Mode,
			On:         !d.devices[c.IP].userOff,
			Brightness: brightness[c.IP],
		})
	}
	changed := !slices.Equal(next, d.status)
	d.status = next
	notify, snap := d.onStatus, slices.Clone(next)
	d.mu.Unlock()
	if changed && notify != nil {
		notify(snap)
	}
}

// statusOf returns the status of the device at ip.
func (d *Daemon) statusOf(ip string) (DeviceStatus, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	i := slices.IndexFunc(d.status, func(s DeviceStatus) bool { return s.IP == ip })
	if i < 0 {
		return DeviceStatus{}, false
	}
	return d.status[i], true
}

// SetBrightness sends a one-off brightness change (1-100) to the device at ip.
// Brightness is deliberately not a config field — the device persists its own —
// so this touches neither the config file nor the running pipeline.
func (d *Daemon) SetBrightness(ip string, percent int) error {
	st, ok := d.statusOf(ip)
	if !ok {
		return fmt.Errorf("device %s isn't in the setup", ip)
	}
	percent = mathx.Clamp(percent, 1, 100)
	c, err := govee.NewLANController(
		govee.Device{IP: st.IP, Model: st.Model},
		govee.WithListenPort(0),
	)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := c.SetBrightness(percent); err != nil {
		return err
	}
	d.brightnessChanged(ip, percent)
	return nil
}

// SetAllBrightness sets every device to percent (the tray's presets).
func (d *Daemon) SetAllBrightness(percent int) {
	for _, st := range d.Status() {
		if err := d.SetBrightness(st.IP, percent); err != nil {
			log.Printf("%s: setting brightness: %v", st.IP, err)
		}
	}
}

// AdjustAllBrightness nudges every device's brightness by delta percentage
// points, each from its own level. It's the scroll-wheel gesture's entry point.
//
// Relative changes need a starting point, and nothing tracks a device's level
// — so the first adjustment asks the device. That query needs port 4002, where
// replies are sent, which the daemon otherwise leaves free for the GUI's
// discovery; it's bound just for this one call, and if that fails we start from
// a middle value rather than failing the gesture.
func (d *Daemon) AdjustAllBrightness(delta int) {
	for _, st := range d.Status() {
		cur := st.Brightness
		if cur == 0 {
			var ok bool
			if cur, ok = queryBrightness(govee.Device{IP: st.IP, Model: st.Model}); !ok {
				cur = assumedBrightness
			}
		}
		if err := d.SetBrightness(st.IP, mathx.Clamp(cur+delta, 1, 100)); err != nil {
			log.Printf("%s: adjusting brightness: %v", st.IP, err)
		}
	}
}

// RefreshBrightness asks every device for its level and remembers it, since it
// also changes behind the daemon's back (the GUI's slider, the Govee app). A
// device that doesn't answer, or :4002 being busy, keeps the remembered level.
func (d *Daemon) RefreshBrightness() {
	for _, st := range d.Status() {
		pct, ok := queryBrightness(govee.Device{IP: st.IP, Model: st.Model})
		if ok && pct != st.Brightness {
			d.brightnessChanged(st.IP, pct) // changed outside groovee: tell everyone
		}
	}
}

// brightnessChanged records a device's new level and announces it: to the
// tray, and to open GUI windows over the local channel.
func (d *Daemon) brightnessChanged(ip string, percent int) {
	d.notifyMu.Lock()
	d.mu.Lock()
	changed := false
	for i := range d.status {
		if d.status[i].IP == ip && d.status[i].Brightness != percent {
			d.status[i].Brightness = percent
			changed = true
		}
	}
	ch, notify, snap := d.channel, d.onStatus, slices.Clone(d.status)
	d.mu.Unlock()
	if changed && notify != nil {
		notify(snap)
	}
	d.notifyMu.Unlock()
	if ch != nil {
		ch.Broadcast(ipc.Message{Type: ipc.TypeBrightness, IP: ip, Brightness: percent})
	}
}

// assumedBrightness is where a relative adjustment starts when the device won't
// say where it is — mid-range, so the first nudge can go either way.
const assumedBrightness = 50

// queryBrightness reads the device's current brightness, reporting whether it
// got an answer. Unlike the rest of the daemon's device traffic this binds
// :4002, since that's where replies are sent; a failure there usually just means
// the GUI is mid-scan and holding the port.
func queryBrightness(dev govee.Device) (int, bool) {
	c, err := govee.NewLANController(dev)
	if err != nil {
		return 0, false
	}
	defer c.Close()
	st, err := c.Status()
	if err != nil || st.Brightness <= 0 {
		return 0, false
	}
	return st.Brightness, true
}

// handleMessage serves a request from a GUI window. Every one names its device.
func (d *Daemon) handleMessage(m ipc.Message) {
	if m.IP == "" {
		log.Printf("a window's %s request names no device; ignored", m.Type)
		return
	}
	switch m.Type {
	case ipc.TypeBrightness:
		if err := d.SetBrightness(m.IP, m.Brightness); err != nil {
			log.Printf("setting brightness for a window: %v", err)
		}
	case ipc.TypePower:
		d.requestPower(powerReq{m.IP, m.On})
	case ipc.TypeBlink:
		select {
		case d.blinks <- blinkReq{m.IP, m.Segments}: // the pipelines belong to Run's loop
		default: // a burst of blinks: the ones already queued will do
		}
	}
}

// blink flashes segments of the device cfg describes, or all of them when none
// are named: inside its running stream when there is one, so video or audio
// carries on, and on the device directly otherwise (a scene, off, or between
// retries; a scene resumes when the blink ends).
func blink(p pipeline, cfg config.DeviceConfig, segments []int) {
	layout, _ := app.Arrange(cfg)
	if len(segments) == 0 {
		segments = make([]int, layout.Segments)
		for i := range segments {
			segments[i] = i
		}
	}
	if p != nil && p.Blink(segments) {
		return
	}
	c, err := govee.NewLANController(
		govee.Device{IP: cfg.IP, Model: cfg.Model},
		govee.WithListenPort(0), govee.WithLayout(layout),
	)
	if err != nil {
		log.Printf("%s: blinking: %v", cfg.IP, err)
		return
	}
	defer c.Close()
	if err := govee.BlinkSegments(c, layout.Segments, segments); err != nil {
		log.Printf("%s: blinking: %v", cfg.IP, err)
	}
}

// reload re-reads the config and, if anything changed, reshapes the running
// devices to match. Runs on Run's goroutine.
func (d *Daemon) reload() {
	cfg, err := config.Load()
	if err != nil {
		log.Printf("config reload failed, keeping current: %v", err)
		return
	}
	d.applyConfig(cfg)
}

// applyConfig brings the set of devices in line with cfg: devices new to it
// start, devices gone from it stop as on exit, and each device kept takes its
// own changes — so editing one device never disturbs another. Runs on Run's
// goroutine.
func (d *Daemon) applyConfig(cfg config.Config) {
	d.mu.Lock()
	prev, had := d.applied, d.hasApplied
	d.mu.Unlock()
	if had && reflect.DeepEqual(cfg, prev) {
		return
	}
	s := sessionState{prefs: cfg.Session, locked: d.locked, sleeping: d.sleeping}

	// Only a changed setting is handed to the hub: it moves its token on with
	// each one the portal issues, and the applied one lags until it's saved.
	if !had || cfg.Capture.RestoreToken != prev.Capture.RestoreToken {
		d.hub.SetRestoreToken(cfg.Capture.RestoreToken)
	}
	if !had || cfg.Capture.AudioSource != prev.Capture.AudioSource {
		d.hub.SetAudioSource(cfg.Capture.AudioSource)
	}

	for ip, dev := range d.devices {
		if _, ok := cfg.Device(ip); !ok {
			log.Printf("%s: removed from the setup", ip)
			dev.shutdown(cfg.Session)
			delete(d.devices, ip)
		}
	}

	// A capture setting reaches a pipeline only when it opens its capture, and
	// the capture is shared: every device on it lets go before any starts
	// again, so it reopens with the new setting rather than staying open for
	// the devices that haven't restarted yet. A cleared token is the "pick a
	// different monitor" gesture.
	tokenCleared := had && prev.Capture.RestoreToken != "" && cfg.Capture.RestoreToken == ""
	sourceChanged := had && prev.Capture.AudioSource != cfg.Capture.AudioSource
	recapture := map[string]bool{}
	for ip, dev := range d.devices {
		if tokenCleared && dev.cfg.Mode == "video" || sourceChanged && dev.cfg.Mode == "audio" {
			if !dev.stop() {
				// Its lease goes back only once it unwinds, so the capture may
				// not close in between and the restarts share it as it was.
				log.Printf("%s: still unwinding; the old capture may stay in use", ip)
			}
			recapture[ip] = true
		}
	}

	sessionChanged := had && cfg.Session != prev.Session
	for _, next := range cfg.Devices {
		dev, ok := d.devices[next.IP]
		switch {
		case !ok:
			log.Printf("%s: added to the setup, mode %q", next.IP, next.Mode)
			dev = newDevice(d, next)
			d.devices[next.IP] = dev
			dev.begin(s)
		case recapture[next.IP] || !reflect.DeepEqual(dev.cfg, next):
			dev.apply(next, s)
		case sessionChanged:
			dev.syncSession(s) // a new lock preference may park or resume it right now
		}
	}

	d.mu.Lock()
	d.applied = cfg
	d.hasApplied = true
	d.mu.Unlock()
	d.publishStatus()
}

// setPower switches a device's lights on or off and tells open windows. A
// power-on also switches back off any piece that was: the device forgets that
// on every power cycle. Safe from any goroutine: supervise calls it too.
func (d *Daemon) setPower(dev config.DeviceConfig, on bool) error {
	if err := d.lights.SetPower(dev, on); err != nil {
		return err
	}
	if on {
		if mask, ok := dev.PieceMask(); ok {
			if err := d.lights.SetPieces(dev, mask); err != nil {
				log.Printf("%s: switching pieces: %v", dev.IP, err)
			}
		}
	}
	d.mu.Lock()
	ch := d.channel
	d.mu.Unlock()
	if ch != nil {
		ch.Broadcast(ipc.Message{Type: ipc.TypePower, IP: dev.IP, On: on})
	}
	return nil
}

// handleSession folds a lock/sleep transition into every device's state. Done
// must be called when we're finished: for a suspend it's what releases the
// inhibitor and lets the machine actually go to sleep.
func (d *Daemon) handleSession(ev session.Event) {
	defer ev.Done()

	log.Printf("session %s", ev.Kind)
	switch ev.Kind {
	case session.Locked:
		d.locked = true
	case session.Unlocked:
		d.locked = false
	case session.Sleeping:
		d.sleeping = true
	case session.Resumed:
		d.sleeping = false
	case session.ShuttingDown:
		// This is the last moment the devices are reachable, so it's where the
		// exit preference is honoured rather than in the SIGTERM path — by the
		// time that arrives the network may already be going. Machines that
		// never report it (no logind) still fall back to the exit path.
		if d.session().prefs.OnExit == config.OnExitIgnore {
			return // leave the lights alone; the pipelines die with the process
		}
		// Parked as for sleep: that powers off every device that drives its
		// lights (powerOffOnExit), and leaves those in mode off, which aren't
		// ours to touch.
		d.sleeping = true
	}
	s := d.session()
	for _, dev := range d.ordered() {
		dev.syncSession(s)
	}
}

// reportToken hands a portal restore token to Run's loop. The send must not
// block: this runs on a pipeline's goroutine, which Run may be waiting on in
// stop(). Dropping a token costs a picker prompt; blocking would cost the daemon.
func (d *Daemon) reportToken(token string) {
	select {
	case d.tokens <- token:
	default:
		log.Printf("dropped a screen restore token; the picker may reappear")
	}
}

// persistToken saves the portal's screen-share token so the next video start
// skips the picker.
//
// It updates the applied config in step with the file: without that, writing the
// token would look like an external edit to the watcher and restart the very
// pipelines that just produced it — a fresh token every round, so it would
// never settle.
func (d *Daemon) persistToken(token string) {
	d.mu.Lock()
	if d.applied.Capture.RestoreToken == token {
		d.mu.Unlock()
		return // portal reissued the same token; nothing to write
	}
	d.applied.Capture.RestoreToken = token
	cfg := d.applied
	d.mu.Unlock()

	// Merge into what's on disk rather than writing our snapshot wholesale: the
	// user may have saved unrelated edits from the GUI since the capture
	// opened, and those are still pending a debounced reload.
	if onDisk, err := config.Load(); err == nil {
		onDisk.Capture.RestoreToken = token
		cfg = onDisk
	}
	if err := config.Save(cfg); err != nil {
		log.Printf("saving screen restore token: %v", err)
	}
}

// shutdown tears every device down for good, each leaving its lights as the
// exit preference says, then closes the shared captures. Runs on Run's
// goroutine.
//
// This is the fallback for every way out that isn't a system shutdown — a tray
// Quit, a logout, systemctl stop — and for machines whose logind never told us a
// shutdown was coming. Where it did, the lights are already parked.
func (d *Daemon) shutdown() {
	prefs := d.session().prefs
	for _, dev := range d.ordered() {
		dev.shutdown(prefs)
	}
	d.hub.Close()
}
