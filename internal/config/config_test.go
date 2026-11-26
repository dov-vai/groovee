package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidatePlacementSides(t *testing.T) {
	cfg := Default()
	cfg.Mode = "audio"
	cfg.Device.IP = "192.168.1.200"

	cfg.Device.Placement = []Placement{{Side: "below"}}
	if err := cfg.Validate(); err != nil {
		t.Errorf("side below: %v", err)
	}
	for _, side := range []string{"behind", ""} {
		cfg.Device.Placement = []Placement{{Side: side}}
		if err := cfg.Validate(); err == nil {
			t.Errorf("side %q validated, want an error", side)
		}
	}
}

// Old files still carry video.mapping; it's simply ignored.
func TestLoadIgnoresOldMapping(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	data := `{"mode": "off", "video": {"mapping": [{"edge": "left", "flip": true}]}}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFrom(path); err != nil {
		t.Errorf("LoadFrom with old mapping: %v", err)
	}
}
