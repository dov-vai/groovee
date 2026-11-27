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

// Config is the whole configuration document.
type Config struct {
	Device Device `json:"device"`
	Mode   string `json:"mode"` // "off" | "video" | "audio" | a device mode (IsDeviceMode)
	// DeviceMode is the device effect last picked on the Device tab, which
	// the tray's Device item plays again; "" until one is picked.
	DeviceMode string        `json:"deviceMode,omitempty"`
	Video      Video         `json:"video"`
	Audio      Audio         `json:"audio"`
	Session    Session       `json:"session"`
	Layout     *LayoutConfig `json:"layout,omitempty"` // optional geometry override
	Scene      *Scene        `json:"scene,omitempty"`  // the built-in scene "scene" mode plays
	Music      Music         `json:"music"`            // what "music" mode plays
	Color      Color         `json:"color"`            // what "color" mode shows
	DIY        DIY           `json:"diy"`              // what "diy" mode plays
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

// DeviceEffect is the section the config's device mode plays (nil for other
// modes), for telling whether the effect changed.
func (c Config) DeviceEffect() any {
	switch c.Mode {
	case "scene":
		return c.Scene
	case "music":
		return c.Music
	case "color":
		return c.Color
	case "diy":
		return c.DIY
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

// Device identifies the target light and where its pieces sit.
type Device struct {
	IP    string `json:"ip"`
	Model string `json:"model"` // selects segment count + layout from the catalog

	// Placement says where each of the device's pieces sits around the screen,
	// in piece order (govee.PiecesFor). Missing entries use the piece's default;
	// extra ones are ignored.
	Placement []Placement `json:"placement,omitempty"`
}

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

	// RestoreToken remembers the monitor picked in the portal's screen-share
	// dialog so restarting video sync doesn't re-prompt. It is daemon-owned:
	// the portal reissues it on every start and the daemon writes it back here.
	// Clearing it is the "pick a different monitor" gesture — the next start
	// shows the picker again (the GUI's ClearRestoreToken does exactly that).
	RestoreToken string `json:"restoreToken,omitempty"`
}

// Audio is the audio-reactive mode. It picks one audio Effect and holds each
// effect's settings; Source is the shared capture input.
type Audio struct {
	FPS        int        `json:"fps"`    // stream rate
	Source     string     `json:"source"` // "" = default sink monitor, else a monitor name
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

// Default returns a sensible starting configuration (syncing off).
func Default() Config {
	return Config{
		Device: Device{Model: "H6046"},
		Mode:   "off",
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
			Source: "",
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
		Session: Session{OnLock: OnLockOff, OnExit: OnExitOff},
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
	// Files from before the Device tab: the effect playing is the one picked.
	if cfg.DeviceMode == "" && IsDeviceMode(cfg.Mode) {
		cfg.DeviceMode = cfg.Mode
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
	switch c.Mode {
	case "off", "video", "audio", "scene", "music", "color", "diy":
	default:
		return fmt.Errorf("unknown mode %q", c.Mode)
	}
	if c.DeviceMode != "" && !IsDeviceMode(c.DeviceMode) {
		return fmt.Errorf("unknown deviceMode %q", c.DeviceMode)
	}
	if c.Mode == "scene" && c.Scene == nil {
		return fmt.Errorf("mode %q needs a scene", c.Mode)
	}
	if c.Scene != nil {
		if _, err := base64.StdEncoding.DecodeString(c.Scene.Param); err != nil {
			return fmt.Errorf("scene %q: param: %w", c.Scene.Name, err)
		}
	}
	if c.Mode != "off" && c.Device.IP == "" {
		return fmt.Errorf("mode %q needs a device IP", c.Mode)
	}
	if c.Video.FPS < 0 || c.Audio.FPS < 0 {
		return fmt.Errorf("fps must be >= 0")
	}
	if c.Mode == "audio" {
		switch c.Audio.Effect {
		case "bassBounce", "gravity", "scroll", "bandSplit":
		default:
			return fmt.Errorf("unknown audio effect %q", c.Audio.Effect)
		}
	}
	if c.Mode == "music" {
		if err := c.Music.validate(); err != nil {
			return fmt.Errorf("music: %w", err)
		}
	}
	if c.Mode == "color" {
		if err := c.Color.validate(); err != nil {
			return fmt.Errorf("color: %w", err)
		}
	}
	if c.Mode == "diy" {
		if err := c.DIY.validate(); err != nil {
			return fmt.Errorf("diy: %w", err)
		}
	}
	for i, p := range c.Device.Placement {
		if !govee.Side(p.Side).Valid() {
			return fmt.Errorf("device.placement[%d]: unknown side %q", i, p.Side)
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
	if c.Layout != nil {
		if c.Layout.Segments <= 0 {
			return fmt.Errorf("layout.segments must be > 0")
		}
		for i, b := range c.Layout.Bars {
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
