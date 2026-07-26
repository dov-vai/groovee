package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/dov-vai/govee-sync/internal/config"
)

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
