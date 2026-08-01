// Package session reports when the desktop session goes away and comes back —
// screen lock/unlock and system suspend/resume — so the daemon can park the
// lights instead of leaving them stranded mid-stream.
//
// Both signals come from D-Bus. Locking is the compositor's screensaver
// interface on the session bus (KWin, GNOME's shell and others all own
// org.freedesktop.ScreenSaver); sleep is logind's PrepareForSleep on the system
// bus. Neither is required: a machine with no screensaver interface simply never
// reports Locked, and the daemon behaves as it did before.
//
// Suspend needs more than a notification. logind fires PrepareForSleep and then
// suspends immediately, which is usually faster than a UDP packet can leave the
// box once the network goes down with it. So the watcher holds a "delay"
// inhibitor lock: logind waits (up to InhibitDelayMaxSec, 5s by default) for the
// lock to be released, which the daemon does by calling Done on the event.
//
// Shutdown is the same story and the same lock. The daemon does get a SIGTERM
// when the session is torn down, but that arrives once systemd is already
// stopping units — by then the network may be on its way out, so the packet that
// switches the lights off can lose the race. PrepareForShutdown fires before any
// of that, while everything still works.
package session

import (
	"context"
	"fmt"
	"log"
	"sync"
	"syscall"

	"github.com/godbus/dbus/v5"
)

// Kind is what happened to the session.
type Kind int

const (
	Locked       Kind = iota // screen locked
	Unlocked                 // screen unlocked
	Sleeping                 // about to suspend; the machine waits for Event.Done
	Resumed                  // woke from suspend
	ShuttingDown             // powering off or rebooting; the machine waits for Event.Done
)

func (k Kind) String() string {
	switch k {
	case Locked:
		return "locked"
	case Unlocked:
		return "unlocked"
	case Sleeping:
		return "sleeping"
	case Resumed:
		return "resumed"
	case ShuttingDown:
		return "shutting down"
	}
	return "unknown"
}

// Event is one session transition. Done must be called when the handler has
// finished reacting; for Sleeping that's what lets the machine actually suspend,
// and for everything else it's a no-op. It is safe to call more than once.
type Event struct {
	Kind Kind

	release func()
	done    chan struct{}
}

// Done signals that the handler is finished with this event.
func (e Event) Done() {
	if e.done == nil {
		return
	}
	select {
	case <-e.done:
		return // already released
	default:
	}
	close(e.done)
	if e.release != nil {
		e.release()
	}
}

const (
	// Matched by interface and member only, deliberately not by object path:
	// KWin registers this interface at both /ScreenSaver and
	// /org/freedesktop/ScreenSaver, and other desktops pick their own. Pinning a
	// path would risk filtering out the very signal we're after.
	screenSaverIface = "org.freedesktop.ScreenSaver"

	loginBus     = "org.freedesktop.login1"
	loginPath    = "/org/freedesktop/login1"
	managerIface = "org.freedesktop.login1.Manager"

	sleepSignal    = managerIface + ".PrepareForSleep"
	shutdownSignal = managerIface + ".PrepareForShutdown"
)

// Watcher delivers session transitions on C until its context is cancelled.
type Watcher struct {
	C <-chan Event
}

// Watch subscribes to lock and sleep signals. It returns a Watcher even when
// only one of the two buses is reachable — a headless or non-systemd system
// still gets whatever is available — and an error only if neither is.
func Watch(ctx context.Context) (*Watcher, error) {
	out := make(chan Event)
	var started int

	if conn, err := dbus.ConnectSessionBus(); err != nil {
		log.Printf("session: no lock notifications (session bus: %v)", err)
	} else if err := watchLock(ctx, conn, out); err != nil {
		log.Printf("session: no lock notifications (%v)", err)
		conn.Close()
	} else {
		started++
	}

	if conn, err := dbus.ConnectSystemBus(); err != nil {
		log.Printf("session: no sleep/shutdown notifications (system bus: %v)", err)
	} else if err := watchPower(ctx, conn, out); err != nil {
		log.Printf("session: no sleep/shutdown notifications (%v)", err)
		conn.Close()
	} else {
		started++
	}

	if started == 0 {
		close(out)
		return nil, fmt.Errorf("no session or system bus available")
	}
	return &Watcher{C: out}, nil
}

