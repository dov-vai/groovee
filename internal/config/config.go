// Package config defines the on-disk configuration the GUI writes and the daemon
// reacts to. It's organized by sync mode: video{} and audio{} each hold that
// mode's own settings (including its frame rate); only the active mode runs, but
// both are retained so switching modes keeps their tuning.
package config

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/dov-vai/groovee/internal/govee"
)

// Config is the whole configuration document: the devices groovee drives, each
// with its own mode and settings, plus what they share.
type Config struct {
	Devices []DeviceConfig `json:"devices"`
	Session Session        `json:"session"`
	Capture Capture        `json:"capture"`
}

// Capture is what the devices share: the screen and the audio are each captured
// once however many devices use them.
type Capture struct {
	// RestoreToken remembers the monitor picked in the portal's screen-share
	// dialog so restarting video sync doesn't re-prompt. It is daemon-owned:
	// the portal reissues it on every start and the daemon writes it back here.
	// Clearing it is the "pick a different monitor" gesture — the next start
	// shows the picker again (the GUI's ClearRestoreToken does exactly that).
	RestoreToken string `json:"restoreToken,omitempty"`

	// AudioSource is the shared audio capture input: "" = default sink monitor,
	// else a monitor name.
	AudioSource string `json:"audioSource"`
}

// DeviceConfig is one light: where it is, what it does, and the settings of
// every mode it can run.
type DeviceConfig struct {
	IP    string `json:"ip"`
	Model string `json:"model"` // selects segment count + layout from the catalog
	Name  string `json:"name,omitempty"`

	// Placement says where each of the device's pieces sits around the screen,
	// in piece order (govee.PiecesFor). Missing entries use the piece's default;
	// extra ones are ignored.
	Placement []Placement `json:"placement,omitempty"`

	Layout *LayoutConfig `json:"layout,omitempty"` // optional geometry override
	Mode   string        `json:"mode"`             // "off" | "video" | "audio" | a device mode (IsDeviceMode)
	// DeviceMode is the device effect last picked on the Device tab, which
	// the tray's Device item plays again; "" until one is picked.
	DeviceMode string `json:"deviceMode,omitempty"`
	Video      Video  `json:"video"`
	Audio      Audio  `json:"audio"`
	Scene      *Scene `json:"scene,omitempty"` // the built-in scene "scene" mode plays
	Music      Music  `json:"music"`           // what "music" mode plays
	Color      Color  `json:"color"`           // what "color" mode shows
	DIY        DIY    `json:"diy"`             // what "diy" mode plays
}

// UnmarshalJSON starts from DefaultDevice so settings a file leaves out keep
// sane values, as the whole config always did; mode is "off" when absent.
func (d *DeviceConfig) UnmarshalJSON(data []byte) error {
	type plain DeviceConfig // no methods, so decoding doesn't recurse
	p := plain(DefaultDevice("", ""))
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	*d = DeviceConfig(p)
	return nil
}

// Device returns the configured device with this IP.
func (c Config) Device(ip string) (DeviceConfig, bool) {
	for _, d := range c.Devices {
		if d.IP == ip {
			return d, true
		}
	}
	return DeviceConfig{}, false
}

// DIY is a DIY effect: a style animating a list of colors, or a combo of up
// to four styles played in turn.
type DIY struct {
	Effects []string `json:"effects"` // 1-4 DIY style names (govee.FeaturesFor), in play order
	Colors  []string `json:"colors"`  // 1-8 hex colors
	Speed   int      `json:"speed"`   // 0-100
}

// Color is a static color the device shows by itself: one entry for the whole
// device, or one per segment (govee.FeaturesFor's SegmentColors).
type Color struct {
	Segments []SegmentColor `json:"segments"`
}

// SegmentColor is one segment's color. Kelvin > 0 makes it a white
// temperature instead (2000-9000 K).
type SegmentColor struct {
	Color      string `json:"color"`
	Kelvin     int    `json:"kelvin"`
	Brightness int    `json:"brightness"` // 1-100
}

// Music is the device's own music mode: it listens through its microphone.
type Music struct {
	Preset      string `json:"preset"`      // a music preset name (govee.FeaturesFor)
	Sensitivity int    `json:"sensitivity"` // 0-99
	Soft        bool   `json:"soft"`        // presets with a style: soft rather than dynamic
	// FixedColor gives each piece its own fixed color (PieceColors, in piece
	// order; a missing one is red) instead of the device picking colors. For
	// presets without a color list.
	FixedColor  bool     `json:"fixedColor"`
	PieceColors []string `json:"pieceColors,omitempty"`
	// Colors is the list color-list presets cycle, 1-8 hex colors; shared by
	// them, so switching between them keeps it.
	Colors []string `json:"colors"`
}

