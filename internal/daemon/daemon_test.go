package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/dov-vai/groovee/internal/config"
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
