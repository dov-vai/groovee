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

// FeaturesFor returns what model plays by itself.
func FeaturesFor(model string) Features {
	return features[normalizeModel(model)]
}
