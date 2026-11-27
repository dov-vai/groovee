// Package daemon runs the sync pipeline and reacts to config-file changes. It's
// the long-lived half of the app; the GUI is spawned on demand and the config
// file is the only contract between them.
//
// Run's goroutine owns the pipeline's lifecycle. Everything that could start or
// stop it — a config change, a tray click, the screen locking, the machine
// suspending — is funnelled into that one loop, so starts and stops can't
// interleave and stopping never has to happen while holding a lock the running
// pipeline might want.
package daemon

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"time"

	"github.com/dov-vai/groovee/internal/app"
	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/govee"
	"github.com/dov-vai/groovee/internal/ipc"
	"github.com/dov-vai/groovee/internal/mathx"
	"github.com/dov-vai/groovee/internal/screen"
	"github.com/dov-vai/groovee/internal/session"
	"github.com/fsnotify/fsnotify"
)

// debounce coalesces bursts of filesystem events (an atomic save can emit
// several) into a single reload.
const debounce = 200 * time.Millisecond

// Restart pacing after the pipeline fails on its own.
const (
	minBackoff = time.Second
	maxBackoff = 30 * time.Second
	// settled is how long a pipeline must have run for its failure to count as
	// fresh trouble rather than a continuing outage, so a device that drops once
	// an hour doesn't inherit the backoff from last time.
	settled = 30 * time.Second
)

// Daemon owns the running effect and swaps it when the config changes.
type Daemon struct {
	ctx context.Context // base context, cancelled on shutdown

	reloads chan chan struct{} // reload requests from outside Run's loop
	blinks  chan []int         // blink requests from GUI windows
	tokens  chan string        // portal restore tokens from the pipeline

	// newPipeline builds the pipeline for a config; tests swap in one that
	// streams nothing.
	newPipeline func(config.Config, app.Hooks) pipeline

	// mu guards the fields the tray reads from its own goroutine. It is never
	// held while waiting on the pipeline.
	mu         sync.Mutex
	applied    config.Config // config currently running
	hasApplied bool          // whether applied has been set yet
	brightness int           // last level we set, 0 = not known yet
	// channel is the local socket open GUI windows connect to (nil if it
	// couldn't be opened); onBrightness tells the tray about a new level.
	channel      *ipc.Server
	onBrightness func(int)
	onMode       func(string) // tells the tray which mode is running

	// Owned by Run's goroutine; no locking.
	pipeline pipeline           // the current runner's pipeline
	cancel   context.CancelFunc // cancels the current runner
	done     chan struct{}      // closed when the current runner exits
	locked   bool               // screen is locked
	sleeping bool               // machine is suspending or shutting down

	// lightsOn is what we believe the device's power state to be, tracked rather
	// than queried because asking costs a round trip the device often won't
	// answer. It starts false: the daemon switches the lights off when it exits
	// and the device remembers that across a restart.
	lightsOn bool
	// userOff is set while the person has switched the lights off with the
	// power switch: the mode is kept but nothing runs, and lock, unlock and
	// resume leave it so. Picking something to play clears it; it isn't
	// stored, so a daemon restart forgets it.
	userOff bool

	// lights sends one-off device commands; sessionEvents watches lock and
	// sleep. Both are replaced in tests.
	lights        lights
	sessionEvents func(context.Context) (<-chan session.Event, error)
	powers        chan bool     // power switch requests from GUI windows
	repicks       chan struct{} // a mode picked again (the tray), which switches the lights on
}

// lights is how the daemon sends one-off commands to the device, outside the
// running pipeline.
type lights interface {
	SetPower(cfg config.Config, on bool) error
	SetPieces(cfg config.Config, mask byte) error
}

// lanLights sends them over the LAN, binding an ephemeral port each time so
// they never contend for :4002.
type lanLights struct{}

func (lanLights) controller(cfg config.Config) (*govee.LANController, error) {
	return govee.NewLANController(
		govee.Device{IP: cfg.Device.IP, Model: cfg.Device.Model},
		govee.WithListenPort(0),
	)
}

