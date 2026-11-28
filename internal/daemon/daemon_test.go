package daemon

import (
	"context"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/ipc"
	"github.com/dov-vai/groovee/internal/session"
)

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

// TestReactsToConfigFile checks the daemon applies the initial config and swaps
// the running effect when the config file changes on disk. It exercises the
// load → watch → debounce → apply path with the real pipeline: the applied
// mode is recorded synchronously, so effects that can't actually run in a
// headless test still prove the reaction.
func TestReactsToConfigFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	d := New()
	runErr := make(chan error, 1)
	go func() { runErr <- d.Run(ctx) }()

	// No file yet → defaults, which is no devices.
	waitFor(t, "the defaults to be applied", func() bool {
		d.mu.Lock()
		defer d.mu.Unlock()
		return d.hasApplied
	})
	if s := d.Status(); len(s) != 0 {
		t.Fatalf("status with no config = %+v, want no devices", s)
	}

	// Write a config with an audio device; the watcher should react.
	if err := config.Save(setup(lightBar(ipA, "audio"))); err != nil {
		t.Fatalf("save: %v", err)
	}
	waitMode(t, d, ipA, "audio")

	// SetMode (the tray path) should switch back and persist to the file.
	if err := d.SetMode(ipA, "off"); err != nil {
		t.Fatalf("SetMode: %v", err)
	}
	waitMode(t, d, ipA, "off")

	got, err := config.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if dev, _ := got.Device(ipA); dev.Mode != "off" {
		t.Fatalf("config file not updated by SetMode: mode=%q", dev.Mode)
	}

	cancel()
	select {
	case <-runErr:
	case <-time.After(2 * time.Second):
		t.Fatal("daemon did not shut down on cancel")
	}
}

// A tuning change reaches the running pipeline without restarting it — for
// video, a restart is a visible pause while the screen cast reopens — while a
// mode change still starts afresh.
func TestTuningChangeDoesNotRestart(t *testing.T) {
	a := lightBar(ipA, "audio")
	r := newRig(t, setup(a))
	defer r.stop()
	waitFor(t, "the first start", func() bool { return r.of(ipA).starts.Load() == 1 })

	a.Audio.BassBounce.Gain = 2.5
	r.save(t, setup(a))
	waitFor(t, "the gain change to be adopted", func() bool {
		r.d.mu.Lock()
		defer r.d.mu.Unlock()
		dev, _ := r.d.applied.Device(ipA)
		return dev.Audio.BassBounce.Gain == 2.5
	})
	time.Sleep(50 * time.Millisecond) // a restart would have started by now
	if n := r.of(ipA).starts.Load(); n != 1 {
		t.Fatalf("pipeline started %d times after a gain change, want it kept running (1)", n)
	}

	a.Mode = "video"
	r.save(t, setup(a))
	waitFor(t, "a restart for the mode change", func() bool { return r.of(ipA).starts.Load() == 2 })
	waitMode(t, r.d, ipA, "video")
}

// A window asking for a brightness gets it set and announced back, naming the
// device, and a change made from the tray is announced to the window too.
func TestBrightnessOverTheChannel(t *testing.T) {
	r := newRig(t, setup(lightBar(ipA, "off")))
	defer r.stop()

	next := func() ipc.Message {
		for {
			select {
			case m := <-r.window.Messages():
				if m.Type == ipc.TypeBrightness {
					return m
				}
			case <-time.After(2 * time.Second):
				t.Fatal("no brightness announced")
				return ipc.Message{}
			}
		}
	}

	if err := r.window.Send(ipc.Message{Type: ipc.TypeBrightness, IP: ipA, Brightness: 55}); err != nil {
		t.Fatal(err)
	}
	if m := next(); m.IP != ipA || m.Brightness != 55 {
		t.Errorf("after asking for 55%%, announced %+v", m)
	}
	if got := r.d.Status()[0].Brightness; got != 55 {
		t.Errorf("daemon's brightness = %d, want 55", got)
	}

	if err := r.d.SetBrightness(ipA, 30); err != nil { // as the tray does
		t.Fatal(err)
	}
	if m := next(); m.IP != ipA || m.Brightness != 30 {
		t.Errorf("after the tray set 30%%, announced %+v", m)
	}
}

