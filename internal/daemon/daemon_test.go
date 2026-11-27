package daemon

import (
	"context"
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dov-vai/groovee/internal/app"
	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/ipc"
	"github.com/dov-vai/groovee/internal/session"
)

// TestPowerOffOnExit covers when leaving takes the lights with it. Exiting is
// the one transition with no counterpart to restore the lights, so the cases it
// must leave alone matter as much as the ones it acts on.
func TestPowerOffOnExit(t *testing.T) {
	cfg := func(mode, onExit string) config.Config {
		c := config.Default()
		c.Mode = mode
		c.Session.OnExit = onExit
		return c
	}
	tests := []struct {
		name string
		cfg  config.Config
		want bool
	}{
		{"syncing, default preference", cfg("video", config.OnExitOff), true},
		{"syncing, told to leave them", cfg("video", config.OnExitIgnore), false},
		{"audio counts too", cfg("audio", config.OnExitOff), true},
		{"not syncing, so not ours to touch", cfg("off", config.OnExitOff), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := powerOffOnExit(tt.cfg); got != tt.want {
				t.Fatalf("powerOffOnExit(%q, %q) = %v, want %v",
					tt.cfg.Mode, tt.cfg.Session.OnExit, got, tt.want)
			}
		})
	}
}

// waitMode polls the daemon until CurrentMode matches want or times out.
func waitMode(t *testing.T, d *Daemon, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if d.CurrentMode() == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("mode never became %q (still %q)", want, d.CurrentMode())
}

// TestReactsToConfigFile checks the daemon applies the initial config and swaps
// the running effect when the config file changes on disk. It exercises the
// load → watch → debounce → apply path without needing real hardware: the
// applied effect is recorded synchronously, so effects that can't actually run
// in a headless test still prove the reaction.
func TestReactsToConfigFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	d := New()
	runErr := make(chan error, 1)
	go func() { runErr <- d.Run(ctx) }()

	// No file yet → defaults, which is "off".
	waitMode(t, d, "off")

	// Write a config selecting audio mode; the watcher should react.
	cfg := config.Default()
	cfg.Device.IP = "192.168.1.50"
	cfg.Mode = "audio"
	if err := config.Save(cfg); err != nil {
		t.Fatalf("save: %v", err)
	}
	waitMode(t, d, "audio")

	// SetMode (the tray path) should switch back and persist to the file.
	if err := d.SetMode("off"); err != nil {
		t.Fatalf("SetMode: %v", err)
	}
	waitMode(t, d, "off")

	got, err := config.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.Mode != "off" {
		t.Fatalf("config file not updated by SetMode: mode=%q", got.Mode)
	}

	cancel()
	select {
	case <-runErr:
	case <-time.After(2 * time.Second):
		t.Fatal("daemon did not shut down on cancel")
	}
}

// idlePipeline classifies changes like the real pipeline but streams nothing,
// counting how often it was started.
type idlePipeline struct {
	*app.Pipeline
	starts *atomic.Int32
}

func (p idlePipeline) Run(ctx context.Context) error {
	p.starts.Add(1)
	<-ctx.Done()
	return nil
}

// A tuning change reaches the running pipeline without restarting it — for
// video, a restart is a visible pause while the screen cast reopens — while a
// mode change still starts afresh.
func TestTuningChangeDoesNotRestart(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := config.Default()
	cfg.Mode = "audio"
	cfg.Device.IP = "127.0.0.1" // power commands go nowhere
	if err := config.Save(cfg); err != nil {
		t.Fatalf("save: %v", err)
	}

	var starts atomic.Int32
	d := New()
	d.newPipeline = func(cfg config.Config, hooks app.Hooks) pipeline {
		return idlePipeline{app.New(cfg, hooks), &starts}
	}
	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- d.Run(ctx) }()
	defer func() {
		cancel()
		<-runErr
	}()

	waitFor(t, "the first start", func() bool { return starts.Load() == 1 })

	cfg.Audio.BassBounce.Gain = 2.5
	if err := config.Save(cfg); err != nil {
		t.Fatalf("save: %v", err)
	}
	waitFor(t, "the gain change to be adopted", func() bool {
		d.mu.Lock()
		defer d.mu.Unlock()
		return d.applied.Audio.BassBounce.Gain == 2.5
	})
	time.Sleep(50 * time.Millisecond) // a restart would have started by now
	if n := starts.Load(); n != 1 {
		t.Fatalf("pipeline started %d times after a gain change, want it kept running (1)", n)
	}

	cfg.Mode = "video"
	if err := config.Save(cfg); err != nil {
		t.Fatalf("save: %v", err)
	}
	waitFor(t, "a restart for the mode change", func() bool { return starts.Load() == 2 })
	if got := d.CurrentMode(); got != "video" {
		t.Errorf("mode = %q after the restart, want video", got)
	}
}