func (l lanLights) SetPower(cfg config.Config, on bool) error {
	c, err := l.controller(cfg)
	if err != nil {
		return err
	}
	defer c.Close()
	return c.SetPower(on)
}

func (l lanLights) SetPieces(cfg config.Config, mask byte) error {
	c, err := l.controller(cfg)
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

// pipeline is what the daemon runs: app.Pipeline, as far as the daemon needs.
type pipeline interface {
	Run(ctx context.Context) error
	Apply(cfg config.Config) bool
	Blink(segments []int) bool
}

// New creates an idle daemon. Call Run to start it.
func New() *Daemon {
	return &Daemon{
		reloads: make(chan chan struct{}, 8),
		blinks:  make(chan []int, 4),
		powers:  make(chan bool, 4),
		repicks: make(chan struct{}, 4),
		lights:  lanLights{},

		sessionEvents: watchSession,
		tokens:        make(chan string, 4),
		newPipeline: func(cfg config.Config, hooks app.Hooks) pipeline {
			return app.New(cfg, hooks)
		},
	}
}

// Run applies the current config, watches for changes, and reacts until ctx is
// cancelled. It blocks until then, tearing the running effect down on return.
func (d *Daemon) Run(ctx context.Context) error {
	// Under the lock: the tray may already be calling Reload, which needs it.
	d.mu.Lock()
	d.ctx = ctx
	d.mu.Unlock()

	// The local channel to open GUI windows. Without it everything still
	// works; windows just talk to the device directly.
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

	// Apply the starting config (missing file → defaults, i.e. "off").
	cfg, err := config.Load()
	if err != nil {
		log.Printf("config load failed, starting idle: %v", err)
		cfg = config.Default()
	}
	d.applyConfig(cfg)
	// Now that the device is known, read its brightness once, for the tray's
	// tooltip; the read is announced like any change.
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

		case on := <-d.powers:
			d.handlePower(on)

		case <-d.repicks:
			// Picking the mode already selected writes no change, so the
			// reload doesn't see a pick; it still means "play this".
			if d.userOff {
				d.handlePower(true)
			}

		case segments := <-d.blinks:
			// Off the loop: handing the blink to a stream can wait a frame,
			// and blinking the device directly takes about two seconds.
			go d.blink(d.pipeline, segments)

		case <-d.done:
			// The pipeline gave up by itself rather than being cancelled (it
			// only does that when retrying is pointless, e.g. a declined screen
			// share). Drop the handles so the daemon doesn't go on believing
			// something is running and skip restarting it later.
			d.pipeline = nil
			d.cancel = nil
			d.done = nil

		case token := <-d.tokens:
			d.persistToken(token)

		case ev := <-events:
			d.handleSession(ev)
		}
	}
}

// Reload re-reads the config file and swaps the running effect if it changed. A
// parse error keeps the last-good config running (logged, never fatal). Safe to
// call from another goroutine (e.g. the tray); it returns once the reload has
// been applied, so the caller can read CurrentMode straight after.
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

// SetMode switches the active sync mode: it rewrites the config file (so the GUI
// reflects the change) and applies it immediately. Used by the tray quick
// actions (Off / Video / Audio).
func (d *Daemon) SetMode(mode string) error {
	cfg, err := config.Load()
	if err != nil {
		d.mu.Lock()
		cfg = d.applied
		d.mu.Unlock()
	}
	cfg.Mode = mode
	if err := config.Save(cfg); err != nil {
		return err
	}
	d.Reload()
	if mode != "off" {
		select {
		case d.repicks <- struct{}{}:
		default:
		}
	}
	return nil
}

// ResumeDevice plays the device effect last picked on the Device tab again
// (the tray's Device item). Configs from before the tab only know a scene.
func (d *Daemon) ResumeDevice() error {
	cfg, err := config.Load()
	if err != nil {
		d.mu.Lock()
		cfg = d.applied
		d.mu.Unlock()
	}
	mode := cfg.DeviceMode
	if mode == "" && cfg.Scene != nil {
		mode = "scene"
	}
	if mode == "" {
		return errors.New("no device effect picked yet")
	}
	return d.SetMode(mode)
}

