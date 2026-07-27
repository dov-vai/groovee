// Package daemon runs the sync pipeline and reacts to config-file changes. It's
// the long-lived half of the app; the GUI is spawned on demand and the config
// file is the only contract between them.
package daemon

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"time"

	"github.com/dov-vai/govee-sync/internal/app"
	"github.com/dov-vai/govee-sync/internal/config"
	"github.com/fsnotify/fsnotify"
)

// debounce coalesces bursts of filesystem events (an atomic save can emit
// several) into a single reload.
const debounce = 200 * time.Millisecond

// Daemon owns the running effect and swaps it when the config changes.
type Daemon struct {
	ctx context.Context // base context, cancelled on shutdown

	mu         sync.Mutex
	applied    config.Config      // config currently running
	hasApplied bool               // whether applied has been set yet
	cancel     context.CancelFunc // cancels the current runner
	done       chan struct{}      // closed when the current runner exits
}

// New creates an idle daemon. Call Run to start it.
func New() *Daemon { return &Daemon{} }

// Run applies the current config, watches for changes, and reacts until ctx is
// cancelled. It blocks until then, tearing the running effect down on return.
func (d *Daemon) Run(ctx context.Context) error {
	d.ctx = ctx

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
	d.apply(cfg)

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

	var timer *time.Timer
	timerC := make(<-chan time.Time) // nil until a timer is armed
	for {
		select {
		case <-ctx.Done():
			d.stop()
			return nil

		case event, ok := <-watcher.Events:
			if !ok {
				d.stop()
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
				d.stop()
				return nil
			}
			log.Printf("watch error: %v", err)

		case <-timerC:
			timerC = nil
			d.Reload()
		}
	}
}

// Reload re-reads the config file and swaps the running effect if it changed. A
// parse error keeps the last-good config running (logged, never fatal). Safe to
// call directly (e.g. from the tray) for an instant reaction without waiting for
// the debounced watcher.
func (d *Daemon) Reload() {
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
	log.Printf("config changed → mode %q", cfg.Mode)
	d.apply(cfg)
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
	return nil
}

// CurrentMode reports the sync mode currently applied.
func (d *Daemon) CurrentMode() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.applied.Mode
}

// apply stops the running effect and starts the one described by cfg.
func (d *Daemon) apply(cfg config.Config) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.stopLocked()

	rctx, cancel := context.WithCancel(d.ctx)
	d.cancel = cancel
	d.done = make(chan struct{})
	d.applied = cfg
	d.hasApplied = true

	done := d.done
	hooks := app.Hooks{OnRestoreToken: d.saveRestoreToken}
	go func() {
		defer close(done)
		if err := app.Run(rctx, cfg, hooks); err != nil {
			log.Printf("mode %q stopped: %v", cfg.Mode, err)
		}
	}()
}

// saveRestoreToken persists the portal's screen-share token so the next video
// start skips the picker.
//
// It updates the applied config in step with the file: without that, writing the
// token would look like an external edit to the watcher and restart the very
// pipeline that just produced it — a fresh token every round, so it would never
// settle.
func (d *Daemon) saveRestoreToken(token string) {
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

// stop cancels the running effect and waits for its cleanup.
func (d *Daemon) stop() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.stopLocked()
}

func (d *Daemon) stopLocked() {
	if d.cancel == nil {
		return
	}
	d.cancel()
	<-d.done
	d.cancel = nil
	d.done = nil
}