// waitFor polls cond until it holds or a deadline passes.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A scene runs on the device itself, so "keep audio" on lock keeps it too.
func TestShouldRunSceneOnLock(t *testing.T) {
	cfg := config.Default()
	cfg.Mode = "scene"
	cfg.Session.OnLock = config.OnLockKeepAudio
	if !shouldRun(cfg, true, false) {
		t.Error("scene with keepAudio stopped on lock, want it kept")
	}
	cfg.Session.OnLock = config.OnLockOff
	if shouldRun(cfg, true, false) {
		t.Error("scene with onLock off kept running on lock, want it stopped")
	}
}

// Every device effect plays on the device itself, so keepAudio keeps it like
// a scene.
func TestShouldRunDeviceEffectsOnLock(t *testing.T) {
	cfg := config.Default()
	cfg.Session.OnLock = config.OnLockKeepAudio
	for _, mode := range []string{"music", "color", "diy"} {
		cfg.Mode = mode
		if !shouldRun(cfg, true, false) {
			t.Errorf("%s with keepAudio stopped on lock, want it kept", mode)
		}
	}
}

// Daemons in these tests must never take the real daemon's socket: give the
// whole package its own runtime directory.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "groovee-daemon-test-")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_RUNTIME_DIR", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// A window asking for a brightness gets it set and announced back, and a
// change made from the tray is announced to the window too.
func TestBrightnessOverTheChannel(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := config.Default()
	cfg.Device.IP = "127.0.0.1" // brightness commands go nowhere
	if err := config.Save(cfg); err != nil {
		t.Fatalf("save: %v", err)
	}

	d := New()
	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- d.Run(ctx) }()
	defer func() {
		cancel()
		<-runErr
	}()

	var c *ipc.Client
	waitFor(t, "the daemon's socket", func() bool {
		var err error
		c, err = ipc.Dial(ipc.Path())
		return err == nil
	})
	defer c.Close()

	next := func() ipc.Message {
		select {
		case m := <-c.Messages():
			return m
		case <-time.After(2 * time.Second):
			t.Fatal("no announcement")
		}
		return ipc.Message{}
	}

	if err := c.Send(ipc.Message{Type: ipc.TypeBrightness, Brightness: 55}); err != nil {
		t.Fatal(err)
	}
	if m := next(); m.Type != ipc.TypeBrightness || m.Brightness != 55 {
		t.Errorf("after asking for 55%%, announced %+v", m)
	}
	if got := d.Brightness(); got != 55 {
		t.Errorf("daemon's brightness = %d, want 55", got)
	}

	if err := d.SetBrightness(30); err != nil { // as the tray does
		t.Fatal(err)
	}
	if m := next(); m.Brightness != 30 {
		t.Errorf("after the tray set 30%%, announced %+v", m)
	}
}

// blinkRecorder is a pipeline that streams nothing but records blinks, as a
// streaming one would take them.
type blinkRecorder struct {
	idlePipeline
	blinks chan []int
}

func (b blinkRecorder) Blink(segments []int) bool {
	b.blinks <- segments
	return true
}

