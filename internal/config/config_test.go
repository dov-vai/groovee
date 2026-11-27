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

func TestValidateSceneMode(t *testing.T) {
	cfg := Default()
	cfg.Mode = "scene"
	cfg.Device.IP = "192.168.1.200"
	if err := cfg.Validate(); err == nil {
		t.Error("scene mode without a scene validated, want an error")
	}
	cfg.Scene = &Scene{Name: "Fire", Code: 2440, Param: "AQID"}
	if err := cfg.Validate(); err != nil {
		t.Errorf("scene mode with a scene: %v", err)
	}
	cfg.Scene.Param = "not base64!"
	if err := cfg.Validate(); err == nil {
		t.Error("scene with broken param validated, want an error")
	}
}

// Files from before the Device tab play a scene with no deviceMode; the scene
// is the device effect they last picked.
func TestLoadBackfillsDeviceMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	data := `{"mode":"scene","device":{"ip":"1.2.3.4"},"scene":{"name":"Fire","code":2440,"param":""}}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.DeviceMode != "scene" {
		t.Errorf("DeviceMode = %q, want scene", cfg.DeviceMode)
	}
}

func TestValidateDeviceMode(t *testing.T) {
	cfg := Default()
	cfg.DeviceMode = "bogus"
	if err := cfg.Validate(); err == nil {
		t.Error("deviceMode bogus validated, want an error")
	}
	cfg.DeviceMode = "scene"
	if err := cfg.Validate(); err != nil {
		t.Errorf("deviceMode scene: %v", err)
	}
}

func TestValidateMusic(t *testing.T) {
	good := Default()
	good.Mode = "music"
	good.Device.IP = "192.168.1.200"
	if err := good.Validate(); err != nil {
		t.Fatalf("default music: %v", err)
	}
	bad := map[string]func(m *Music){
		"unknown preset":  func(m *Music) { m.Preset = "disco" },
		"sensitivity 100": func(m *Music) { m.Sensitivity = 100 },
		"sensitivity -1":  func(m *Music) { m.Sensitivity = -1 },
		"no colors":       func(m *Music) { m.Colors = nil },
		"nine colors":     func(m *Music) { m.Colors = append(m.Colors, "#ffffff", "#ffffff") },
		"bad color":       func(m *Music) { m.Colors[0] = "red" },
		"bad piece color": func(m *Music) { m.PieceColors = []string{"#12345"} },
	}
	for name, mutate := range bad {
		cfg := good
		cfg.Music.Colors = append([]string(nil), good.Music.Colors...)
		mutate(&cfg.Music)
		if err := cfg.Validate(); err == nil {
			t.Errorf("%s validated, want an error", name)
		}
	}
}