// SetBrightness sends a one-off brightness change (0-100) to the configured
// device. Brightness is deliberately not a config field — the device persists
// its own — so this touches neither the config file nor the running pipeline.
func (d *Daemon) SetBrightness(percent int) error {
	d.mu.Lock()
	cfg := d.applied
	d.mu.Unlock()
	if cfg.Device.IP == "" {
		return fmt.Errorf("no device configured")
	}
	percent = mathx.Clamp(percent, 1, 100)
	c, err := govee.NewLANController(
		govee.Device{IP: cfg.Device.IP, Model: cfg.Device.Model},
		govee.WithListenPort(0),
	)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := c.SetBrightness(percent); err != nil {
		return err
	}
	d.brightnessChanged(percent)
	return nil
}

// OnBrightness registers f to hear about every new brightness level (the tray
// shows it), whoever set it: the tray, a GUI window, or the device itself. A
// level already known is handed over at once, since the first read may have
// happened before f was registered.
func (d *Daemon) OnBrightness(f func(int)) {
	d.mu.Lock()
	d.onBrightness = f
	known := d.brightness
	d.mu.Unlock()
	if known > 0 {
		f(known)
	}
}

// OnModeChange registers f to hear the mode each time a config is applied, so
// the tray can mark it whoever changed it: the tray, a GUI window, a hand edit.
// The mode already running, if any, is handed over at once.
func (d *Daemon) OnModeChange(f func(string)) {
	d.mu.Lock()
	d.onMode = f
	cur, ok := d.applied.Mode, d.hasApplied
	d.mu.Unlock()
	if ok {
		f(cur)
	}
}

// brightnessChanged records a new level and announces it: to the tray, and to
// open GUI windows over the local channel.
func (d *Daemon) brightnessChanged(percent int) {
	d.mu.Lock()
	d.brightness = percent
	ch, notify := d.channel, d.onBrightness
	d.mu.Unlock()
	if ch != nil {
		ch.Broadcast(ipc.Message{Type: ipc.TypeBrightness, Brightness: percent})
	}
	if notify != nil {
		notify(percent)
	}
}

// handleMessage serves a request from a GUI window.
func (d *Daemon) handleMessage(m ipc.Message) {
	switch m.Type {
	case ipc.TypeBrightness:
		if err := d.SetBrightness(m.Brightness); err != nil {
			log.Printf("setting brightness for a window: %v", err)
		}
	case ipc.TypePower:
		select {
		case d.powers <- m.On: // the pipeline and power state belong to Run's loop
		default:
		}
	case ipc.TypeBlink:
		select {
		case d.blinks <- m.Segments: // the pipeline belongs to Run's loop
		default: // a burst of blinks: the ones already queued will do
		}
	}
}

// blink flashes segments: inside the running stream when there is one, so
// video or audio carries on, and on the device directly otherwise (a scene,
// off, or between retries; a scene resumes when the blink ends).
func (d *Daemon) blink(p pipeline, segments []int) {
	if p != nil && p.Blink(segments) {
		return
	}
	d.mu.Lock()
	cfg := d.applied
	d.mu.Unlock()
	if cfg.Device.IP == "" {
		return
	}
	layout, _ := app.Arrange(cfg)
	c, err := govee.NewLANController(
		govee.Device{IP: cfg.Device.IP, Model: cfg.Device.Model},
		govee.WithListenPort(0), govee.WithLayout(layout),
	)
	if err != nil {
		log.Printf("blinking: %v", err)
		return
	}
	defer c.Close()
	if err := govee.BlinkSegments(c, layout.Segments, segments); err != nil {
		log.Printf("blinking: %v", err)
	}
}

