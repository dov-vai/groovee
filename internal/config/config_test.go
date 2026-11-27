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

func TestValidateColor(t *testing.T) {
	good := Default()
	good.Mode = "color"
	good.Device.IP = "192.168.1.200"
	if err := good.Validate(); err != nil {
		t.Fatalf("default color: %v", err)
	}
	seg := SegmentColor{Color: "#ffffff", Brightness: 100}
	bad := map[string][]SegmentColor{
		"no segments":    nil,
		"17 segments":    make([]SegmentColor, 17),
		"bad color":      {{Color: "white", Brightness: 100}},
		"kelvin 1500":    {{Color: "#ffffff", Kelvin: 1500, Brightness: 100}},
		"kelvin 9500":    {{Color: "#ffffff", Kelvin: 9500, Brightness: 100}},
		"brightness 0":   {{Color: "#ffffff", Brightness: 0}},
		"brightness 101": {{Color: "#ffffff", Brightness: 101}},
	}
	for name, segs := range bad {
		cfg := good
		cfg.Color.Segments = segs
		if name == "17 segments" {
			for i := range segs {
				segs[i] = seg
			}
		}
		if err := cfg.Validate(); err == nil {
			t.Errorf("%s validated, want an error", name)
		}
	}
	ok := good
	ok.Color.Segments = []SegmentColor{{Color: "#ffffff", Kelvin: 2000, Brightness: 1}}
	if err := ok.Validate(); err != nil {
		t.Errorf("2000 K at 1%%: %v", err)
	}
}

func TestValidateDIY(t *testing.T) {
	good := Default()
	good.Mode = "diy"
	good.Device.IP = "192.168.1.200"
	if err := good.Validate(); err != nil {
		t.Fatalf("default diy: %v", err)
	}
	bad := map[string]func(d *DIY){
		"no effects":    func(d *DIY) { d.Effects = nil },
		"five effects":  func(d *DIY) { d.Effects = []string{"fade", "fade", "fade", "fade", "fade"} },
		"unknown style": func(d *DIY) { d.Effects = []string{"disco"} },
		"no colors":     func(d *DIY) { d.Colors = nil },
		"nine colors":   func(d *DIY) { d.Colors = append(d.Colors, "#ffffff", "#ffffff") },
		"bad color":     func(d *DIY) { d.Colors = []string{"blue"} },
		"speed 101":     func(d *DIY) { d.Speed = 101 },
	}
	for name, mutate := range bad {
		cfg := good
		cfg.DIY.Colors = append([]string(nil), good.DIY.Colors...)
		mutate(&cfg.DIY)
		if err := cfg.Validate(); err == nil {
			t.Errorf("%s validated, want an error", name)
		}
	}
}
