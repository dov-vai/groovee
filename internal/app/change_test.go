package app

import (
	"testing"

	"github.com/dov-vai/groovee/internal/config"
)

func TestClassify(t *testing.T) {
	base := func(mode string) config.DeviceConfig {
		c := config.DefaultDevice("192.0.2.1", "H6046")
		c.Mode = mode
		c.Scene = &config.Scene{Name: "Aurora", Code: 1}
		return c
	}
	tests := []struct {
		name string
		mode string
		edit func(*config.DeviceConfig)
		want change
	}{
		{"nothing changed", "video", func(c *config.DeviceConfig) {}, unaffected},

		// A device's name is for people, not the pipeline.
		{"name", "video", func(c *config.DeviceConfig) { c.Name = "Desk" }, unaffected},

		// Video tuning reaches running video sync...
		{"edge depth", "video", func(c *config.DeviceConfig) { c.Video.EdgeFrac = 0.3 }, live},
		{"smoothing", "video", func(c *config.DeviceConfig) { c.Video.Smoothing = 10 }, live},
		{"fade-out", "video", func(c *config.DeviceConfig) { c.Video.FadeOut = 10 }, live},
		{"saturation", "video", func(c *config.DeviceConfig) { c.Video.Saturation = 2 }, live},
		{"gamma", "video", func(c *config.DeviceConfig) { c.Video.GammaCorrect = true }, live},
		{"placement in video", "video", func(c *config.DeviceConfig) { reverseFirst(c) }, live},
		// ...but the capture's rate is fixed when it opens.
		{"video fps", "video", func(c *config.DeviceConfig) { c.Video.FPS = 60 }, restart},
		// ...and means nothing to the other modes.
		{"video tuning in audio", "audio", func(c *config.DeviceConfig) { c.Video.Smoothing = 10 }, unaffected},
		{"video fps in audio", "audio", func(c *config.DeviceConfig) { c.Video.FPS = 60 }, unaffected},

		// Audio tuning reaches running audio sync.
		{"attack", "audio", func(c *config.DeviceConfig) { c.Audio.BassBounce.Attack = 0.5 }, live},
		{"release", "audio", func(c *config.DeviceConfig) { c.Audio.BassBounce.Release = 0.5 }, live},
		{"gain", "audio", func(c *config.DeviceConfig) { c.Audio.BassBounce.Gain = 2 }, live},
		{"contrast", "audio", func(c *config.DeviceConfig) { c.Audio.BassBounce.Contrast = 2 }, live},
		{"bass cutoff", "audio", func(c *config.DeviceConfig) { c.Audio.BassBounce.BassCutoffHz = 90 }, live},
		{"audio fps", "audio", func(c *config.DeviceConfig) { c.Audio.FPS = 60 }, live},
		{"effect", "audio", func(c *config.DeviceConfig) { c.Audio.Effect = "gravity" }, live},
		{"theme", "audio", func(c *config.DeviceConfig) { c.Audio.BassBounce.Theme.Preset = "album" }, live},
		{"placement in audio", "audio", func(c *config.DeviceConfig) { reverseFirst(c) }, live},
		{"audio tuning in video", "video", func(c *config.DeviceConfig) { c.Audio.BassBounce.Gain = 2 }, unaffected},

		// A scene plays on the device; restarting is how it's sent again.
		{"scene", "scene", func(c *config.DeviceConfig) { c.Scene = &config.Scene{Name: "Rain", Code: 2} }, restart},
		{"placement in scene", "scene", func(c *config.DeviceConfig) { reverseFirst(c) }, unaffected},
		{"scene in audio", "audio", func(c *config.DeviceConfig) { c.Scene = nil }, unaffected},

		// What the pipeline is built around needs a fresh one, whatever the mode.
		{"mode", "video", func(c *config.DeviceConfig) { c.Mode = "audio" }, restart},
		{"device address", "audio", func(c *config.DeviceConfig) { c.IP = "192.0.2.2" }, restart},
		{"device model", "video", func(c *config.DeviceConfig) { c.Model = "H6047" }, restart},
		{"layout override", "audio", func(c *config.DeviceConfig) {
			c.Layout = &config.LayoutConfig{Segments: 4, Bars: []config.BarConfig{{Start: 0, Count: 4}}}
		}, restart},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cur := base(tt.mode)
			next := base(tt.mode)
			tt.edit(&next)
			if got := classify(cur, next); got != tt.want {
				t.Errorf("classify = %v, want %v", got, tt.want)
			}
		})
	}
}

// reverseFirst turns the device's first piece around.
func reverseFirst(c *config.DeviceConfig) {
	c.Placement = []config.Placement{{Side: "left", Reversed: true}}
}

// A device effect is sent once, so any change to it is sent again; where the
// pieces sit doesn't matter to it.
func TestClassifyMusic(t *testing.T) {
	cur := config.DefaultDevice("192.168.1.200", "H6046")
	cur.Mode = "music"

	next := cur
	next.Music.Sensitivity = 10
	if got := classify(cur, next); got != restart {
		t.Errorf("sensitivity changed: %v, want restart", got)
	}
	next = cur
	next.Placement = []config.Placement{{Side: "right"}}
	if got := classify(cur, next); got != unaffected {
		t.Errorf("placement changed: %v, want unaffected", got)
	}
}
