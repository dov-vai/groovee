package config

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A save (even an atomic rename) is reported once; other files in the
// directory are ignored.
func TestWatchReportsChangesToTheFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := SaveTo(path, Default()); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changed := make(chan struct{}, 10)
	ready := make(chan error, 1)
	go func() {
		ready <- Watch(ctx, path, func() { changed <- struct{}{} })
	}()
	time.Sleep(100 * time.Millisecond) // let the watch start

	if err := os.WriteFile(filepath.Join(dir, "other.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changed:
		t.Fatal("a change to another file was reported")
	case <-time.After(400 * time.Millisecond):
	}

	cfg := Default()
	cfg.Capture.AudioSource = "some.monitor"
	if err := SaveTo(path, cfg); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changed:
	case <-time.After(2 * time.Second):
		t.Fatal("saving the file wasn't reported")
	}

	cancel()
	select {
	case err := <-ready:
		if err != nil {
			t.Errorf("Watch returned %v after cancel, want nil", err)
		}
	case <-time.After(time.Second):
		t.Error("Watch didn't return after cancel")
	}
}
