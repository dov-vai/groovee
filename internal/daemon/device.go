package daemon

import (
	"context"
	"errors"
	"log"
	"reflect"
	"time"

	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/screen"
)

// device runs one light: its pipeline and the power state groovee keeps for
// it. Every method runs on Run's goroutine, which owns all of it; the tray sees
// a device only through the daemon's status snapshot.
type device struct {
	d   *Daemon             // the shared services: lights, captures, pipelines
	cfg config.DeviceConfig // the config the device runs

	pipeline pipeline           // the running pipeline, nil when none
	cancel   context.CancelFunc // cancels the running pipeline
	done     chan struct{}      // closed when the running pipeline exits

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
	// gaveUp is set while the pipeline has given up by itself (a declined
	// screen share): lock, unlock and session settings leave it down, since
	// starting it again would only put the share dialog up unasked. A change
	// to the device, a cleared monitor (both reach apply) or switching it on
	// clear it.
	gaveUp bool
}

// sessionState is what the session says about running devices: the person's
// preferences and whether the screen is locked or the machine going to sleep.
type sessionState struct {
	prefs            config.Session
	locked, sleeping bool
}

// newDevice returns the runner for cfg, idle until started.
func newDevice(d *Daemon, cfg config.DeviceConfig) *device {
	return &device{d: d, cfg: cfg}
}

// running reports whether the device has a pipeline running.
func (dev *device) running() bool { return dev.cancel != nil }

// wantRun reports whether the device's pipeline belongs running now: the
// session allows it, the person hasn't switched the lights off and it hasn't
// given up.
func (dev *device) wantRun(s sessionState) bool {
	return !dev.userOff && !dev.gaveUp && shouldRun(dev.cfg, s.prefs, s.locked, s.sleeping)
}

// begin starts a device just added to the set, if the session allows it.
func (dev *device) begin(s sessionState) {
	if dev.wantRun(s) {
		dev.start()
	}
}

// apply takes next into the device: into the running pipeline, which takes
// what it can live, or by restarting it when it can't.
func (dev *device) apply(next config.DeviceConfig, s sessionState) {
	dev.gaveUp = false // something changed for it: worth another try
	if !dev.userOff {
		// A piece switched on or off: whatever plays, it's one command.
		oldMask, _ := dev.cfg.PieceMask()
		if mask, ok := next.PieceMask(); ok && mask != oldMask {
			if err := dev.d.lights.SetPieces(next, mask); err != nil {
				log.Printf("%s: switching pieces: %v", next.IP, err)
			}
		}
	}
	if dev.pipeline != nil && dev.pipeline.Apply(next) {
		log.Printf("%s: config changed → applied to the running mode %q", next.IP, next.Mode)
		dev.cfg = next
		dev.syncSession(s) // a new lock preference may park or resume it right now
		return
	}
	log.Printf("%s: config changed → mode %q", next.IP, next.Mode)
	dev.stop()
	if dev.userOff && picked(dev.cfg, next) {
		dev.userOff = false // picking something to play switches the lights on
	}
	dev.cfg = next
	if dev.wantRun(s) {
		dev.start()
	}
}

// picked reports whether next picks something to play over prev: another
// mode (other than off), or a different effect in a device mode.
func picked(prev, next config.DeviceConfig) bool {
	if next.Mode == "off" {
		return false
	}
	if next.Mode != prev.Mode {
		return true
	}
	return config.IsDeviceMode(next.Mode) && !reflect.DeepEqual(prev.DeviceEffect(), next.DeviceEffect())
}

// power applies the power switch. Off parks whatever runs, keeping the mode;
// on resumes it.
func (dev *device) power(on bool, s sessionState) {
	if !on {
		dev.userOff = true
		dev.stopForPowerOff()
		if err := dev.d.setPower(dev.cfg, false); err != nil {
			log.Printf("%s: powering the lights off: %v", dev.cfg.IP, err)
		}
		dev.lightsOn = false
		return
	}
	dev.userOff, dev.gaveUp = false, false
	if !drivesLights(dev.cfg) {
		// Mode off runs nothing that would switch them on, so do it here.
		if err := dev.d.setPower(dev.cfg, true); err != nil {
			log.Printf("%s: powering the lights on: %v", dev.cfg.IP, err)
		}
		dev.lightsOn = true
		if !dev.running() && dev.wantRun(s) {
			dev.start()
		}
		return
	}
	// Restarted with the lights taken as off, so the start switches them on
	// and settles before streaming, whatever they're really doing: they may
	// have been switched off outside groovee (the Govee app, the button).
	dev.stop()
	dev.lightsOn = false
	if dev.wantRun(s) {
		dev.start()
	}
}