// RainbowColors are the seven colors the Govee app starts color lists with.
var RainbowColors = []string{"#ff0000", "#ff7f00", "#ffff00", "#00ff00", "#0000ff", "#00ffff", "#8b00ff"}

// IsDeviceMode reports whether mode is one the device plays by itself (the
// Device tab's effects), as opposed to groovee streaming to it or nothing.
func IsDeviceMode(mode string) bool {
	switch mode {
	case "scene", "music", "color", "diy":
		return true
	}
	return false
}

// DeviceEffect is the section the device's device mode plays (nil for other
// modes), for telling whether the effect changed.
func (d DeviceConfig) DeviceEffect() any {
	switch d.Mode {
	case "scene":
		return d.Scene
	case "music":
		return d.Music
	case "color":
		return d.Color
	case "diy":
		return d.DIY
	}
	return nil
}

// Scene is one of the device's built-in scenes, kept whole (not just its name)
// so it can be restored without asking Govee's servers again.
type Scene struct {
	Name  string `json:"name"`
	Code  uint16 `json:"code"`
	Param string `json:"param"` // the scene's animation data, base64; "" for code-only scenes
}

// Session controls what syncing does when the desktop session goes away.
//
// Locking and exiting are preferences. Suspend is not: while the machine sleeps
// nothing drives the lights, so they'd sit on a frozen frame until the device
// drops out of streaming mode on its own — the daemon always powers them off
// before sleep and picks back up on resume.
type Session struct {
	// OnLock is what to do while the screen is locked:
	//   "off"       — stop syncing and power the lights off (restored on unlock)
	//   "keepAudio" — audio keeps running; video stops and powers off, since the
	//                 compositor tears the screen cast down at lock anyway
	//   "ignore"    — carry on
	OnLock string `json:"onLock"`

	// OnExit is what to do when the daemon goes away — shutdown, logout, or Quit
	// from the tray:
	//   "off"    — power the lights off on the way out
	//   "ignore" — leave them be, so they fall back to whatever static setting
	//              the device held before streaming took over
	OnExit string `json:"onExit"`
}

// Lock behaviors for Session.OnLock.
const (
	OnLockOff       = "off"
	OnLockKeepAudio = "keepAudio"
	OnLockIgnore    = "ignore"
)

// Exit behaviors for Session.OnExit.
const (
	OnExitOff    = "off"
	OnExitIgnore = "ignore"
)

// Placement is where one piece of the device sits relative to the screen.
type Placement struct {
	Side     string `json:"side"`     // "left" | "above" | "below" | "right"
	Lying    bool   `json:"lying"`    // lying flat; ignored for pieces that can't lie
	Reversed bool   `json:"reversed"` // upside down when standing, left-right swapped when lying
	// Off switches the piece off on its own, for pieces that can be (the
	// device keeps it dark whatever plays, streaming included).
	Off bool `json:"off,omitempty"`
}

// Video is the screen-mirroring mode: sample the monitor edges onto the bars.
type Video struct {
	FPS          int     `json:"fps"`          // capture + stream rate
	EdgeFrac     float64 `json:"edgeFrac"`     // depth sampled inward from each edge: a fraction of the width at the sides, of the height above and below
	Smoothing    float64 `json:"smoothing"`    // rise settling time in ms (higher = smoother); 0 = instant
	FadeOut      float64 `json:"fadeOut"`      // fade-out settling time in ms (higher = longer afterglow); 0 = same as Smoothing
	Saturation   float64 `json:"saturation"`   // >1 pops
	GammaCorrect bool    `json:"gammaCorrect"` // average edge pixels in linear light
}

// Audio is the audio-reactive mode. It picks one audio Effect and holds each
// effect's settings.
type Audio struct {
	FPS        int        `json:"fps"`    // stream rate
	Effect     string     `json:"effect"` // bassBounce | gravity | scroll | bandSplit
	BassBounce BassBounce `json:"bassBounce"`
}

// BassBounce tunes the bass-bounce audio effect.
type BassBounce struct {
	Attack       float64 `json:"attack"`       // envelope rise smoothing
	Release      float64 `json:"release"`      // envelope fall smoothing (the "bounce")
	BassCutoffHz float64 `json:"bassCutoffHz"` // low-pass corner for the bass band
	Gain         float64 `json:"gain"`         // manual multiplier on the auto-gained level
	Contrast     float64 `json:"contrast"`     // power curve on the level; >1 darkens the resting baseline so only stronger hits fill the bar
	Theme        Theme   `json:"theme"`        // this effect's color theme
}

