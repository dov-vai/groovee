package govee

// Music mode: the device listens through its own microphone and animates to
// it. One of its presets plays at a time, sent as
//
//	33 05 13 <preset> <sensitivity 0..99> [<style>] <fixed 00|01> [<mask> R G B]
//
// with one frame per color when pieces get colors of their own, or, for the
// presets that cycle a color list, the list as a3 lines (41 <preset> <n>
// RGB×n <flag>) followed by just 33 05 13 <preset> <sensitivity>.

// MusicPreset is one of a model's music modes.
type MusicPreset struct {
	Name  string `json:"name"`  // config name, e.g. "rainbowCircle"
	Label string `json:"label"` // as the Govee app shows it
	ID    byte   `json:"-"`
	// ColorList presets cycle a list of 1-8 colors; the others pick colors
	// themselves, or show a fixed color per piece.
	ColorList bool `json:"colorList"`
	// Style presets take a Dynamic/Soft style byte (Rhythm).
	Style bool `json:"style"`
	// ListFlag is the byte that ends a color list: 00 on the H6046, a
	// per-mode value on the H6022 (from dvdavd/govee-lan-ha's captures).
	ListFlag byte `json:"-"`
}

// PieceColor is a fixed color for the pieces in Mask (their PowerBits).
type PieceColor struct {
	Mask  byte
	Color RGB
}

// MusicEffect is a music preset and its settings.
type MusicEffect struct {
	Preset      MusicPreset
	Sensitivity int  // 0-99
	Soft        bool // Style presets: soft rather than dynamic
	// Fixed colors per piece, for presets without a color list; none = the
	// device picks colors itself ("auto color").
	Fixed  []PieceColor
	Colors []RGB // ColorList presets: 1-8 colors
}

// MaxMusicColors is how many colors a color-list preset takes.
const MaxMusicColors = 8

func musicFrames(e MusicEffect) [][]byte {
	p := e.Preset
	sens := byte(min(max(e.Sensitivity, 0), 99))
	if p.ColorList {
		colors := e.Colors[:min(len(e.Colors), MaxMusicColors)]
		data := []byte{0x41, p.ID, byte(len(colors))}
		for _, c := range colors {
			data = append(data, c.R, c.G, c.B)
		}
		data = append(data, p.ListFlag)
		return append(listFrames(data), finishFrame([]byte{0x33, 0x05, 0x13, p.ID, sens}))
	}

	head := []byte{0x33, 0x05, 0x13, p.ID, sens}
	if p.Style {
		head = append(head, map[bool]byte{false: 0x00, true: 0x01}[e.Soft])
	}
	if len(e.Fixed) == 0 {
		return [][]byte{finishFrame(append(head, 0x00))}
	}
	var frames [][]byte
	for _, f := range e.Fixed {
		frame := append(append([]byte(nil), head...), 0x01, f.Mask, f.Color.R, f.Color.G, f.Color.B)
		frames = append(frames, finishFrame(frame))
	}
	return frames
}

// SetMusic starts a music preset (see musicFrames).
func (c *LANController) SetMusic(e MusicEffect) error {
	return c.sendFrames(musicFrames(e))
}