// A window's blink request reaches the running pipeline, which blinks inside
// its stream rather than being stopped.
func TestBlinkReachesThePipeline(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := config.Default()
	cfg.Mode = "audio"
	cfg.Device.IP = "127.0.0.1"
	if err := config.Save(cfg); err != nil {
		t.Fatalf("save: %v", err)
	}

	var starts atomic.Int32
	blinks := make(chan []int, 1)
	d := New()
	d.newPipeline = func(cfg config.Config, hooks app.Hooks) pipeline {
		return blinkRecorder{idlePipeline{app.New(cfg, hooks), &starts}, blinks}
	}
	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- d.Run(ctx) }()
	defer func() {
		cancel()
		<-runErr
	}()
	waitFor(t, "the first start", func() bool { return starts.Load() == 1 })

	var c *ipc.Client
	waitFor(t, "the daemon's socket", func() bool {
		var err error
		c, err = ipc.Dial(ipc.Path())
		return err == nil
	})
	defer c.Close()
	if err := c.Send(ipc.Message{Type: ipc.TypeBlink, Segments: []int{10, 11}}); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-blinks:
		if len(got) != 2 || got[0] != 10 || got[1] != 11 {
			t.Errorf("pipeline blinked %v, want [10 11]", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the blink never reached the pipeline")
	}
	if n := starts.Load(); n != 1 {
		t.Errorf("pipeline started %d times, want 1 (a blink mustn't restart it)", n)
	}
}

// Every applied mode is announced, so the tray can mark it, whoever changed it.
func TestModeChangesAreAnnounced(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := config.Default()
	cfg.Device.IP = "127.0.0.1"
	if err := config.Save(cfg); err != nil {
		t.Fatalf("save: %v", err)
	}

	var starts atomic.Int32
	modes := make(chan string, 4)
	d := New()
	d.OnModeChange(func(m string) { modes <- m })
	d.newPipeline = func(cfg config.Config, hooks app.Hooks) pipeline {
		return idlePipeline{app.New(cfg, hooks), &starts}
	}
	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- d.Run(ctx) }()
	defer func() {
		cancel()
		<-runErr
	}()

	next := func() string {
		select {
		case m := <-modes:
			return m
		case <-time.After(2 * time.Second):
			t.Fatal("no mode announced")
		}
		return ""
	}
	if m := next(); m != "off" {
		t.Errorf("first announced mode %q, want off", m)
	}
	cfg.Mode = "audio"
	if err := config.Save(cfg); err != nil {
		t.Fatalf("save: %v", err)
	}
	if m := next(); m != "audio" {
		t.Errorf("after switching, announced %q, want audio", m)
	}
}

// Registering for brightness hands over the level already known, so a tray
// that appears after the first read still shows it.
func TestOnBrightnessReportsTheKnownLevel(t *testing.T) {
	d := New()
	d.brightnessChanged(40)
	got := 0
	d.OnBrightness(func(p int) { got = p })
	if got != 40 {
		t.Errorf("registering got %d, want the known 40", got)
	}
}

// startIdle runs a daemon on cfg with an idle pipeline, returning it and a
// stop func.
func startIdle(t *testing.T, cfg config.Config) (*Daemon, *atomic.Int32, func()) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := config.Save(cfg); err != nil {
		t.Fatalf("save: %v", err)
	}
	starts := new(atomic.Int32)
	d := New()
	d.newPipeline = func(cfg config.Config, hooks app.Hooks) pipeline {
		return idlePipeline{app.New(cfg, hooks), starts}
	}
	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- d.Run(ctx) }()
	waitMode(t, d, cfg.Mode)
	return d, starts, func() {
		cancel()
		<-runErr
	}
}

// The tray's Device item plays the device effect last picked.
func TestResumeDevice(t *testing.T) {
	cfg := config.Default()
	cfg.Device.IP = "127.0.0.1"
	cfg.DeviceMode = "scene"
	cfg.Scene = &config.Scene{Name: "Fire", Code: 2440}
	d, _, stop := startIdle(t, cfg)
	defer stop()
	if err := d.ResumeDevice(); err != nil {
		t.Fatalf("ResumeDevice: %v", err)
	}
	waitMode(t, d, "scene")
}

func TestResumeDeviceWithoutPick(t *testing.T) {
	cfg := config.Default()
	cfg.Device.IP = "127.0.0.1"
	d, _, stop := startIdle(t, cfg)
	defer stop()
	if err := d.ResumeDevice(); err == nil {
		t.Error("ResumeDevice with nothing picked succeeded, want an error")
	}
	if m := d.CurrentMode(); m != "off" {
		t.Errorf("mode %q, want it left off", m)
	}
}

// fakeLights records the device commands the daemon sends.
type fakeLights struct{ calls chan string }

func (f fakeLights) SetPower(_ config.Config, on bool) error {
	f.calls <- map[bool]string{true: "power on", false: "power off"}[on]
	return nil
}

func (f fakeLights) SetPieces(_ config.Config, mask byte) error {
	f.calls <- fmt.Sprintf("pieces %02x", mask)
	return nil
}