// AdjustBrightness nudges the brightness by delta percentage points and returns
// the new level. It's the scroll-wheel gesture's entry point.
//
// Relative changes need a starting point, and nothing tracks the device's level
// — so the first adjustment asks the device. That query needs port 4002, where
// replies are sent, which the daemon otherwise leaves free for the GUI's
// discovery; it's bound just for this one call, and if that fails we start from
// a middle value rather than failing the gesture.
func (d *Daemon) AdjustBrightness(delta int) (int, error) {
	d.mu.Lock()
	cfg := d.applied
	cur := d.brightness
	d.mu.Unlock()

	if cfg.Device.IP == "" {
		return 0, fmt.Errorf("no device configured")
	}
	if cur == 0 {
		var ok bool
		if cur, ok = queryBrightness(cfg); !ok {
			cur = assumedBrightness
		}
	}
	next := mathx.Clamp(cur+delta, 1, 100)
	if err := d.SetBrightness(next); err != nil {
		return 0, err
	}
	return next, nil
}

// Brightness reports the device's current brightness, or 0 when it can't be
// determined. It trusts the level we last set and only asks the device when we
// haven't set one yet, so repeated calls are cheap.
func (d *Daemon) Brightness() int {
	d.mu.Lock()
	cfg, cur := d.applied, d.brightness
	d.mu.Unlock()

	if cur != 0 {
		return cur
	}
	if cfg.Device.IP == "" {
		return 0
	}
	pct, ok := queryBrightness(cfg)
	if !ok {
		return 0
	}
	d.mu.Lock()
	d.brightness = pct
	d.mu.Unlock()
	return pct
}

// RefreshBrightness asks the device for its level and remembers it, since it
// also changes behind the daemon's back (the GUI's slider, the Govee app). It
// returns 0, keeping the remembered level, when the device doesn't answer or
// :4002 is busy.
func (d *Daemon) RefreshBrightness() int {
	d.mu.Lock()
	cfg := d.applied
	d.mu.Unlock()
	if cfg.Device.IP == "" {
		return 0
	}
	pct, ok := queryBrightness(cfg)
	if !ok {
		return 0
	}
	d.mu.Lock()
	changed := d.brightness != pct
	d.mu.Unlock()
	if changed {
		d.brightnessChanged(pct) // changed outside groovee: tell everyone
	}
	return pct
}

// assumedBrightness is where a relative adjustment starts when the device won't
// say where it is — mid-range, so the first nudge can go either way.
const assumedBrightness = 50

// queryBrightness reads the device's current brightness, reporting whether it
// got an answer. Unlike the rest of the daemon's device traffic this binds
// :4002, since that's where replies are sent; a failure there usually just means
// the GUI is mid-scan and holding the port.
func queryBrightness(cfg config.Config) (int, bool) {
	c, err := govee.NewLANController(govee.Device{IP: cfg.Device.IP, Model: cfg.Device.Model})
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

// CurrentMode reports the sync mode currently applied.
func (d *Daemon) CurrentMode() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.applied.Mode
}

// reload re-reads the config and, if anything changed, hands it to the running
// pipeline — which takes what it can live — or restarts it when it can't.
// Runs on Run's goroutine.
func (d *Daemon) reload() {
	cfg, err := config.Load()
	if err != nil {
		log.Printf("config reload failed, keeping current: %v", err)
		return
	}
	d.mu.Lock()
	same := d.hasApplied && reflect.DeepEqual(cfg, d.applied)
	d.mu.Unlock()
	if same {
		return
	}
	d.mu.Lock()
	prev, had := d.applied, d.hasApplied
	d.mu.Unlock()
	if had && !d.userOff {
		// A piece switched on or off: whatever plays, it's one command.
		oldMask, _ := prev.PieceMask()
		if mask, ok := cfg.PieceMask(); ok && mask != oldMask {
			if err := d.lights.SetPieces(cfg, mask); err != nil {
				log.Printf("switching pieces: %v", err)
			}
		}
	}
	if d.pipeline != nil && d.pipeline.Apply(cfg) {
		log.Printf("config changed → applied to the running mode %q", cfg.Mode)
		d.mu.Lock()
		d.applied = cfg
		d.mu.Unlock()
		d.syncSession() // a new lock preference may park or resume it right now
		return
	}
	log.Printf("config changed → mode %q", cfg.Mode)
	d.applyConfig(cfg)
}

