package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/dov-vai/groovee/internal/audio"
	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/govee"
	"github.com/dov-vai/groovee/internal/ipc"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// App is bound to the frontend: its exported methods are callable from JS as
// window.go.main.App.<Method>(...). It reads and writes the config file (the
// daemon reacts to changes) and runs LAN discovery so the UI never needs a
// hand-typed IP or model.
type App struct {
	ctx context.Context

	mu sync.Mutex
	// known is the config file's content as this window last knew it: its own
	// latest save, or the latest outside change it passed on. The watcher only
	// reports content that differs, so the window's own saves (and repeated
	// events for one change) aren't echoed back, while a change elsewhere is
	// always reported, even one that puts back content this window once wrote
	// (the tray switching a mode there and back).
	known []byte
	// closing is set once the window has asked the frontend to save and quit.
	closing bool
	// daemon is the connection to a running daemon, nil without one.
	daemon *ipc.Client
}

func NewApp() *App { return &App{} }

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	if path, err := config.Path(); err == nil {
		go config.Watch(ctx, path, a.configFileChanged)
	}
	go a.connectDaemon(ctx)
}

// configFileChanged tells the frontend about a config change made outside this
// window, so its next auto-save doesn't put the old values back.
func (a *App) configFileChanged() {
	path, err := config.Path()
	if err != nil {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	cfg, err := config.Load()
	if err != nil {
		return // half-written or invalid: the next change will say more
	}
	a.mu.Lock()
	seen := bytes.Equal(data, a.known)
	a.known = data
	a.mu.Unlock()
	if !seen {
		wruntime.EventsEmit(a.ctx, "config-changed", cfg)
	}
}

// closeTimeout bounds how long closing waits for the frontend to save.
const closeTimeout = 2 * time.Second

// beforeClose holds the window open until the frontend has saved an edit it
// hasn't written yet (auto-save waits for edits to settle). The frontend saves
// on "closing" and then calls Quit; if it never does, the window closes anyway
// after closeTimeout.
func (a *App) beforeClose(ctx context.Context) (prevent bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closing {
		return false
	}
	a.closing = true
	wruntime.EventsEmit(ctx, "closing")
	time.AfterFunc(closeTimeout, func() { wruntime.Quit(ctx) })
	return true
}

// GetConfig returns the current config, or defaults if none is saved yet.
func (a *App) GetConfig() config.Config {
	cfg, err := config.Load()
	if err != nil {
		return config.Default()
	}
	return cfg
}

// SaveConfig writes the config atomically; the daemon applies it.
//
// capture.restoreToken is daemon-owned and refreshed on every screen-cast
// start, so the value this form loaded may already be stale. Carry the on-disk
// one through instead of writing ours back — deliberately forgetting the
// monitor goes through ClearRestoreToken.
func (a *App) SaveConfig(cfg config.Config) error {
	cur, curErr := config.Load()
	if curErr == nil {
		cfg.Capture.RestoreToken = cur.Capture.RestoreToken
	}
	if err := config.Save(cfg); err != nil {
		return err
	}
	// A piece switched on or off. The daemon sends that when it runs; without
	// one, this window is the only thing that will. One device failing must
	// not keep the others from being switched.
	a.mu.Lock()
	daemon := a.daemon
	a.mu.Unlock()
	var errs []error
	if daemon == nil {
		for _, dev := range cfg.Devices {
			mask, ok := dev.PieceMask()
			if !ok || dev.IP == "" {
				continue
			}
			// A device new to the setup, or an unreadable saved file, has
			// nothing to compare against.
			if curErr == nil {
				if old, ok := cur.Device(dev.IP); ok {
					if oldMask, _ := old.PieceMask(); oldMask == mask {
						continue
					}
				}
			}
			if err := setPieces(dev, mask); err != nil {
				errs = append(errs, fmt.Errorf("switching pieces on %s: %w", dev.IP, err))
			}
		}
	}
	// Remember exactly what landed, for configFileChanged.
	if path, err := config.Path(); err == nil {
		if data, err := os.ReadFile(path); err == nil {
			a.mu.Lock()
			a.known = data
			a.mu.Unlock()
		}
	}
	return errors.Join(errs...)
}

// ClearRestoreToken forgets the remembered monitor. The daemon sees the empty
// token on its next reload and reopens the portal, which shows the picker again
// — immediately if video sync is currently running, otherwise when it next starts.
func (a *App) ClearRestoreToken() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.Capture.RestoreToken == "" {
		return nil
	}
	cfg.Capture.RestoreToken = ""
	return config.Save(cfg)
}

