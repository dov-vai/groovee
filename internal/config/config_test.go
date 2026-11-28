package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// cloneDevices copies the device list so a test can change one device without
// touching the config it started from.
func cloneDevices(c Config) Config {
	c.Devices = append([]DeviceConfig(nil), c.Devices...)
	return c
}

// oneDevice is a config with a single H6046 in the given mode.
func oneDevice(mode string) Config {
	cfg := Default()
	d := DefaultDevice("192.168.1.200", "H6046")
	d.Mode = mode
	cfg.Devices = []DeviceConfig{d}
	return cfg
}

func TestValidatePlacementSides(t *testing.T) {
	cfg := oneDevice("audio")
	d := &cfg.Devices[0]

	d.Placement = []Placement{{Side: "below"}}
	if err := cfg.Validate(); err != nil {
		t.Errorf("side below: %v", err)
	}
	for _, side := range []string{"behind", ""} {
		d.Placement = []Placement{{Side: side}}
		if err := cfg.Validate(); err == nil {
			t.Errorf("side %q validated, want an error", side)
		}
	}
}

// Old files still carry video.mapping; it's simply ignored.
func TestLoadIgnoresOldMapping(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	data := `{"devices": [{"ip": "1.2.3.4", "model": "H6046", "mode": "off", "video": {"mapping": [{"edge": "left", "flip": true}]}}]}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFrom(path); err != nil {
		t.Errorf("LoadFrom with old mapping: %v", err)
	}
}

func TestValidateSceneMode(t *testing.T) {
	cfg := oneDevice("scene")
	d := &cfg.Devices[0]
	if err := cfg.Validate(); err == nil {
		t.Error("scene mode without a scene validated, want an error")
	}
	d.Scene = &Scene{Name: "Fire", Code: 2440, Param: "AQID"}
	if err := cfg.Validate(); err != nil {
		t.Errorf("scene mode with a scene: %v", err)
	}
	d.Scene.Param = "not base64!"
	if err := cfg.Validate(); err == nil {
		t.Error("scene with broken param validated, want an error")
	}
}

// Files from before the Device tab play a scene with no deviceMode; the scene
// is the device effect they last picked.
func TestLoadBackfillsDeviceMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	data := `{"devices":[{"ip":"1.2.3.4","model":"H6046","mode":"scene","scene":{"name":"Fire","code":2440,"param":""}}]}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got := cfg.Devices[0].DeviceMode; got != "scene" {
		t.Errorf("DeviceMode = %q, want scene", got)
	}
}

func TestValidateDeviceMode(t *testing.T) {
	cfg := oneDevice("off")
	cfg.Devices[0].DeviceMode = "bogus"
	if err := cfg.Validate(); err == nil {
		t.Error("deviceMode bogus validated, want an error")
	}
	cfg.Devices[0].DeviceMode = "scene"
	if err := cfg.Validate(); err != nil {
		t.Errorf("deviceMode scene: %v", err)
	}
}

func TestValidateMusic(t *testing.T) {
	good := oneDevice("music")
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
		cfg := cloneDevices(good)
		cfg.Devices[0].Music.Colors = append([]string(nil), good.Devices[0].Music.Colors...)
		mutate(&cfg.Devices[0].Music)
		if err := cfg.Validate(); err == nil {
			t.Errorf("%s validated, want an error", name)
		}
	}
}

func TestValidateColor(t *testing.T) {
	good := oneDevice("color")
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
		cfg := cloneDevices(good)
		cfg.Devices[0].Color.Segments = segs
		if name == "17 segments" {
			for i := range segs {
				segs[i] = seg
			}
		}
		if err := cfg.Validate(); err == nil {
			t.Errorf("%s validated, want an error", name)
		}
	}
	ok := cloneDevices(good)
	ok.Devices[0].Color.Segments = []SegmentColor{{Color: "#ffffff", Kelvin: 2000, Brightness: 1}}
	if err := ok.Validate(); err != nil {
		t.Errorf("2000 K at 1%%: %v", err)
	}
}