// runningPipeline counts its starts and how many are running now.
type runningPipeline struct {
	*app.Pipeline
	starts, running *atomic.Int32
}

func (p runningPipeline) Run(ctx context.Context) error {
	p.starts.Add(1)
	p.running.Add(1)
	defer p.running.Add(-1)
	<-ctx.Done()
	return nil
}

// powerRig is a running daemon with fake lights and session events, and a
// window connected to it.
type powerRig struct {
	d               *Daemon
	starts, running *atomic.Int32
	calls           chan string
	session         chan session.Event
	window          *ipc.Client
	stop            func()
}

func newPowerRig(t *testing.T, cfg config.Config) *powerRig {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg.Device.IP = "127.0.0.1"
	cfg.Device.Model = "H6046"
	if err := config.Save(cfg); err != nil {
		t.Fatalf("save: %v", err)
	}
	r := &powerRig{
		starts: new(atomic.Int32), running: new(atomic.Int32),
		calls: make(chan string, 32), session: make(chan session.Event),
	}
	r.d = New()
	r.d.lights = fakeLights{r.calls}
	r.d.sessionEvents = func(context.Context) (<-chan session.Event, error) { return r.session, nil }
	r.d.newPipeline = func(cfg config.Config, hooks app.Hooks) pipeline {
		return runningPipeline{app.New(cfg, hooks), r.starts, r.running}
	}
	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- r.d.Run(ctx) }()
	waitMode(t, r.d, cfg.Mode)
	waitFor(t, "the daemon's socket", func() bool {
		var err error
		r.window, err = ipc.Dial(ipc.Path())
		return err == nil
	})
	r.stop = func() {
		r.window.Close()
		cancel()
		<-runErr
	}
	return r
}