// Theme selects a color palette, either a named preset or a custom gradient.
type Theme struct {
	Preset   string   `json:"preset,omitempty"`   // vu, fire, ocean, rainbow, nebula, dusk, vapor, gem, white, album
	Gradient []string `json:"gradient,omitempty"` // custom hex stops, e.g. ["#00ff00","#ff0000"]
}

// LayoutConfig overrides the model's catalog geometry.
type LayoutConfig struct {
	Segments int         `json:"segments"`
	Bars     []BarConfig `json:"bars"`
}

// Layout converts the override to a govee.Layout: each bar becomes a column.
func (l LayoutConfig) Layout() govee.Layout {
	runs := make([]govee.Run, len(l.Bars))
	for i, b := range l.Bars {
		runs[i] = govee.Run{Start: b.Start, Count: b.Count}
	}
	return govee.RunsLayout(l.Segments, runs...)
}

// BarConfig is one physical bar in a layout override.
type BarConfig struct {
	Start int `json:"start"`
	Count int `json:"count"`
}

// Default returns a starting configuration: no devices yet.
func Default() Config {
	return Config{
		Devices: []DeviceConfig{},
		Session: Session{OnLock: OnLockOff, OnExit: OnExitOff},
	}
}

// DefaultDevice returns a device with sensible settings for every mode (syncing
// off).
func DefaultDevice(ip, model string) DeviceConfig {
	return DeviceConfig{
		IP:    ip,
		Model: model,
		Mode:  "off",
		Video: Video{
			FPS:          30,
			EdgeFrac:     0.15,
			Smoothing:    120, // ms rise settling time
			FadeOut:      250, // ms fade-out; longer than the rise → gentle afterglow
			Saturation:   1.2,
			GammaCorrect: false,
		},
		Audio: Audio{
			FPS:    30,
			Effect: "bassBounce",
			BassBounce: BassBounce{
				Attack:       0.28,
				Release:      0.05,
				BassCutoffHz: 150,
				Gain:         1.0,
				Contrast:     1.6,
				Theme:        Theme{Preset: "vu"},
			},
		},
		Music: Music{
			Preset:      "vivid",
			Sensitivity: 50,
			Colors:      append([]string(nil), RainbowColors...),
		},
		Color: Color{Segments: []SegmentColor{{Color: "#ffffff", Brightness: 100}}},
		DIY: DIY{
			Effects: []string{"fade"},
			Colors:  append([]string(nil), RainbowColors...),
			Speed:   50,
		},
	}
}

// Path returns the config file path ($XDG_CONFIG_HOME/groovee/config.json).
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "groovee", "config.json"), nil
}

// Load reads the config at Path. A missing file is not an error: it returns the
// Default config, so a fresh install runs without any file present.
func Load() (Config, error) {
	path, err := Path()
	if err != nil {
		return Config{}, err
	}
	return LoadFrom(path)
}