// syncSession brings the pipeline in line with the session state, powering the
// lights off when the session takes them away and back on when it returns them.
//
// Powering off is the point: stopping alone leaves the device on its last
// non-streaming setting, which is why the bars used to pop back to a static
// color instead of going dark.
func (dev *device) syncSession(s sessionState) {
	want := dev.wantRun(s)
	if want == dev.running() {
		return
	}
	if !want {
		dev.stopForPowerOff()
		if err := dev.d.setPower(dev.cfg, false); err != nil {
			log.Printf("%s: powering the lights off: %v", dev.cfg.IP, err)
		}
		dev.lightsOn = false
		return
	}
	dev.start() // starting is what switches them back on
}

// shouldRun reports whether dev's pipeline belongs running given the session
// state. Mode "off" always counts as running — it holds an idle runner and there
// is nothing to park.
func shouldRun(dev config.DeviceConfig, prefs config.Session, locked, sleeping bool) bool {
	if dev.Mode == "off" {
		return true
	}
	if sleeping {
		return false
	}
	if !locked {
		return true
	}
	switch prefs.OnLock {
	case config.OnLockIgnore:
		return true
	case config.OnLockKeepAudio:
		// Video can't survive a lock either way: the compositor tears the screen
		// cast down, so there'd be nothing left to mirror. Device effects play
		// on the device itself, so they stay like audio does.
		return dev.Mode == "audio" || config.IsDeviceMode(dev.Mode)
	default: // config.OnLockOff
		return false
	}
}

// shutdown tears the device's pipeline down for good, leaving the lights off
// unless the session preference says otherwise. The daemon does this to every
// device when it exits, and to one device when it leaves the setup.
//
// Stopping alone isn't enough: dropping out of streaming mode hands the device
// back to whatever static scene it held before, so the bars light up in some
// default the moment the daemon exits. That's the whole point of switching them
// off here.
func (dev *device) shutdown(prefs config.Session) {
	if !dev.lightsOn || !powerOffOnExit(prefs, dev.cfg) {
		dev.stop()
		return
	}
	dev.stopForPowerOff()
	if err := dev.d.setPower(dev.cfg, false); err != nil {
		log.Printf("%s: powering the lights off on exit: %v", dev.cfg.IP, err)
	}
	dev.lightsOn = false
}

// powerOffOnExit reports whether dev's lights should be switched off when the
// daemon goes away.
//
// Mode "off" never counts: nothing was taken over, so the lights are however the
// user left them and it isn't ours to change.
func powerOffOnExit(prefs config.Session, dev config.DeviceConfig) bool {
	return drivesLights(dev) && prefs.OnExit != config.OnExitIgnore
}

// drivesLights reports whether dev's pipeline actually drives the device. Mode
// "off" holds an idle runner and touches nothing.
func drivesLights(dev config.DeviceConfig) bool { return dev.Mode != "off" }

// start launches the pipeline under a fresh cancellable context, which also
// switches the lights on — see supervise.
func (dev *device) start() {
	// Only switch the lights on when we think they're off. A config save also
	// comes through here, and there the device is already on and mid-stream: a
	// power command would be pointless, and worse than pointless, since the
	// device ignores the streaming handshake that follows one too closely (see
	// the settle below) and sits on its static scene instead.
	cfg := dev.cfg
	restorePower := drivesLights(cfg) && !dev.lightsOn
	if restorePower {
		dev.lightsOn = true // optimistic; supervise keeps trying until it lands
	}
	log.Printf("%s: starting mode %q (power on: %v)", cfg.IP, cfg.Mode, restorePower)

	ctx, cancel := context.WithCancel(dev.d.baseCtx())
	p := dev.d.newPipeline(cfg, dev.d.hub)
	done := make(chan struct{})
	dev.pipeline, dev.cancel, dev.done = p, cancel, done

	go func() {
		dev.supervise(ctx, p, cfg, restorePower)
		close(done)
		if ctx.Err() == nil {
			// It gave up by itself: tell Run's loop, unless the device is
			// stopped first, in which case there's nothing left to drop.
			select {
			case dev.d.ended <- ending{dev, done}:
			case <-ctx.Done():
			}
		}
	}()
}

