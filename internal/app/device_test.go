package app

import (
	"testing"

	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/govee"
)

func musicCfg(model string) config.Config {
	cfg := config.Default()
	cfg.Mode = "music"
	cfg.Device = config.Device{IP: "192.168.1.200", Model: model}
	return cfg
}

// Pieces sharing a fixed color go out as one frame, as the Govee app sends it.
func TestMusicEffectMergesPieces(t *testing.T) {
	cfg := musicCfg("H6046")
	cfg.Music.FixedColor = true
	cfg.Music.PieceColors = []string{"#ff0000", "#ff0000"}
	e, err := musicEffect(cfg)
	if err != nil {
		t.Fatal(err)
	}
	red := govee.RGB{R: 0xff}
	if len(e.Fixed) != 1 || e.Fixed[0] != (govee.PieceColor{Mask: 0x11, Color: red}) {
		t.Errorf("both red: Fixed = %+v, want one {0x11 red}", e.Fixed)
	}

	cfg.Music.PieceColors = []string{"#ff0000", "#0000ff"}
	e, _ = musicEffect(cfg)
	want := []govee.PieceColor{{Mask: 0x01, Color: red}, {Mask: 0x10, Color: govee.RGB{B: 0xff}}}
	if len(e.Fixed) != 2 || e.Fixed[0] != want[0] || e.Fixed[1] != want[1] {
		t.Errorf("red and blue: Fixed = %+v, want %+v", e.Fixed, want)
	}

	cfg.Music.FixedColor = false
	if e, _ = musicEffect(cfg); len(e.Fixed) != 0 {
		t.Errorf("auto color: Fixed = %+v, want none", e.Fixed)
	}
}

// A music mode the model doesn't have (Vivid is the bars', not the lamp's)
// gets an error, not another model's packets.
func TestMusicNeedsSupport(t *testing.T) {
	if _, err := musicEffect(musicCfg("H6022")); err == nil {
		t.Error("music on the H6022 built an effect, want an error")
	}
}

// Without per-segment color the device takes one color for all of it.
func TestColorEffectWholeOnly(t *testing.T) {
	cfg := config.Default()
	cfg.Mode = "color"
	cfg.Device = config.Device{IP: "192.168.1.200", Model: "H6022"}
	cfg.Color.Segments = []config.SegmentColor{{Color: "#ff0000", Brightness: 100}, {Color: "#00ff00", Brightness: 100}}
	if _, _, err := colorEffect(cfg); err == nil {
		t.Error("two segment colors on the H6022 accepted, want an error")
	}
	cfg.Color.Segments = cfg.Color.Segments[:1]
	if n, segs, err := colorEffect(cfg); err != nil || n != 0 || len(segs) != 1 {
		t.Errorf("one color on the H6022: %d, %v, %v; want 0, one, nil", n, segs, err)
	}
	cfg.Device.Model = "H6046"
	cfg.Color.Segments = make([]config.SegmentColor, 10)
	for i := range cfg.Color.Segments {
		cfg.Color.Segments[i] = config.SegmentColor{Color: "#ff0000", Brightness: 100}
	}
	if n, _, err := colorEffect(cfg); err != nil || n != 10 {
		t.Errorf("ten on the H6046: %d, %v; want 10, nil", n, err)
	}
}

func TestDIYNeedsSupport(t *testing.T) {
	cfg := config.Default()
	cfg.Mode = "diy"
	cfg.Device = config.Device{IP: "192.168.1.200", Model: "H6022"}
	if _, err := diyEffect(cfg); err == nil {
		t.Error("DIY on the H6022 built an effect, want an error")
	}
	cfg.Device.Model = "H6046"
	if e, err := diyEffect(cfg); err != nil || len(e.Styles) != 1 {
		t.Errorf("default DIY on the H6046: %+v, %v", e, err)
	}
}
