package daemon

import (
	"context"
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dov-vai/groovee/internal/app"
	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/ipc"
	"github.com/dov-vai/groovee/internal/screen"
	"github.com/dov-vai/groovee/internal/session"
)

// The devices in these tests. Commands to them go nowhere.
const (
	ipA = "127.0.0.1"
	ipB = "127.0.0.2"
)

// lightBar returns a light bar at ip in mode.
func lightBar(ip, mode string) config.DeviceConfig {
	d := config.DefaultDevice(ip, "H6046")
	d.Mode = mode
	return d
}

// setup returns the default config holding devs.
func setup(devs ...config.DeviceConfig) config.Config {
	cfg := config.Default()
	cfg.Devices = devs
	return cfg
}

// TestPowerOffOnExit covers when leaving takes a device's lights with it.
// Exiting is the one transition with no counterpart to restore the lights, so
// the cases it must leave alone matter as much as the ones it acts on.
func TestPowerOffOnExit(t *testing.T) {
	tests := []struct {
		name   string
		mode   string
		onExit string
		want   bool
	}{
		{"syncing, default preference", "video", config.OnExitOff, true},
		{"syncing, told to leave them", "video", config.OnExitIgnore, false},
		{"audio counts too", "audio", config.OnExitOff, true},
		{"not syncing, so not ours to touch", "off", config.OnExitOff, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := config.Default().Session
			s.OnExit = tt.onExit
			if got := powerOffOnExit(s, lightBar(ipA, tt.mode)); got != tt.want {
				t.Fatalf("powerOffOnExit(%q, %q) = %v, want %v", tt.mode, tt.onExit, got, tt.want)
			}
		})
	}
}

// A scene runs on the device itself, so "keep audio" on lock keeps it too.
func TestShouldRunSceneOnLock(t *testing.T) {
	dev := lightBar(ipA, "scene")
	s := config.Session{OnLock: config.OnLockKeepAudio}
	if !shouldRun(dev, s, true, false) {
		t.Error("scene with keepAudio stopped on lock, want it kept")
	}
	s.OnLock = config.OnLockOff
	if shouldRun(dev, s, true, false) {
		t.Error("scene with onLock off kept running on lock, want it stopped")
	}
}

// Every device effect plays on the device itself, so keepAudio keeps it like
// a scene.
func TestShouldRunDeviceEffectsOnLock(t *testing.T) {
	s := config.Session{OnLock: config.OnLockKeepAudio}
	for _, mode := range []string{"music", "color", "diy"} {
		if !shouldRun(lightBar(ipA, mode), s, true, false) {
			t.Errorf("%s with keepAudio stopped on lock, want it kept", mode)
		}
	}
}

// Editing the music being played picks it, as picking a scene does.
func TestPickedMusicEdit(t *testing.T) {
	prev := lightBar(ipA, "music")
	next := prev
	next.Music.Sensitivity = 10
	if !picked(prev, next) {
		t.Error("a music edit didn't count as picking it")
	}
	next = prev
	next.Video.Smoothing = 300
	if picked(prev, next) {
		t.Error("another mode's tuning counted as picking an effect")
	}
}

// TestStatusListsDevicesInConfigOrder: the tray lists devices as the setup
// does, not in whatever order the daemon happens to hold them.
func TestStatusListsDevicesInConfigOrder(t *testing.T) {
	lamp := lightBar(ipB, "video")
	lamp.Model, lamp.Name = "H6022", "Lamp"
	r := newRig(t, setup(lamp, lightBar(ipA, "audio")))
	defer r.stop()

	want := []DeviceStatus{
		{IP: ipB, Name: "Lamp", Model: "H6022", Mode: "video", On: true},
		{IP: ipA, Model: "H6046", Mode: "audio", On: true},
	}
	if got := r.d.Status(); !reflect.DeepEqual(got, want) {
		t.Errorf("Status() = %+v, want %+v", got, want)
	}
}

// TestReloadLeavesOtherDevicesAlone: editing one device's tuning reaches only
// that device's pipeline.
func TestReloadLeavesOtherDevicesAlone(t *testing.T) {
	a, b := lightBar(ipA, "video"), lightBar(ipB, "video")
	r := newRig(t, setup(a, b))
	defer r.stop()
	waitFor(t, "both running", func() bool {
		return r.of(ipA).running.Load() == 1 && r.of(ipB).running.Load() == 1
	})

	a.Video.Smoothing = 300
	r.save(t, setup(a, b))
	waitFor(t, "device A to take the change", func() bool { return r.of(ipA).applies.Load() == 1 })
	time.Sleep(50 * time.Millisecond) // a restart or a stray Apply would have happened by now

	if n := r.of(ipA).starts.Load(); n != 1 {
		t.Errorf("device A started %d times, want 1 (smoothing is live)", n)
	}
	if n := r.of(ipB).starts.Load(); n != 1 {
		t.Errorf("device B started %d times, want 1 (it didn't change)", n)
	}
	if n := r.of(ipB).applies.Load(); n != 0 {
		t.Errorf("device B was handed %d configs, want none (it didn't change)", n)
	}
}