// Brightness is per device, and the tray's scroll moves every device by the
// same step from its own level.
func TestBrightnessIsPerDevice(t *testing.T) {
	r := newRig(t, setup(lightBar(ipA, "off"), lightBar(ipB, "off")))
	defer r.stop()

	if err := r.d.SetBrightness(ipA, 80); err != nil {
		t.Fatal(err)
	}
	if err := r.d.SetBrightness(ipB, 30); err != nil {
		t.Fatal(err)
	}
	r.d.AdjustAllBrightness(5)
	if got := brightnesses(r.d.Status()); !reflect.DeepEqual(got, []int{85, 35}) {
		t.Errorf("after +5, brightness = %v, want [85 35]", got)
	}
	r.d.AdjustAllBrightness(30)
	if got := brightnesses(r.d.Status()); !reflect.DeepEqual(got, []int{100, 65}) {
		t.Errorf("after +30, brightness = %v, want [100 65] (clamped)", got)
	}
	r.d.SetAllBrightness(40)
	if got := brightnesses(r.d.Status()); !reflect.DeepEqual(got, []int{40, 40}) {
		t.Errorf("after setting all to 40, brightness = %v, want [40 40]", got)
	}
	if err := r.d.SetBrightness("10.0.0.9", 50); err == nil {
		t.Error("setting the brightness of a device not in the setup succeeded, want an error")
	}
}

func brightnesses(st []DeviceStatus) []int {
	var out []int
	for _, s := range st {
		out = append(out, s.Brightness)
	}
	return out
}

// A window's blink request reaches the named device's running pipeline, which
// blinks inside its stream rather than being stopped.
func TestBlinkReachesThePipeline(t *testing.T) {
	r := newRig(t, setup(lightBar(ipA, "audio"), lightBar(ipB, "audio")))
	defer r.stop()
	waitFor(t, "the first starts", func() bool {
		return r.of(ipA).starts.Load() == 1 && r.of(ipB).starts.Load() == 1
	})

	if err := r.window.Send(ipc.Message{Type: ipc.TypeBlink, IP: ipB, Segments: []int{10, 11}}); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-r.of(ipB).blinks:
		if !reflect.DeepEqual(got, []int{10, 11}) {
			t.Errorf("pipeline blinked %v, want [10 11]", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the blink never reached the pipeline")
	}
	select {
	case got := <-r.of(ipA).blinks:
		t.Errorf("the other device blinked %v too", got)
	default:
	}
	if n := r.of(ipB).starts.Load(); n != 1 {
		t.Errorf("pipeline started %d times, want 1 (a blink mustn't restart it)", n)
	}
}

// A blink naming no segments flashes the whole device: every segment of its
// layout.
func TestBlinkWithoutSegmentsFlashesTheWholeDevice(t *testing.T) {
	r := newRig(t, setup(lightBar(ipA, "audio")))
	defer r.stop()
	waitFor(t, "the first start", func() bool { return r.of(ipA).starts.Load() == 1 })

	if err := r.window.Send(ipc.Message{Type: ipc.TypeBlink, IP: ipA}); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-r.of(ipA).blinks:
		if len(got) != 20 || got[0] != 0 || got[19] != 19 {
			t.Errorf("pipeline blinked %v, want all 20 segments of the H6046", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the blink never reached the pipeline")
	}
}

// Every applied mode is announced, so the tray can mark it, whoever changed it.
func TestModeChangesAreAnnounced(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := config.Save(setup(lightBar(ipA, "off"))); err != nil {
		t.Fatalf("save: %v", err)
	}

	statuses := make(chan []DeviceStatus, 8)
	d := New()
	d.lights = fakeLights{make(chan string, 32)}
	r := &rig{runs: newRuns()}
	d.newPipeline = r.pipeline
	d.OnStatus(func(s []DeviceStatus) { statuses <- s })
	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- d.Run(ctx) }()
	defer func() {
		cancel()
		<-runErr
	}()

	next := func() []DeviceStatus {
		select {
		case s := <-statuses:
			return s
		case <-time.After(2 * time.Second):
			t.Fatal("no status announced")
		}
		return nil
	}
	if s := next(); len(s) != 0 {
		t.Errorf("registering before Run announced %+v, want no devices", s)
	}
	if s := next(); len(s) != 1 || s[0].Mode != "off" {
		t.Errorf("first announced status %+v, want the device in off", s)
	}
	if err := config.Save(setup(lightBar(ipA, "audio"))); err != nil {
		t.Fatalf("save: %v", err)
	}
	if s := next(); len(s) != 1 || s[0].Mode != "audio" {
		t.Errorf("after switching, announced %+v, want audio", s)
	}
}

// Registering for the status hands over what's already known, so a tray that
// appears after the first brightness read still shows it.
func TestOnStatusReportsTheKnownLevel(t *testing.T) {
	r := newRig(t, setup(lightBar(ipA, "off")))
	defer r.stop()
	if err := r.d.SetBrightness(ipA, 40); err != nil {
		t.Fatal(err)
	}
	var (
		mu  sync.Mutex
		got [][]DeviceStatus
	)
	r.d.OnStatus(func(s []DeviceStatus) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, s)
	})
	mu.Lock()
	defer mu.Unlock()
	if len(got) == 0 || len(got[0]) != 1 || got[0][0].Brightness != 40 {
		t.Errorf("registering got %+v, want the known 40", got)
	}
}