// applyConfig stops the running effect and starts the one described by cfg,
// unless the session currently says the lights should stay parked.
func (d *Daemon) applyConfig(cfg config.Config) {
	d.stop()
	d.mu.Lock()
	prev, had := d.applied, d.hasApplied
	if d.userOff && had && picked(prev, cfg) {
		d.userOff = false // picking something to play switches the lights on
	}
	d.applied = cfg
	d.hasApplied = true
	notify := d.onMode
	d.mu.Unlock()
	if notify != nil {
		notify(cfg.Mode)
	}

	if d.wantRun(cfg) {
		d.start(cfg)
	}
}

// picked reports whether next picks something to play over prev: another
// mode (other than off), or a different effect in a device mode.
func picked(prev, next config.Config) bool {
	if next.Mode == "off" {
		return false
	}
	if next.Mode != prev.Mode {
		return true
	}
	return config.IsDeviceMode(next.Mode) && !reflect.DeepEqual(prev.DeviceEffect(), next.DeviceEffect())
}

// wantRun reports whether cfg's pipeline belongs running now: the session
// allows it and the person hasn't switched the lights off.
func (d *Daemon) wantRun(cfg config.Config) bool {
	return !d.userOff && shouldRun(cfg, d.locked, d.sleeping)
}

// handlePower applies the power switch. Off parks whatever runs, keeping the
// mode; on resumes it. Runs on Run's goroutine.
func (d *Daemon) handlePower(on bool) {
	d.mu.Lock()
	cfg, ok := d.applied, d.hasApplied
	d.mu.Unlock()
	if !ok {
		return
	}
	if !on {
		d.userOff = true
		d.stop() // let the pipeline leave streaming mode before the lights go out
		if err := d.setPower(cfg, false); err != nil {
			log.Printf("powering the lights off: %v", err)
		}
		d.lightsOn = false
		return
	}
	d.userOff = false
	if !drivesLights(cfg) {
		// Mode off runs nothing that would switch them on, so do it here.
		if err := d.setPower(cfg, true); err != nil {
			log.Printf("powering the lights on: %v", err)
		}
		d.lightsOn = true
		if d.cancel == nil && d.wantRun(cfg) {
			d.start(cfg)
		}
		return
	}
	// Restarted with the lights taken as off, so the start switches them on
	// and settles before streaming, whatever they're really doing: they may
	// have been switched off outside groovee (the Govee app, the button).
	d.stop()
	d.lightsOn = false
	if d.wantRun(cfg) {
		d.start(cfg)
	}
}

// setPower switches the lights on or off and tells open windows. A power-on
// also switches back off any piece that was: the device forgets that on every
// power cycle.
func (d *Daemon) setPower(cfg config.Config, on bool) error {
	if cfg.Device.IP == "" {
		return nil
	}
	if err := d.lights.SetPower(cfg, on); err != nil {
		return err
	}
	if on {
		if mask, ok := cfg.PieceMask(); ok {
			if err := d.lights.SetPieces(cfg, mask); err != nil {
				log.Printf("switching pieces: %v", err)
			}
		}
	}
	d.mu.Lock()
	ch := d.channel
	d.mu.Unlock()
	if ch != nil {
		ch.Broadcast(ipc.Message{Type: ipc.TypePower, On: on})
	}
	return nil
}

// handleSession folds a lock/sleep transition into the pipeline state. Done must
// be called when we're finished: for a suspend it's what releases the inhibitor
// and lets the machine actually go to sleep.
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
		// This is the last moment the device is reachable, so it's where the
		// exit preference is honoured rather than in the SIGTERM path — by the
		// time that arrives the network may already be going. Machines that
		// never report it (no logind) still fall back to the exit path.
		d.mu.Lock()
		cfg, ok := d.applied, d.hasApplied
		d.mu.Unlock()
		if !ok || !powerOffOnExit(cfg) {
			return // leave the lights alone; the pipeline dies with the process
		}
		d.sleeping = true
	}
	d.syncSession()
}

// powerOffOnExit reports whether the lights should be switched off when the
// daemon goes away.
//
// Mode "off" never counts: nothing was taken over, so the lights are however the
// user left them and it isn't ours to change.
func powerOffOnExit(cfg config.Config) bool {
	return drivesLights(cfg) && cfg.Session.OnExit != config.OnExitIgnore
}

