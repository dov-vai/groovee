package govee

// DIY effects: a style (or a combo of up to four played in turn) animating a
// list of colors at a speed, sent as a3 lines of
//
//	04 <style | ff for a combo> 00 <speed 0..100> <3n> RGB×n <2m> (<style> 00)×m
//
// (m = 0 for a single style), then 33 05 0a e0 to play it, as the Govee app's
// DIY editor does.

// DIYStyle is one of a model's DIY animation styles.
type DIYStyle struct {
	Name  string `json:"name"`  // config name, e.g. "snowFlake"
	Label string `json:"label"` // as the Govee app shows it
	ID    byte   `json:"-"`
}

// DIYEffect is a DIY effect: one style, or 2-4 for a combo.
type DIYEffect struct {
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
	styles := e.Styles[:min(len(e.Styles), MaxDIYStyles)]
	colors := e.Colors[:min(len(e.Colors), MaxDIYColors)]
	style := byte(0xff) // a combo
	if len(styles) == 1 {
		style = styles[0].ID
	}
	data := []byte{0x04, style, 0x00, byte(min(max(e.Speed, 0), 100)), byte(3 * len(colors))}
	for _, c := range colors {
		data = append(data, c.R, c.G, c.B)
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
	return append(listFrames(diyData(e)), finishFrame([]byte{0x33, 0x05, 0x0a, 0xe0}))
}

// SetDIY plays a DIY effect (see diyFrames).
func (c *LANController) SetDIY(e DIYEffect) error {
	return c.sendFrames(diyFrames(e))
}