// TestRemovingADeviceStopsItAndFollowsOnExit: removing a device is quitting
// for that device alone.
func TestRemovingADeviceStopsItAndFollowsOnExit(t *testing.T) {
	for _, tt := range []struct {
		onExit  string
		powered bool
	}{
		{config.OnExitOff, true},
		{config.OnExitIgnore, false},
	} {
		t.Run(tt.onExit, func(t *testing.T) {
			cfg := setup(lightBar(ipA, "audio"), lightBar(ipB, "audio"))
			cfg.Session.OnExit = tt.onExit
			r := newRig(t, cfg)
			defer r.stop()
			waitFor(t, "both running", func() bool {
				return r.of(ipA).running.Load() == 1 && r.of(ipB).running.Load() == 1
			})
			r.drain()

			cfg.Devices = cfg.Devices[:1]
			r.save(t, cfg)
			if tt.powered {
				r.expect(t, ipB+" power off")
			} else {
				r.quiet(t)
			}
			waitFor(t, "device B stopped", func() bool { return r.of(ipB).running.Load() == 0 })
			if r.of(ipA).running.Load() != 1 || r.of(ipA).starts.Load() != 1 {
				t.Error("device A didn't keep running untouched")
			}
			waitFor(t, "the status to list only device A", func() bool {
				st := r.d.Status()
				return len(st) == 1 && st[0].IP == ipA
			})
		})
	}
}

// TestPowerIsPerDevice: one device's power switch parks only that device, and
// All off / All on act on every one, keeping their modes.
func TestPowerIsPerDevice(t *testing.T) {
	r := newRig(t, setup(lightBar(ipA, "audio"), lightBar(ipB, "audio")))
	defer r.stop()
	waitFor(t, "both running", func() bool {
		return r.of(ipA).running.Load() == 1 && r.of(ipB).running.Load() == 1
	})
	r.drain()

	r.d.SetPower(ipB, false)
	r.expect(t, ipB+" power off")
	waitFor(t, "device B parked", func() bool { return r.of(ipB).running.Load() == 0 })
	if r.of(ipA).running.Load() != 1 {
		t.Error("device A stopped when device B was switched off")
	}

	r.d.SetAllPower(false)
	r.expectAll(t, ipA+" power off", ipB+" power off")
	waitFor(t, "both parked", func() bool {
		return r.of(ipA).running.Load() == 0 && r.of(ipB).running.Load() == 0
	})
	waitFor(t, "the status to show both in audio and off", func() bool {
		for _, s := range r.d.Status() {
			if s.Mode != "audio" || s.On {
				return false
			}
		}
		return true
	})

	r.d.SetAllPower(true)
	waitFor(t, "both running again", func() bool {
		return r.of(ipA).running.Load() == 1 && r.of(ipB).running.Load() == 1
	})
	waitFor(t, "both shown on", func() bool {
		st := r.d.Status()
		return st[0].On && st[1].On
	})
}

// A lamp ignores a power-off that arrives right after streaming ends, so the
// device waits the settle between stopping a running stream and switching off.
// A device with nothing running has nothing to leave and isn't made to wait.
func TestPowerOffWaitsForStreamToSettle(t *testing.T) {
	const settle = 200 * time.Millisecond
	r := newRig(t, setup(lightBar(ipA, "audio")), func(r *rig) { r.d.settle = settle })
	defer r.stop()
	waitFor(t, "running", func() bool { return r.of(ipA).running.Load() == 1 })
	r.drain()

	// timeOff sends the power-off and reports how long the lamp took to hear it.
	timeOff := func() time.Duration {
		start := time.Now()
		r.d.SetPower(ipA, false)
		r.expect(t, ipA+" power off")
		return time.Since(start)
	}

	if got := timeOff(); got < settle {
		t.Errorf("a streaming device was switched off after %s, want at least %s after the stop", got, settle)
	}
	if r.of(ipA).running.Load() != 0 {
		t.Error("the pipeline still runs after power off")
	}
	if got := timeOff(); got >= settle/2 {
		t.Errorf("an idle device was switched off after %s, want no wait", got)
	}
}