// syncSession brings the pipeline in line with the session state, powering the
// lights off when the session takes them away and back on when it returns them.
//
// Powering off is the point: stopping alone leaves the device on its last
// non-streaming setting, which is why the bars used to pop back to a static
// color instead of going dark.
func (d *Daemon) syncSession() {
	d.mu.Lock()
	cfg, ok := d.applied, d.hasApplied
	d.mu.Unlock()
	if !ok {
		return
	}

	want := d.wantRun(cfg)
	if want == (d.cancel != nil) {
		return
	}
	if !want {
		d.stop() // let the pipeline leave streaming mode before the lights go out
		if err := d.setPower(cfg, false); err != nil {
			log.Printf("powering the lights off: %v", err)
		}
		d.lightsOn = false
		return
	}
	d.start(cfg) // starting is what switches them back on
}

// shouldRun reports whether cfg's pipeline belongs running given the session
// state. Mode "off" always counts as running — it holds an idle runner and there
// is nothing to park.
func shouldRun(cfg config.Config, locked, sleeping bool) bool {
	if cfg.Mode == "off" {
		return true
	}
	if sleeping {
		return false
	}
	if !locked {
		return true
	}
	switch cfg.Session.OnLock {
	case config.OnLockIgnore:
		return true
	case config.OnLockKeepAudio:
		// Video can't survive a lock either way: the compositor tears the screen
		// cast down, so there'd be nothing left to mirror. Device effects play
		// on the device itself, so they stay like audio does.
		return cfg.Mode == "audio" || config.IsDeviceMode(cfg.Mode)
	default: // config.OnLockOff
		return false
	}
}

// start launches the pipeline for cfg under a fresh cancellable context, which
// also switches the lights on — see supervise.
func (d *Daemon) start(cfg config.Config) {
	// Only switch the lights on when we think they're off. A config save also
	// comes through here, and there the device is already on and mid-stream: a
	// power command would be pointless, and worse than pointless, since the
	// device ignores the streaming handshake that follows one too closely (see
	// the settle below) and sits on its static scene instead.
	restorePower := drivesLights(cfg) && !d.lightsOn
	if restorePower {
		d.lightsOn = true // optimistic; supervise keeps trying until it lands
	}
	log.Printf("pipeline: starting mode %q (power on: %v)", cfg.Mode, restorePower)

	rctx, cancel := context.WithCancel(d.baseCtx())
	d.pipeline = d.newPipeline(cfg, app.Hooks{OnRestoreToken: d.reportToken})
	d.cancel = cancel
	d.done = make(chan struct{})

	p, done := d.pipeline, d.done
	go func() {
		defer close(done)
		d.supervise(rctx, p, cfg, restorePower)
	}()
}

// drivesLights reports whether cfg's pipeline actually drives the device. Mode
// "off" holds an idle runner and touches nothing.
func drivesLights(cfg config.Config) bool { return cfg.Mode != "off" }

// powerSettle is how long the device is given to finish switching on before the
// streaming handshake is sent after it. Only paid when the lights were off.
const powerSettle = 400 * time.Millisecond

