package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/dov-vai/groovee/internal/config"
)

// configAt points the config path at a fresh directory and returns where the
// file goes, so the test never sees the real one.
func configAt(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := filepath.Join(dir, "groovee", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// No file yet is a fresh install: the defaults, not an error.
func TestGetConfigWithoutAFile(t *testing.T) {
	configAt(t)
	cfg, err := NewApp().GetConfig()
	if err != nil {
		t.Fatalf("GetConfig = %v, want the defaults without an error", err)
	}
	if !reflect.DeepEqual(cfg, config.Default()) {
		t.Fatalf("GetConfig = %+v, want the defaults", cfg)
	}
}

// A file that can't be read as a config is reported, not shown as an empty
// setup: the window's next save would overwrite the person's file with it.
func TestGetConfigReportsABrokenFile(t *testing.T) {
	path := configAt(t)
	if err := os.WriteFile(path, []byte(`{"devices": [`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := NewApp().GetConfig(); err == nil {
		t.Fatal("GetConfig succeeded on a broken file, want an error")
	}
}