// All on switches on the devices that are off and leaves the rest alone: a
// device already streaming isn't restarted, nor sent a power command.
func TestAllOnLeavesRunningDevicesAlone(t *testing.T) {
	r := newRig(t, setup(lightBar(ipA, "video"), lightBar(ipB, "audio")))
	defer r.stop()
	waitFor(t, "both running", func() bool {
		return r.of(ipA).running.Load() == 1 && r.of(ipB).running.Load() == 1
	})
	r.d.SetPower(ipB, false)
	waitFor(t, "device B parked", func() bool { return r.of(ipB).running.Load() == 0 })
	r.drain()

	r.d.SetAllPower(true)
	r.expect(t, ipB+" power on")
	r.expect(t, ipB+" pieces 11") // a light bar's pieces follow its power-on
	waitFor(t, "device B running again", func() bool { return r.of(ipB).running.Load() == 1 })
	r.quiet(t)
	if n := r.of(ipA).starts.Load(); n != 1 {
		t.Errorf("device A, already on, started %d times, want 1", n)
	}
}

// TestClearedTokenRestartsVideoDevicesOnly: picking a different monitor is a
// fresh screen cast for every device that mirrors it, and nothing for the rest.
func TestClearedTokenRestartsVideoDevicesOnly(t *testing.T) {
	cfg := setup(lightBar(ipA, "video"), lightBar(ipB, "audio"))
	cfg.Capture.RestoreToken = "monitor-1"
	r := newRig(t, cfg)
	defer r.stop()
	waitFor(t, "both running", func() bool {
		return r.of(ipA).running.Load() == 1 && r.of(ipB).running.Load() == 1
	})

	cfg.Capture.RestoreToken = ""
	r.save(t, cfg)
	waitFor(t, "device A restarted", func() bool { return r.of(ipA).starts.Load() == 2 })
	time.Sleep(50 * time.Millisecond)
	if n := r.of(ipB).starts.Load(); n != 1 {
		t.Errorf("the audio device started %d times, want 1", n)
	}
}

// A new audio source is a fresh recording for every device that listens, and
// nothing for the rest.
func TestChangedAudioSourceRestartsAudioDevicesOnly(t *testing.T) {
	cfg := setup(lightBar(ipA, "video"), lightBar(ipB, "audio"))
	r := newRig(t, cfg)
	defer r.stop()
	waitFor(t, "both running", func() bool {
		return r.of(ipA).running.Load() == 1 && r.of(ipB).running.Load() == 1
	})

	cfg.Capture.AudioSource = "speakers.monitor"
	r.save(t, cfg)
	waitFor(t, "device B restarted", func() bool { return r.of(ipB).starts.Load() == 2 })
	time.Sleep(50 * time.Millisecond)
	if n := r.of(ipA).starts.Load(); n != 1 {
		t.Errorf("the video device started %d times, want 1", n)
	}
}