// The tray's Device item plays the device effect last picked.
func TestResumeDevice(t *testing.T) {
	dev := lightBar(ipA, "off")
	dev.DeviceMode = "scene"
	dev.Scene = &config.Scene{Name: "Fire", Code: 2440}
	r := newRig(t, setup(dev))
	defer r.stop()
	if err := r.d.ResumeDevice(ipA); err != nil {
		t.Fatalf("ResumeDevice: %v", err)
	}
	waitMode(t, r.d, ipA, "scene")
}

func TestResumeDeviceWithoutPick(t *testing.T) {
	r := newRig(t, setup(lightBar(ipA, "off")))
	defer r.stop()
	if err := r.d.ResumeDevice(ipA); err == nil {
		t.Error("ResumeDevice with nothing picked succeeded, want an error")
	}
	if m := r.d.Status()[0].Mode; m != "off" {
		t.Errorf("mode %q, want it left off", m)
	}
}

// The tray can only pick a mode for a device in the setup.
func TestSetModeForAnUnknownDevice(t *testing.T) {
	r := newRig(t, setup(lightBar(ipA, "off")))
	defer r.stop()
	if err := r.d.SetMode("10.0.0.9", "audio"); err == nil {
		t.Error("SetMode for a device not in the setup succeeded, want an error")
	}
	if err := r.d.ResumeDevice("10.0.0.9"); err == nil {
		t.Error("ResumeDevice for a device not in the setup succeeded, want an error")
	}
}

func TestPowerOffParksAndKeepsMode(t *testing.T) {
	r := newRig(t, setup(lightBar(ipA, "audio")))
	defer r.stop()
	waitFor(t, "audio running", func() bool { return r.of(ipA).running.Load() == 1 })
	r.drain()

	r.power(t, ipA, false)
	r.expect(t, ipA+" power off")
	waitFor(t, "audio parked", func() bool { return r.of(ipA).running.Load() == 0 })
	waitFor(t, "the status to show audio kept and off", func() bool {
		s := r.d.Status()[0]
		return s.Mode == "audio" && !s.On
	})
	waitFor(t, "the window told the lights are off", func() bool {
		select {
		case m := <-r.window.Messages():
			return m.Type == ipc.TypePower && m.IP == ipA && !m.On
		default:
			return false
		}
	})
}

func TestPowerOnResumes(t *testing.T) {
	r := newRig(t, setup(lightBar(ipA, "audio")))
	defer r.stop()
	waitFor(t, "audio running", func() bool { return r.of(ipA).running.Load() == 1 })
	r.drain()
	r.power(t, ipA, false)
	r.expect(t, ipA+" power off")

	r.power(t, ipA, true)
	r.expect(t, ipA+" power on")
	r.expect(t, ipA+" pieces 11") // a power cycle forgets which bars were off
	waitFor(t, "audio running again", func() bool {
		return r.of(ipA).running.Load() == 1 && r.of(ipA).starts.Load() == 2
	})
}

// Mode off doesn't drive the lights, but the power switch still must.
func TestPowerOnInOffMode(t *testing.T) {
	r := newRig(t, setup(lightBar(ipA, "off")))
	defer r.stop()
	r.drain()
	r.power(t, ipA, false)
	r.expect(t, ipA+" power off")
	r.power(t, ipA, true)
	r.expect(t, ipA+" power on")
}

func TestUnlockWhilePoweredOff(t *testing.T) {
	r := newRig(t, setup(lightBar(ipA, "audio")))
	defer r.stop()
	waitFor(t, "audio running", func() bool { return r.of(ipA).running.Load() == 1 })
	r.drain()
	r.power(t, ipA, false)
	r.expect(t, ipA+" power off")

	r.event(session.Locked)
	r.event(session.Unlocked)
	r.quiet(t)
	if n := r.of(ipA).starts.Load(); n != 1 {
		t.Errorf("pipeline started %d times, want 1 (unlock mustn't resume a user's off)", n)
	}
}