// Defaults returns the recommended default config, so the UI can reset tuning to
// known-good values from the same source of truth the daemon uses.
func (a *App) Defaults() config.Config {
	return config.Default()
}

// DefaultDevice returns the recommended setup for a device just added, so the
// UI starts it from the same values the daemon would.
func (a *App) DefaultDevice(ip, model string) config.DeviceConfig {
	return config.DefaultDevice(ip, model)
}

// Discover scans the LAN and returns the devices found. Each carries both IP
// and Model, so the UI can populate the device from a pick rather than typed
// input.
func (a *App) Discover() ([]govee.Device, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 3*time.Second)
	defer cancel()
	return govee.Discover(ctx)
}

// Identify asks the device at a typed-in address for its model and MAC, so the
// address form doesn't have to ask. It fails when nothing answers there.
func (a *App) Identify(ip string) (govee.Device, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 2*time.Second)
	defer cancel()
	return govee.Identify(ctx, ip)
}

// AudioSources lists selectable audio capture sources for the source dropdown.
func (a *App) AudioSources() []audio.Source {
	return audio.Sources()
}

// SetBrightness sends a one-off brightness change (0-100) to the device. It's
// not part of the synced config — the device persists its own brightness — so it
// binds an ephemeral port and won't contend for :4002 with a running daemon.
func (a *App) SetBrightness(ip string, percent int) error {
	if ip == "" {
		return nil // no device selected yet
	}
	// Through the daemon when it drives this device: it sets the level and
	// tells the tray (and any other window).
	if a.viaDaemon(ip, ipc.Message{Type: ipc.TypeBrightness, Brightness: percent}) {
		return nil
	}
	c, err := govee.NewLANController(govee.Device{IP: ip}, govee.WithListenPort(0))
	if err != nil {
		return err
	}
	defer c.Close()
	return c.SetBrightness(percent)
}

// DeviceBrightness reads the device's current brightness (1-100), or 0 when it
// can't be read.
//
// Unlike SetBrightness this has to bind :4002, since that's where the device
// sends replies — so it fails while discovery is holding that port. That's an
// expected, uninteresting outcome rather than something the UI should report, so
// it comes back as 0 and the caller keeps whatever it had.
func (a *App) DeviceBrightness(ip string) int {
	if ip == "" {
		return 0
	}
	c, err := govee.NewLANController(govee.Device{IP: ip})
	if err != nil {
		return 0
	}
	defer c.Close()
	st, err := c.Status()
	if err != nil {
		return 0
	}
	return st.Brightness
}

// SetPower switches the device at ip on or off. Through the daemon when it
// drives this device, so it parks or resumes what it plays and keeps the lights
// off across a lock; directly otherwise.
func (a *App) SetPower(ip string, on bool) error {
	if ip == "" {
		return nil
	}
	if a.viaDaemon(ip, ipc.Message{Type: ipc.TypePower, On: on}) {
		return nil
	}
	c, err := govee.NewLANController(govee.Device{IP: ip}, govee.WithListenPort(0))
	if err != nil {
		return err
	}
	defer c.Close()
	if err := c.SetPower(on); err != nil {
		return err
	}
	// A power cycle switches every piece back on; put back the ones that
	// were switched off.
	if cfg, err := config.Load(); err == nil && on {
		if dev, ok := cfg.Device(ip); ok {
			if mask, ok := dev.PieceMask(); ok {
				return c.SetPieces(mask)
			}
		}
	}
	return nil
}

// DeviceOn reads whether the device at ip is switched on.
func (a *App) DeviceOn(ip string) (bool, error) {
	if ip == "" {
		return false, fmt.Errorf("no device selected")
	}
	c, err := govee.NewLANController(govee.Device{IP: ip})
	if err != nil {
		return false, err
	}
	defer c.Close()
	st, err := c.Status()
	if err != nil {
		return false, err
	}
	return st.PowerOn, nil
}

// setPieces sends dev's per-piece power mask to it.
func setPieces(dev config.DeviceConfig, mask byte) error {
	c, err := govee.NewLANController(govee.Device{IP: dev.IP, Model: dev.Model},
		govee.WithListenPort(0))
	if err != nil {
		return err
	}
	defer c.Close()
	return c.SetPieces(mask)
}

// Quit closes the window (the GUI is on-demand; the daemon keeps running).
func (a *App) Quit() {
	wruntime.Quit(a.ctx)
}
