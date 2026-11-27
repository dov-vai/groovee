package main

import (
	"context"
	"time"

	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/ipc"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// The window and the daemon share live events over the daemon's local channel
// (internal/ipc): brightness changes in both directions, and blinking a piece
// inside the running stream. The window works without a daemon, talking to the
// device directly, and connects whenever one is running.

// redial is how long to wait before trying the daemon's socket again.
const redial = 2 * time.Second

// connectDaemon keeps the window connected to the daemon while it runs,
// passing its brightness and power announcements to the frontend.
func (a *App) connectDaemon(ctx context.Context) {
	for {
		if c, err := ipc.Dial(ipc.Path()); err == nil {
			a.mu.Lock()
			a.daemon = c
			a.mu.Unlock()
			for m := range c.Messages() { // until the daemon goes away
				switch m.Type {
				case ipc.TypeBrightness:
					wruntime.EventsEmit(ctx, "brightness-changed", m.Brightness)
				case ipc.TypePower:
					wruntime.EventsEmit(ctx, "power-changed", m.On)
				}
			}
			a.mu.Lock()
			a.daemon = nil
			a.mu.Unlock()
			c.Close()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(redial):
		}
	}
}

// viaDaemon sends m to the daemon when it's connected and drives the device at
// ip, reporting whether it did. A window pointed at another device (picked but
// not saved yet) talks to that device itself.
func (a *App) viaDaemon(ip string, m ipc.Message) bool {
	a.mu.Lock()
	c := a.daemon
	a.mu.Unlock()
	if c == nil {
		return false
	}
	if cfg, err := config.Load(); err != nil || cfg.Device.IP != ip {
		return false
	}
	return c.Send(m) == nil
}