// supervise runs the pipeline, restarting it after a failure until ctx is
// cancelled.
//
// Without this a single error stops syncing for good, with only a tray click to
// revive it — and the errors here are ordinary and temporary: the device
// unreachable for the seconds the network takes to return after a resume, or a
// screen cast the compositor dropped. Retrying video sync is only tolerable
// because the portal restore token makes a restart silent; a share the user
// actually declined is the one failure worth giving up on.
//
// cfg is the config p started with. It only serves for the device and the mode
// here, and changing either restarts the pipeline, so it can't go stale.
func (d *Daemon) supervise(ctx context.Context, p pipeline, cfg config.Config, restorePower bool) {
	backoff := minBackoff
	for {
		// Retried alongside the pipeline, not once up front: after a resume the
		// network is often not back yet, and streaming to a device we failed to
		// switch on would leave the bars dark with everything looking healthy.
		if restorePower {
			if err := d.setPower(cfg, true); err != nil {
				log.Printf("powering the lights on: %v", err)
			} else {
				restorePower = false
				// Let the device finish switching on before the streaming
				// handshake reaches it. Sent back to back, the handshake is
				// swallowed and the bars stay on their static scene while the
				// pipeline streams at them, looking healthy from here. This is
				// only ever paid when the lights were off to begin with, so it
				// costs nothing on a config save.
				select {
				case <-time.After(powerSettle):
				case <-ctx.Done():
					return
				}
			}
		}

		started := time.Now()
		err := p.Run(ctx)
		if ctx.Err() != nil {
			return // cancelled: a normal stop, not a failure
		}
		if errors.Is(err, screen.ErrDeclined) {
			log.Printf("mode %q: screen share declined, not retrying", cfg.Mode)
			return
		}
		if err != nil {
			log.Printf("mode %q failed: %v (retrying in %s)", cfg.Mode, err, backoff)
		} else {
			log.Printf("mode %q ended unexpectedly (retrying in %s)", cfg.Mode, backoff)
		}
		if time.Since(started) >= settled {
			backoff = minBackoff // it had been running fine; this is fresh trouble
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

// reportToken hands a portal restore token to Run's loop. The send must not
// block: this runs on the pipeline's goroutine, which Run may be waiting on in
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
// pipeline that just produced it — a fresh token every round, so it would never
// settle.
func (d *Daemon) persistToken(token string) {
	d.mu.Lock()
	if d.applied.Video.RestoreToken == token {
		d.mu.Unlock()
		return // portal reissued the same token; nothing to write
	}
	d.applied.Video.RestoreToken = token
	cfg := d.applied
	d.mu.Unlock()

	// Merge into what's on disk rather than writing our snapshot wholesale: the
	// user may have saved unrelated edits from the GUI since this pipeline
	// started, and those are still pending a debounced reload.
	if onDisk, err := config.Load(); err == nil {
		onDisk.Video.RestoreToken = token
		cfg = onDisk
	}
	if err := config.Save(cfg); err != nil {
		log.Printf("saving screen restore token: %v", err)
	}
}

// shutdown tears the pipeline down for good, leaving the lights off unless the
// config says otherwise. Runs on Run's goroutine.
//
// Stopping alone isn't enough: dropping out of streaming mode hands the device
// back to whatever static scene it held before, so the bars light up in some
// default the moment the daemon exits. That's the whole point of switching them
// off here.
//
// This is the fallback for every way out that isn't a system shutdown — a tray
// Quit, a logout, systemctl stop — and for machines whose logind never told us a
// shutdown was coming. Where it did, the lights are already parked.
func (d *Daemon) shutdown() {
	d.stop()

	d.mu.Lock()
	cfg, ok := d.applied, d.hasApplied
	d.mu.Unlock()
	if !ok || !d.lightsOn || !powerOffOnExit(cfg) {
		return
	}
	if err := d.setPower(cfg, false); err != nil {
		log.Printf("powering the lights off on exit: %v", err)
	}
}

// stop cancels the running pipeline and waits for its cleanup. Runs on Run's
// goroutine.
func (d *Daemon) stop() {
	if d.cancel == nil {
		return
	}
	started := time.Now()
	d.cancel()

	// Bounded, because this runs on Run's goroutine: a pipeline that refuses to
	// unwind would otherwise take the whole daemon with it — config reloads, the
	// tray (its menu actions wait on this loop), lock and shutdown handling, all
	// of it — with nothing in the log to say why. Abandoning the goroutine risks
	// a stale pipeline briefly talking to the device over its replacement, which
	// is a far better failure than a daemon frozen until it's killed.
	select {
	case <-d.done:
		log.Printf("pipeline: stopped in %s", time.Since(started).Round(time.Millisecond))
	case <-time.After(stopTimeout):
		log.Printf("pipeline: still unwinding after %s, carrying on without it", stopTimeout)
	}
	d.pipeline = nil
	d.cancel = nil
	d.done = nil
}

// stopTimeout is how long a cancelled pipeline gets to shut down before the
// daemon stops waiting for it. A healthy one takes about a millisecond.
const stopTimeout = 5 * time.Second