// expect waits for the next device command and checks it.
func (r *powerRig) expect(t *testing.T, want string) {
	t.Helper()
	select {
	case got := <-r.calls:
		if got != want {
			t.Fatalf("device got %q, want %q", got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("device never got %q", want)
	}
}

// quiet checks no device command arrives for a while.
func (r *powerRig) quiet(t *testing.T) {
	t.Helper()
	select {
	case got := <-r.calls:
		t.Fatalf("device got %q, want nothing", got)
	case <-time.After(300 * time.Millisecond):
	}
}

// drain discards the commands sent so far (the start's power-on).
func (r *powerRig) drain() {
	time.Sleep(100 * time.Millisecond)
	for {
		select {
		case <-r.calls:
		default:
			return
		}
	}
}

func (r *powerRig) power(t *testing.T, on bool) {
	t.Helper()
	if err := r.window.Send(ipc.Message{Type: ipc.TypePower, On: on}); err != nil {
		t.Fatal(err)
	}
}

func (r *powerRig) event(kind session.Kind) { r.session <- session.Event{Kind: kind} }

func TestPowerOffParksAndKeepsMode(t *testing.T) {
	cfg := config.Default()
	cfg.Mode = "audio"
	r := newPowerRig(t, cfg)
	defer r.stop()
	waitFor(t, "audio running", func() bool { return r.running.Load() == 1 })
	r.drain()

	r.power(t, false)
	r.expect(t, "power off")
	waitFor(t, "audio parked", func() bool { return r.running.Load() == 0 })
	if m := r.d.CurrentMode(); m != "audio" {
		t.Errorf("mode %q after power off, want audio kept", m)
	}
	waitFor(t, "the window told the lights are off", func() bool {
		select {
		case m := <-r.window.Messages():
			return m.Type == ipc.TypePower && !m.On
		default:
			return false
		}
	})
}

func TestPowerOnResumes(t *testing.T) {
	cfg := config.Default()
	cfg.Mode = "audio"
	r := newPowerRig(t, cfg)
	defer r.stop()
	waitFor(t, "audio running", func() bool { return r.running.Load() == 1 })
	r.drain()
	r.power(t, false)
	r.expect(t, "power off")

	r.power(t, true)
	r.expect(t, "power on")
	r.expect(t, "pieces 11") // a power cycle forgets which bars were off
	waitFor(t, "audio running again", func() bool { return r.running.Load() == 1 && r.starts.Load() == 2 })
}

// Mode off doesn't drive the lights, but the power switch still must.
func TestPowerOnInOffMode(t *testing.T) {
	r := newPowerRig(t, config.Default())
	defer r.stop()
	r.drain()
	r.power(t, false)
	r.expect(t, "power off")
	r.power(t, true)
	r.expect(t, "power on")
}

func TestUnlockWhilePoweredOff(t *testing.T) {
	cfg := config.Default()
	cfg.Mode = "audio"
	r := newPowerRig(t, cfg)
	defer r.stop()
	waitFor(t, "audio running", func() bool { return r.running.Load() == 1 })
	r.drain()
	r.power(t, false)
	r.expect(t, "power off")

	r.event(session.Locked)
	r.event(session.Unlocked)
	r.quiet(t)
	if n := r.starts.Load(); n != 1 {
		t.Errorf("pipeline started %d times, want 1 (unlock mustn't resume a user's off)", n)
	}
}

func TestPickingModeWhilePoweredOff(t *testing.T) {
	cfg := config.Default()
	cfg.Mode = "audio"
	r := newPowerRig(t, cfg)
	defer r.stop()
	waitFor(t, "audio running", func() bool { return r.running.Load() == 1 })
	r.drain()
	r.power(t, false)
	r.expect(t, "power off")

	cfg.Mode = "video"
	cfg.Device.IP, cfg.Device.Model = "127.0.0.1", "H6046"
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	r.expect(t, "power on")
	waitFor(t, "video running", func() bool { return r.running.Load() == 1 })
}

func TestPieceOffIsSent(t *testing.T) {
	cfg := config.Default()
	cfg.Mode = "audio"
	r := newPowerRig(t, cfg)
	defer r.stop()
	waitFor(t, "audio running", func() bool { return r.running.Load() == 1 })
	r.drain()

	cfg.Device.IP, cfg.Device.Model = "127.0.0.1", "H6046"
	cfg.Device.Placement = []config.Placement{{Side: "left", Off: true}, {Side: "right"}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	r.expect(t, "pieces 10")
	if n := r.starts.Load(); n != 1 {
		t.Errorf("pipeline started %d times, want 1 (switching a bar off is no restart)", n)
	}
}

// Editing the music being played picks it, as picking a scene does.
func TestPickedMusicEdit(t *testing.T) {
	prev := config.Default()
	prev.Mode = "music"
	next := prev
	next.Music.Sensitivity = 10
	if !picked(prev, next) {
		t.Error("a music edit didn't count as picking it")
	}
	next = prev
	next.Session.OnLock = config.OnLockIgnore
	if picked(prev, next) {
		t.Error("a session preference counted as picking an effect")
	}
}

// Lights switched off outside groovee (the Govee app, the button) while a mode
// runs: the power switch must still switch them on.
func TestPowerOnWhileRunning(t *testing.T) {
	cfg := config.Default()
	cfg.Mode = "audio"
	r := newPowerRig(t, cfg)
	defer r.stop()
	waitFor(t, "audio running", func() bool { return r.running.Load() == 1 })
	r.drain()

	r.power(t, true)
	r.expect(t, "power on")
}

// Picking the mode already selected, from the tray, switches the lights back
// on after the power switch turned them off.
func TestRepickSameModeWhilePoweredOff(t *testing.T) {
	cfg := config.Default()
	cfg.Mode = "audio"
	r := newPowerRig(t, cfg)
	defer r.stop()
	waitFor(t, "audio running", func() bool { return r.running.Load() == 1 })
	r.drain()
	r.power(t, false)
	r.expect(t, "power off")

	if err := r.d.SetMode("audio"); err != nil {
		t.Fatal(err)
	}
	r.expect(t, "power on")
	waitFor(t, "audio running again", func() bool { return r.running.Load() == 1 })
}

// Picking the running mode with the lights on changes nothing: no power
// command, no restart.
func TestRepickSameModeWhileOn(t *testing.T) {
	cfg := config.Default()
	cfg.Mode = "audio"
	r := newPowerRig(t, cfg)
	defer r.stop()
	waitFor(t, "audio running", func() bool { return r.running.Load() == 1 })
	r.drain()
	if err := r.d.SetMode("audio"); err != nil {
		t.Fatal(err)
	}
	r.quiet(t)
	if n := r.starts.Load(); n != 1 {
		t.Errorf("pipeline started %d times, want 1", n)
	}
}