// LoadFrom reads the config from a specific path (missing file → Default).
func LoadFrom(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return Default(), nil
	}
	if err != nil {
		return Config{}, err
	}
	// Start from Default so fields absent in the file keep sane values.
	cfg := Default()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parsing %s: %w", path, err)
	}
	// A device playing an effect has picked it, even if the file never said so.
	for i := range cfg.Devices {
		d := &cfg.Devices[i]
		if d.DeviceMode == "" && IsDeviceMode(d.Mode) {
			d.DeviceMode = d.Mode
		}
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Save writes the config to Path atomically (temp file + rename), so a watcher
// never observes a partially written file.
func Save(cfg Config) error {
	path, err := Path()
	if err != nil {
		return err
	}
	return SaveTo(path, cfg)
}

// SaveTo writes the config to a specific path atomically.
func SaveTo(path string, cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.json.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op once renamed
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// Validate reports whether the config can be built into a running pipeline.
func (c Config) Validate() error {
	seen := map[string]bool{}
	for _, d := range c.Devices {
		if d.IP == "" {
			return fmt.Errorf("a device has no IP")
		}
		if seen[d.IP] {
			return fmt.Errorf("device %s is listed twice", d.IP)
		}
		seen[d.IP] = true
		if err := d.validate(); err != nil {
			return fmt.Errorf("device %s: %w", d.IP, err)
		}
	}
	switch c.Session.OnLock {
	case OnLockOff, OnLockKeepAudio, OnLockIgnore:
	default:
		return fmt.Errorf("unknown session.onLock %q", c.Session.OnLock)
	}
	switch c.Session.OnExit {
	case OnExitOff, OnExitIgnore:
	default:
		return fmt.Errorf("unknown session.onExit %q", c.Session.OnExit)
	}
	return nil
}

func (d DeviceConfig) validate() error {
	switch d.Mode {
	case "off", "video", "audio", "scene", "music", "color", "diy":
	default:
		return fmt.Errorf("unknown mode %q", d.Mode)
	}
	if d.DeviceMode != "" && !IsDeviceMode(d.DeviceMode) {
		return fmt.Errorf("unknown deviceMode %q", d.DeviceMode)
	}
	if d.Mode == "scene" && d.Scene == nil {
		return fmt.Errorf("mode %q needs a scene", d.Mode)
	}
	if d.Scene != nil {
		if _, err := base64.StdEncoding.DecodeString(d.Scene.Param); err != nil {
			return fmt.Errorf("scene %q: param: %w", d.Scene.Name, err)
		}
	}
	if d.Video.FPS < 0 || d.Audio.FPS < 0 {
		return fmt.Errorf("fps must be >= 0")
	}
	if d.Mode == "audio" {
		switch d.Audio.Effect {
		case "bassBounce", "gravity", "scroll", "bandSplit":
		default:
			return fmt.Errorf("unknown audio effect %q", d.Audio.Effect)
		}
	}
	if d.Mode == "music" {
		if err := d.Music.validate(); err != nil {
			return fmt.Errorf("music: %w", err)
		}
	}
	if d.Mode == "color" {
		if err := d.Color.validate(); err != nil {
			return fmt.Errorf("color: %w", err)
		}
	}
	if d.Mode == "diy" {
		if err := d.DIY.validate(); err != nil {
			return fmt.Errorf("diy: %w", err)
		}
	}
	for i, p := range d.Placement {
		if !govee.Side(p.Side).Valid() {
			return fmt.Errorf("placement[%d]: unknown side %q", i, p.Side)
		}
	}
	if d.Layout != nil {
		if d.Layout.Segments <= 0 {
			return fmt.Errorf("layout.segments must be > 0")
		}
		for i, b := range d.Layout.Bars {
			if b.Count <= 0 || b.Start < 0 {
				return fmt.Errorf("layout.bars[%d] invalid", i)
			}
		}
	}
	return nil
}

func (m Music) validate() error {
	if !govee.KnownMusicPreset(m.Preset) {
		return fmt.Errorf("unknown preset %q", m.Preset)
	}
	if m.Sensitivity < 0 || m.Sensitivity > 99 {
		return fmt.Errorf("sensitivity %d out of 0-99", m.Sensitivity)
	}
	if n := len(m.Colors); n < 1 || n > govee.MaxMusicColors {
		return fmt.Errorf("%d colors, want 1-%d", n, govee.MaxMusicColors)
	}
	if err := validColors(m.Colors); err != nil {
		return err
	}
	return validColors(m.PieceColors)
}

func validColors(colors []string) error {
	for _, c := range colors {
		if _, ok := govee.ParseHex(c); !ok {
			return fmt.Errorf("bad color %q", c)
		}
	}
	return nil
}

func (c Color) validate() error {
	if n := len(c.Segments); n < 1 || n > govee.MaxSegmentColors {
		return fmt.Errorf("%d segments, want 1-%d", n, govee.MaxSegmentColors)
	}
	for i, s := range c.Segments {
		if _, ok := govee.ParseHex(s.Color); !ok {
			return fmt.Errorf("segment %d: bad color %q", i, s.Color)
		}
		if s.Kelvin != 0 && (s.Kelvin < 2000 || s.Kelvin > 9000) {
			return fmt.Errorf("segment %d: %d K out of 2000-9000", i, s.Kelvin)
		}
		if s.Brightness < 1 || s.Brightness > 100 {
			return fmt.Errorf("segment %d: brightness %d out of 1-100", i, s.Brightness)
		}
	}
	return nil
}

func (d DIY) validate() error {
	if n := len(d.Effects); n < 1 || n > govee.MaxDIYStyles {
		return fmt.Errorf("%d effects, want 1-%d", n, govee.MaxDIYStyles)
	}
	for _, e := range d.Effects {
		if !govee.KnownDIYStyle(e) {
			return fmt.Errorf("unknown style %q", e)
		}
	}
	if n := len(d.Colors); n < 1 || n > govee.MaxDIYColors {
		return fmt.Errorf("%d colors, want 1-%d", n, govee.MaxDIYColors)
	}
	if d.Speed < 0 || d.Speed > 100 {
		return fmt.Errorf("speed %d out of 0-100", d.Speed)
	}
	return validColors(d.Colors)
}