func TestPickingModeWhilePoweredOff(t *testing.T) {
	a := lightBar(ipA, "audio")
	r := newRig(t, setup(a))
	defer r.stop()
	waitFor(t, "audio running", func() bool { return r.of(ipA).running.Load() == 1 })
	r.drain()
	r.power(t, ipA, false)
	r.expect(t, ipA+" power off")

	a.Mode = "video"
	r.save(t, setup(a))
	r.expect(t, ipA+" power on")
	waitFor(t, "video running", func() bool { return r.of(ipA).running.Load() == 1 })
}

func TestPieceOffIsSent(t *testing.T) {
	a := lightBar(ipA, "audio")
	r := newRig(t, setup(a))
	defer r.stop()
	waitFor(t, "audio running", func() bool { return r.of(ipA).running.Load() == 1 })
	r.drain()

	a.Placement = []config.Placement{{Side: "left", Off: true}, {Side: "right"}}
	r.save(t, setup(a))
	r.expect(t, ipA+" pieces 10")
	if n := r.of(ipA).starts.Load(); n != 1 {
		t.Errorf("pipeline started %d times, want 1 (switching a bar off is no restart)", n)
	}
}

// Lights switched off outside groovee (the Govee app, the button) while a mode
// runs: the power switch must still switch them on.
func TestPowerOnWhileRunning(t *testing.T) {
	r := newRig(t, setup(lightBar(ipA, "audio")))
	defer r.stop()
	waitFor(t, "audio running", func() bool { return r.of(ipA).running.Load() == 1 })
	r.drain()

	r.power(t, ipA, true)
	r.expect(t, ipA+" power on")
}

// Picking the mode already selected, from the tray, switches the lights back
// on after the power switch turned them off.
func TestRepickSameModeWhilePoweredOff(t *testing.T) {
	r := newRig(t, setup(lightBar(ipA, "audio")))
	defer r.stop()
	waitFor(t, "audio running", func() bool { return r.of(ipA).running.Load() == 1 })
	r.drain()
	r.power(t, ipA, false)
	r.expect(t, ipA+" power off")

	if err := r.d.SetMode(ipA, "audio"); err != nil {
		t.Fatal(err)
	}
	r.expect(t, ipA+" power on")
	waitFor(t, "audio running again", func() bool { return r.of(ipA).running.Load() == 1 })
}

// Picking the running mode with the lights on changes nothing: no power
// command, no restart.
func TestRepickSameModeWhileOn(t *testing.T) {
	r := newRig(t, setup(lightBar(ipA, "audio")))
	defer r.stop()
	waitFor(t, "audio running", func() bool { return r.of(ipA).running.Load() == 1 })
	r.drain()
	if err := r.d.SetMode(ipA, "audio"); err != nil {
		t.Fatal(err)
	}
	r.quiet(t)
	if n := r.of(ipA).starts.Load(); n != 1 {
		t.Errorf("pipeline started %d times, want 1", n)
	}
}

// Brightness changes land from several goroutines at once. The tray hears
// them one at a time, and the last status it hears is the one that stands.
func TestStatusAnnouncementsArriveInOrder(t *testing.T) {
	d := New()
	d.status = []DeviceStatus{{IP: ipA}}
	var (
		mu               sync.Mutex
		last             []DeviceStatus
		inside, overlaps int
	)
	d.OnStatus(func(s []DeviceStatus) {
		mu.Lock()
		inside++
		if inside > 1 {
			overlaps++
		}
		mu.Unlock()
		time.Sleep(time.Millisecond) // a tray redrawing its menu
		mu.Lock()
		inside--
		last = s
		mu.Unlock()
	})

	var wg sync.WaitGroup
	for pct := 1; pct <= 40; pct++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d.brightnessChanged(ipA, pct)
		}()
	}
	wg.Wait()

	mu.Lock()
	defer mu.Unlock()
	if overlaps != 0 {
		t.Errorf("the tray heard %d announcements while still handling another", overlaps)
	}
	if want := d.Status(); !reflect.DeepEqual(last, want) {
		t.Errorf("the tray last heard %+v, but the status is %+v", last, want)
	}
}
