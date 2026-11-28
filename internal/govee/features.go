package govee

// Features are what a model plays by itself beyond scenes, decoded from the
// Govee app's packets (docs/research/h6046-ble-protocol.md). Only the H6046 is
// decoded; every other model gets the zero value (scenes, and a whole-device
// color through the LAN API, which every LAN model takes).
type Features struct {
	MusicPresets []MusicPreset `json:"musicPresets"`
	// SegmentColors is how many segments take a static color of their own
	// (SetSegmentColors); 0 = only one color for the whole device.
	SegmentColors int `json:"segmentColors"`
	// DIYStyles are the styles DIY effects animate colors with.
	DIYStyles []DIYStyle `json:"diyStyles"`
}

var features = map[string]Features{
	"H6046": {
		// In the Govee app's order.
		MusicPresets: []MusicPreset{
			{Name: "vivid", Label: "Vivid", ID: 0x05},
			{Name: "rhythm", Label: "Rhythm", ID: 0x03, Style: true},
			{Name: "strike", Label: "Strike", ID: 0x08},
			{Name: "vibrate", Label: "Vibrate", ID: 0x09},
			{Name: "beat", Label: "Beat", ID: 0x49, ColorList: true},
			{Name: "torch", Label: "Torch", ID: 0x50, ColorList: true},
			{Name: "rainbowCircle", Label: "Rainbow Circle", ID: 0x51, ColorList: true},
			{Name: "shiny", Label: "Shiny", ID: 0x52, ColorList: true},
		},
		SegmentColors: 10, // five per bar; see each piece's ColorSegments
		DIYStyles: []DIYStyle{
			{Name: "fade", Label: "Fade", ID: 0x00},
			{Name: "jumping", Label: "Jumping", ID: 0x01},
			{Name: "twinkle", Label: "Twinkle", ID: 0x02},
			{Name: "breathe", Label: "Breathe", ID: 0x05},
			{Name: "chasing", Label: "Chasing", ID: 0x08},
			{Name: "rainbow", Label: "Rainbow", ID: 0x09},
			{Name: "crossing", Label: "Crossing", ID: 0x0a},
			{Name: "snowFlake", Label: "Snow Flake", ID: 0x0b},
			{Name: "aurora", Label: "Aurora", ID: 0x0d},
		},
	},
}

// KnownMusicPreset reports whether name is a music preset of any model.
func KnownMusicPreset(name string) bool {
	for _, f := range features {
		for _, p := range f.MusicPresets {
			if p.Name == name {
				return true
			}
		}
	}
	return false
}

// KnownDIYStyle reports whether name is a DIY style of any model.
func KnownDIYStyle(name string) bool {
	for _, f := range features {
		for _, s := range f.DIYStyles {
			if s.Name == name {
				return true
			}
		}
	}
	return false
}

// The H6022's Bluetooth traffic is encrypted, so its packets can't be read
// from the Govee app; its music modes come from dvdavd/govee-lan-ha (MIT,
// const.py MUSIC_MODES and api.py _music_mode_packets), and its color lists
// were confirmed over the LAN on a real lamp (2026-11-28).
func init() {
	lampMode := func(name, label string, id, flag byte) MusicPreset {
		return MusicPreset{Name: name, Label: label, ID: id, ColorList: true, ListFlag: flag}
	}
	features["H6022"] = Features{
		MusicPresets: []MusicPreset{
			lampMode("hopping", "Hopping", 0x33, 0x19),
			lampMode("rhythm", "Rhythm", 0x38, 0x01),
			lampMode("energic", "Energic", 0x39, 0x01),
			lampMode("spectrum", "Spectrum", 0x54, 0x01),
			lampMode("colorPainting", "Color Painting", 0x55, 0x01),
			lampMode("lightWaves", "Light Waves", 0x63, 0x01),
			lampMode("dandelion", "Dandelion", 0x64, 0x01),
			lampMode("meteorShower", "Meteor Shower", 0x65, 0x00),
		},
	}
}

// FeaturesFor returns what model plays by itself.
func FeaturesFor(model string) Features {
	return features[normalizeModel(model)]
}