func TestValidateDIY(t *testing.T) {
	good := oneDevice("diy")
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
		cfg := cloneDevices(good)
		cfg.Devices[0].DIY.Colors = append([]string(nil), good.Devices[0].DIY.Colors...)
		mutate(&cfg.Devices[0].DIY)
		if err := cfg.Validate(); err == nil {
			t.Errorf("%s validated, want an error", name)
		}
	}
}

func TestValidateRefusesDuplicateIPs(t *testing.T) {
	cfg := Default()
	cfg.Devices = []DeviceConfig{
		DefaultDevice("192.168.1.2", "H6046"),
		DefaultDevice("192.168.1.2", "H6046"),
	}
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "192.168.1.2") {
		t.Errorf("duplicate IPs: err = %v, want one naming 192.168.1.2", err)
	}
}

func TestValidateRefusesDeviceWithoutIP(t *testing.T) {
	cfg := Default()
	cfg.Devices = []DeviceConfig{DefaultDevice("", "H6046")}
	if err := cfg.Validate(); err == nil {
		t.Error("device without an IP validated, want an error")
	}
}

func TestValidatePrefixesDeviceErrors(t *testing.T) {
	cfg := oneDevice("diy")
	cfg.Devices[0].IP = "192.168.1.2"
	cfg.Devices[0].DIY.Effects = nil
	err := cfg.Validate()
	if err == nil || !strings.HasPrefix(err.Error(), "device 192.168.1.2: diy:") {
		t.Errorf("err = %v, want prefix %q", err, "device 192.168.1.2: diy:")
	}
}

func TestRoundTripDevices(t *testing.T) {
	cfg := Default()
	bars := DefaultDevice("192.168.1.2", "H6046")
	bars.Mode = "video"
	lamp := DefaultDevice("192.168.1.247", "H6022")
	lamp.Mode = "audio"
	cfg.Devices = []DeviceConfig{bars, lamp}
	cfg.Capture = Capture{RestoreToken: "tok", AudioSource: ""}

	path := filepath.Join(t.TempDir(), "config.json")
	if err := SaveTo(path, cfg); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !reflect.DeepEqual(got, cfg) {
		t.Errorf("round trip changed the config:\n got %+v\nwant %+v", got, cfg)
	}
}

func TestDeviceLookup(t *testing.T) {
	cfg := Default()
	cfg.Devices = []DeviceConfig{
		DefaultDevice("192.168.1.2", "H6046"),
		DefaultDevice("192.168.1.247", "H6022"),
	}
	d, ok := cfg.Device("192.168.1.247")
	if !ok || d.Model != "H6022" {
		t.Errorf("Device(lamp) = %+v, %v; want the H6022", d, ok)
	}
	if _, ok := cfg.Device("10.0.0.1"); ok {
		t.Error("Device(unknown) found one, want false")
	}
}

// An old single-device file has no devices key: it loads as an empty set.
func TestLoadOldShapeHasNoDevices(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	data := `{"device":{"ip":"1.2.3.4","model":"H6046"},"mode":"video"}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(cfg.Devices) != 0 {
		t.Errorf("Devices = %+v, want none", cfg.Devices)
	}
}

// A hand-written device keeps the defaults for everything the file leaves out.
func TestLoadDeviceKeepsDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	data := `{"devices":[{"ip":"1.2.3.4","model":"H6046","mode":"video"},
		{"ip":"1.2.3.5","model":"H6046","audio":{"effect":"gravity"}}]}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	want := DefaultDevice("", "")
	v := cfg.Devices[0]
	if v.Video.EdgeFrac != want.Video.EdgeFrac || v.Video.Saturation != want.Video.Saturation {
		t.Errorf("video = %+v, want the defaults %+v", v.Video, want.Video)
	}
	a := cfg.Devices[1]
	if a.Mode != "off" {
		t.Errorf("Mode = %q, want off when absent", a.Mode)
	}
	if a.Audio.Effect != "gravity" || a.Audio.FPS != want.Audio.FPS || !reflect.DeepEqual(a.Audio.BassBounce, want.Audio.BassBounce) {
		t.Errorf("audio = %+v, want gravity over the default fps and bassBounce", a.Audio)
	}
}