// watchLock forwards the screensaver's ActiveChanged signal. The interface is
// owned by whatever the desktop runs as its locker, so an unowned name just
// means this desktop has none.
func watchLock(ctx context.Context, conn *dbus.Conn, out chan<- Event) error {
	if err := conn.AddMatchSignal(
		dbus.WithMatchInterface(screenSaverIface),
		dbus.WithMatchMember("ActiveChanged"),
	); err != nil {
		return fmt.Errorf("match ActiveChanged: %w", err)
	}

	sigs := make(chan *dbus.Signal, 8)
	conn.Signal(sigs)

	go func() {
		defer conn.Close()
		for {
			select {
			case <-ctx.Done():
				return
			case sig, ok := <-sigs:
				if !ok {
					return
				}
				if sig.Name != screenSaverIface+".ActiveChanged" || len(sig.Body) != 1 {
					continue
				}
				active, ok := sig.Body[0].(bool)
				if !ok {
					continue
				}
				kind := Unlocked
				if active {
					kind = Locked
				}
				if !send(ctx, out, Event{Kind: kind}) {
					return
				}
			}
		}
	}()
	return nil
}

// watchPower forwards logind's PrepareForSleep and PrepareForShutdown, holding a
// delay inhibitor across each so the daemon has time to power the lights off
// first.
func watchPower(ctx context.Context, conn *dbus.Conn, out chan<- Event) error {
	for _, member := range []string{"PrepareForSleep", "PrepareForShutdown"} {
		if err := conn.AddMatchSignal(
			dbus.WithMatchInterface(managerIface),
			dbus.WithMatchMember(member),
		); err != nil {
			return fmt.Errorf("match %s: %w", member, err)
		}
	}

	sigs := make(chan *dbus.Signal, 8)
	conn.Signal(sigs)

	// The lock is released from whichever goroutine calls Event.Done and re-taken
	// here on resume, so it carries its own mutex.
	lock := &inhibitor{fd: -1}
	if err := lock.take(conn); err != nil {
		// Not fatal: without the lock we still hear about sleep and shutdown, we
		// just may not finish the power-off before the network goes.
		log.Printf("session: sleep inhibitor unavailable, power-off may not reach the device: %v", err)
	}

	go func() {
		defer conn.Close()
		defer lock.release()
		for {
			select {
			case <-ctx.Done():
				return
			case sig, ok := <-sigs:
				if !ok {
					return
				}
				var kind Kind
				switch sig.Name {
				case sleepSignal:
					kind = Sleeping
				case shutdownSignal:
					kind = ShuttingDown
				default:
					continue
				}
				if len(sig.Body) != 1 {
					continue
				}
				before, ok := sig.Body[0].(bool)
				if !ok {
					continue
				}
				if !before {
					// Back from suspend — or a shutdown that got cancelled, which
					// logind reports the same way. Either way we're staying up, so
					// re-arm the inhibitor for the next one.
					if err := lock.take(conn); err != nil {
						log.Printf("session: re-arming the sleep inhibitor: %v", err)
					}
					if !send(ctx, out, Event{Kind: Resumed}) {
						return
					}
					continue
				}
				// Going down. Releasing the inhibitor is what unblocks the
				// suspend or shutdown, so hand it to the consumer via Done.
				ev := Event{
					Kind:    kind,
					done:    make(chan struct{}),
					release: lock.release,
				}
				if !send(ctx, out, ev) {
					return
				}
			}
		}
	}()
	return nil
}

// inhibitor holds logind's delay lock on sleep and shutdown. Closing the fd is
// what releases the lock and lets the machine go down, and that happens on the
// consumer's goroutine while this one may be re-taking it after a resume — hence
// the mutex.
type inhibitor struct {
	mu sync.Mutex
	fd int
}

// take acquires the lock, replacing any it already holds.
func (i *inhibitor) take(conn *dbus.Conn) error {
	var fd dbus.UnixFD
	err := conn.Object(loginBus, loginPath).Call(
		managerIface+".Inhibit", 0,
		"sleep:shutdown", "groovee", "Turning the lights off first", "delay",
	).Store(&fd)
	if err != nil {
		return err
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.fd >= 0 {
		syscall.Close(i.fd)
	}
	i.fd = int(fd)
	return nil
}

// release drops the lock. Safe to call when nothing is held.
func (i *inhibitor) release() {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.fd >= 0 {
		syscall.Close(i.fd)
		i.fd = -1
	}
}

// send delivers an event unless the watcher is shutting down. It reports whether
// the sender should keep going.
func send(ctx context.Context, out chan<- Event, ev Event) bool {
	select {
	case out <- ev:
		return true
	case <-ctx.Done():
		return false
	}
}
