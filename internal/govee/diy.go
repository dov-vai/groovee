package govee

// DIY effects: a style (or, where the model takes them, a combo of up to four
// played in turn) animating a list of colors at a speed, sent as a3 lines of
//
//	04 <style | ff for a combo> <variant> <speed 0..100> <3n> RGB×n [combo list]
//
// then 33 05 0a <play> to play it, as the Govee app's DIY editor does. Models
// that take combos (the H6046) end the data with the combo list,
// <2m> (<style> 00)×m, m = 0 for a single style; the others (the H6022) end
// with the colors.

// DIYStyle is one of a model's DIY animation styles.
type DIYStyle struct {
	Name    string `json:"name"`  // config name, e.g. "snowFlake"
	Label   string `json:"label"` // as the Govee app shows it
	ID      byte   `json:"-"`
	Variant byte   `json:"-"` // the byte after the ID; the H6022's styles share IDs
}

// DIYFormat is how a model takes DIY effects.
type DIYFormat struct {
	// Combos: the model plays combos of styles, and its data ends with the
	// combo list.
	Combos bool `json:"combos"`
	Play   byte `json:"-"` // the byte after 33 05 0a that plays the effect
}

// DIYEffect is a DIY effect: one style, or 2-4 for a combo.
type DIYEffect struct {
	Format DIYFormat
	Styles []DIYStyle
	Colors []RGB // 1-8
	Speed  int   // 0-100
}

const (
	// MaxDIYStyles is how many styles a combo plays.
	MaxDIYStyles = 4
	// MaxDIYColors is how many colors a DIY effect takes.
	MaxDIYColors = 8
)

func diyData(e DIYEffect) []byte {
	limit := 1
	if e.Format.Combos {
		limit = MaxDIYStyles
	}
	styles := e.Styles[:min(len(e.Styles), limit)]
	colors := e.Colors[:min(len(e.Colors), MaxDIYColors)]
	style, variant := byte(0xff), byte(0x00) // a combo
	if len(styles) == 1 {
		style, variant = styles[0].ID, styles[0].Variant
	}
	data := []byte{0x04, style, variant, byte(min(max(e.Speed, 0), 100)), byte(3 * len(colors))}
	for _, c := range colors {
		data = append(data, c.R, c.G, c.B)
	}
	if !e.Format.Combos {
		return data
	}
	if len(styles) == 1 {
		return append(data, 0x00)
	}
	data = append(data, byte(2*len(styles)))
	for _, s := range styles {
		data = append(data, s.ID, 0x00)
	}
	return data
}

func diyFrames(e DIYEffect) [][]byte {
	return append(listFrames(diyData(e)), finishFrame([]byte{0x33, 0x05, 0x0a, e.Format.Play}))
}

// SetDIY plays a DIY effect (see diyFrames).
func (c *LANController) SetDIY(e DIYEffect) error {
	return c.sendFrames(diyFrames(e))
}
