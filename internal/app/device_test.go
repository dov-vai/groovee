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

// A model whose music modes aren't known gets an error, not another model's
// packets.
func TestMusicNeedsSupport(t *testing.T) {
	if _, err := musicEffect(musicCfg("H6022")); err == nil {
		t.Error("music on the H6022 built an effect, want an error")
	}
}