// ending says a device's pipeline gave up by itself; done tells which run it
// was, so a report arriving after a restart doesn't drop the new one.
type ending struct {
	dev  *device
	done chan struct{}
}

// ended drops the handles of a pipeline that gave up by itself (it only does
// that when retrying is pointless, e.g. a declined screen share), so the
// device doesn't go on believing something is running and skip restarting it
// later, and marks it as having given up until something changes for it.
func (dev *device) ended(done chan struct{}) {
	if dev.done != done {
		return // already stopped, and maybe started again since
	}
	dev.pipeline, dev.cancel, dev.done = nil, nil, nil
	dev.gaveUp = true
}

// powerSettle is how long the device is given to settle between a power change
// and a streaming change, in either order. After a power-on it lets the device
// finish switching on before the streaming handshake; after the end of a stream
// it lets the device leave streaming before the power-off, which it otherwise
// ignores. Only paid when something actually changed: the lights were off, or a
// stream was running.
const powerSettle = 400 * time.Millisecond

// Restart pacing after the pipeline fails on its own.
const (
	minBackoff = time.Second
	maxBackoff = 30 * time.Second
	// settled is how long a pipeline must have run for its failure to count as
	// fresh trouble rather than a continuing outage, so a device that drops once
	// an hour doesn't inherit the backoff from last time.
	settled = 30 * time.Second
)

// supervise runs the pipeline, restarting it after a failure until ctx is
// cancelled. It runs on its own goroutine, so it touches nothing of the
// device's but what it was handed.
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
func (dev *device) supervise(ctx context.Context, p pipeline, cfg config.DeviceConfig, restorePower bool) {
	backoff := minBackoff
	for {
		// Retried alongside the pipeline, not once up front: after a resume the
		// network is often not back yet, and streaming to a device we failed to
		// switch on would leave the bars dark with everything looking healthy.
		if restorePower {
			if err := dev.d.setPower(cfg, true); err != nil {
				log.Printf("%s: powering the lights on: %v", cfg.IP, err)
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
			log.Printf("%s: mode %q: screen share declined, not retrying", cfg.IP, cfg.Mode)
			return
		}
		if err != nil {
			log.Printf("%s: mode %q failed: %v (retrying in %s)", cfg.IP, cfg.Mode, err, backoff)
		} else {
			log.Printf("%s: mode %q ended unexpectedly (retrying in %s)", cfg.IP, cfg.Mode, backoff)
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

// stopForPowerOff stops the pipeline, then gives the device the settle to leave
// streaming before the power-off that follows, which it ignores if it arrives
// right behind the end of the stream. Nothing waits when nothing was running.
//
// The wait is deliberately not tied to the daemon's context: at exit that is
// already cancelled, and exit is exactly when the power-off must land.
func (dev *device) stopForPowerOff() {
	wasRunning := dev.running()
	dev.stop()
	if wasRunning {
		time.Sleep(dev.d.settle)
	}
}

// stop cancels the running pipeline and waits for its cleanup, reporting
// false when it gave up waiting and left the pipeline unwinding on its own.
func (dev *device) stop() bool {
	if dev.cancel == nil {
		return true
	}
	started := time.Now()
	dev.cancel()

	// Bounded, because this runs on Run's goroutine: a pipeline that refuses to
	// unwind would otherwise take the whole daemon with it — config reloads, the
	// tray (its menu actions wait on this loop), lock and shutdown handling, all
	// of it — with nothing in the log to say why. Abandoning the goroutine risks
	// a stale pipeline briefly talking to the device over its replacement, which
	// is a far better failure than a daemon frozen until it's killed.
	stopped := true
	select {
	case <-dev.done:
		log.Printf("%s: stopped in %s", dev.cfg.IP, time.Since(started).Round(time.Millisecond))
	case <-time.After(stopTimeout):
		log.Printf("%s: still unwinding after %s, carrying on without it", dev.cfg.IP, stopTimeout)
		stopped = false
	}
	dev.pipeline, dev.cancel, dev.done = nil, nil, nil
	return stopped
}

// stopTimeout is how long a cancelled pipeline gets to shut down before the
// daemon stops waiting for it. A healthy one takes about a millisecond.
const stopTimeout = 5 * time.Second