// A device whose pipeline gave up by itself (a declined share) stays down
// through session changes, which would only put the share dialog up again
// unasked; a change to the device or a cleared monitor starts it again. The
// other device carries on throughout.
func TestDeclinedDeviceWaitsForAChange(t *testing.T) {
	a, b := lightBar(ipA, "audio"), lightBar(ipB, "video")
	cfg := setup(a, b)
	cfg.Capture.RestoreToken = "monitor-1"
	r := newRig(t, cfg, func(r *rig) { r.of(ipB).declines = 2 })
	defer r.stop()
	waitFor(t, "device B declined", func() bool { return r.of(ipB).starts.Load() == 1 })
	time.Sleep(100 * time.Millisecond) // for the daemon to hear it ended

	// A session settings change re-syncs every device, and so does an unlock.
	cfg.Session.OnLock = config.OnLockIgnore
	cfg.Session.OnExit = config.OnExitIgnore
	r.save(t, cfg)
	r.d.Reload()
	r.event(session.Locked)
	r.event(session.Unlocked)
	r.d.Reload() // after the events, so they have been handled
	time.Sleep(100 * time.Millisecond)
	if n := r.of(ipB).starts.Load(); n != 1 {
		t.Fatalf("declined device B started %d times across session changes, want 1", n)
	}

	b.Video.Smoothing = 300
	cfg.Devices = []config.DeviceConfig{a, b}
	r.save(t, cfg)
	waitFor(t, "device B retried after its config changed", func() bool { return r.of(ipB).starts.Load() == 2 })
	time.Sleep(100 * time.Millisecond) // declined again; for the daemon to hear it

	cfg.Capture.RestoreToken = ""
	r.save(t, cfg)
	waitFor(t, "device B running after the monitor was cleared", func() bool { return r.of(ipB).running.Load() == 1 })
	if n := r.of(ipA).starts.Load(); n != 1 {
		t.Errorf("device A started %d times, want it left running", n)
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

// waitMode polls the daemon until the device at ip runs mode want.
func waitMode(t *testing.T, d *Daemon, ip, want string) {
	t.Helper()
	mode := func() string {
		for _, s := range d.Status() {
			if s.IP == ip {
				return s.Mode
			}
		}
		return ""
	}
	waitFor(t, fmt.Sprintf("%s to run %q (still %q)", ip, want, mode()), func() bool { return mode() == want })
}

// fakeLights records the device commands the daemon sends, naming the device.
type fakeLights struct{ calls chan string }

func (f fakeLights) SetPower(dev config.DeviceConfig, on bool) error {
	f.calls <- dev.IP + map[bool]string{true: " power on", false: " power off"}[on]
	return nil
}

func (f fakeLights) SetPieces(dev config.DeviceConfig, mask byte) error {
	f.calls <- fmt.Sprintf("%s pieces %02x", dev.IP, mask)
	return nil
}

// tally is what one device's fake pipelines did.
type tally struct {
	starts, running, applies atomic.Int32
	blinks                   chan []int
	declines                 int32 // the first this many starts fail as a declined share
}

// runs holds a tally per device.
type runs struct {
	mu sync.Mutex
	m  map[string]*tally
}

func newRuns() *runs { return &runs{m: map[string]*tally{}} }

func (r *runs) of(ip string) *tally {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.m[ip]
	if !ok {
		t = &tally{blinks: make(chan []int, 4)}
		r.m[ip] = t
	}
	return t
}

// fakePipeline classifies changes like the real pipeline but streams nothing,
// recording what it was asked to do, and takes blinks as a stream would.
type fakePipeline struct {
	*app.Pipeline
	t *tally
}

func (p fakePipeline) Run(ctx context.Context) error {
	if n := p.t.starts.Add(1); n <= p.t.declines {
		return screen.ErrDeclined
	}
	p.t.running.Add(1)
	defer p.t.running.Add(-1)
	<-ctx.Done()
	return nil
}

func (p fakePipeline) Apply(next config.DeviceConfig) bool {
	p.t.applies.Add(1)
	return p.Pipeline.Apply(next)
}

func (p fakePipeline) Blink(segments []int) bool {
	p.t.blinks <- segments
	return true
}

// rig is a running daemon with fake pipelines, lights and session events, and
// a window connected to it.
type rig struct {
	*runs
	d       *Daemon
	calls   chan string
	session chan session.Event
	window  *ipc.Client
	stop    func()
}

func (r *rig) pipeline(dev config.DeviceConfig, caps app.Captures) pipeline {
	return fakePipeline{app.New(dev, caps), r.of(dev.IP)}
}

// newRig starts a daemon on cfg; prepare, if given, sets the fakes up before it
// runs.
func newRig(t *testing.T, cfg config.Config, prepare ...func(*rig)) *rig {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := config.Save(cfg); err != nil {
		t.Fatalf("save: %v", err)
	}
	r := &rig{runs: newRuns(), calls: make(chan string, 32), session: make(chan session.Event)}
	r.d = New()
	r.d.lights = fakeLights{r.calls}
	r.d.settle = 0 // the lamp isn't real; tests that care set it
	r.d.sessionEvents = func(context.Context) (<-chan session.Event, error) { return r.session, nil }
	r.d.newPipeline = r.pipeline
	for _, f := range prepare {
		f(r)
	}
	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- r.d.Run(ctx) }()
	for _, dev := range cfg.Devices {
		waitMode(t, r.d, dev.IP, dev.Mode)
	}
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

func (r *rig) save(t *testing.T, cfg config.Config) {
	t.Helper()
	if err := config.Save(cfg); err != nil {
		t.Fatalf("save: %v", err)
	}
}

// expect waits for the next device command and checks it.
func (r *rig) expect(t *testing.T, want string) {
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

// expectAll waits for each of the wanted commands, in any order.
func (r *rig) expectAll(t *testing.T, want ...string) {
	t.Helper()
	left := map[string]int{}
	for _, w := range want {
		left[w]++
	}
	for range want {
		select {
		case got := <-r.calls:
			if left[got] == 0 {
				t.Fatalf("device got %q, want one of %v", got, left)
			}
			left[got]--
		case <-time.After(2 * time.Second):
			t.Fatalf("devices never got all of %v", left)
		}
	}
}

// quiet checks no device command arrives for a while.
func (r *rig) quiet(t *testing.T) {
	t.Helper()
	select {
	case got := <-r.calls:
		t.Fatalf("device got %q, want nothing", got)
	case <-time.After(300 * time.Millisecond):
	}
}

// drain discards the commands sent so far (the starts' power-ons).
func (r *rig) drain() {
	time.Sleep(100 * time.Millisecond)
	for {
		select {
		case <-r.calls:
		default:
			return
		}
	}
}

// power sends a window's power switch for the device at ip.
func (r *rig) power(t *testing.T, ip string, on bool) {
	t.Helper()
	if err := r.window.Send(ipc.Message{Type: ipc.TypePower, IP: ip, On: on}); err != nil {
		t.Fatal(err)
	}
}

func (r *rig) event(kind session.Kind) { r.session <- session.Event{Kind: kind} }
