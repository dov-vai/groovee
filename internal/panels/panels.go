// Package panels holds what the device panels show and do beyond the config
// itself: the product list, a device's pieces, and blinking. The desktop window
// and the phone app both use it.
package panels

import (
	"fmt"

	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/govee"
)

// Product is how one known model is presented. It's a flat list entry rather
// than a map value because Wails doesn't generate TypeScript for map values.
type Product struct {
	Model string `json:"model"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`
}

// Products returns how every known model is presented, so the UI can label
// devices without asking per device. Pictures come separately from
// DeviceImage, which hides the remote URL from the webview.
func Products() []Product {
	all := govee.Products()
	out := make([]Product, 0, len(all))
	for model, p := range all {
		out = append(out, Product{Model: model, Name: p.Name, Kind: string(p.Kind)})
	}
	return out
}

// PieceInfo is how the setup card shows one piece of the device.
type PieceInfo struct {
	Name   string     `json:"name"`
	CanLie bool       `json:"canLie"`
	Side   string     `json:"side"` // default side
	Crop   [2]float64 `json:"crop"` // slice of the device picture; {0,0} = no picture
	// CanSwitch: the piece can be switched on and off on its own.
	CanSwitch bool `json:"canSwitch"`
	// ColorSegments are its segments as static colors number them, bottom
	// to top (see govee.Features.SegmentColors).
	ColorSegments []int `json:"colorSegments"`
}

// DevicePieces returns the device's layout and pieces, honoring a layout
// override (nil = none).
func DevicePieces(model string, layout *config.LayoutConfig) (govee.Layout, []govee.Piece) {
	if layout == nil {
		return govee.LayoutFor(model, 0), govee.PiecesFor(model, nil)
	}
	l := layout.Layout()
	return l, govee.PiecesFor(model, &l)
}

// Pieces lists the device's pieces for the setup card. layout is the override
// as currently edited, so the card matches what the device will do once saved.
func Pieces(model string, layout *config.LayoutConfig) []PieceInfo {
	_, pieces := DevicePieces(model, layout)
	out := make([]PieceInfo, len(pieces))
	for i, p := range pieces {
		out[i] = PieceInfo{Name: p.Name, CanLie: p.CanLie, Side: string(p.Side), Crop: p.Crop,
			CanSwitch: p.PowerBit != 0, ColorSegments: p.ColorSegments}
	}
	return out
}

// PieceSegments returns the segments of one piece, for blinking it.
func PieceSegments(model string, layout *config.LayoutConfig, piece int) ([]int, error) {
	l, pieces := DevicePieces(model, layout)
	if piece < 0 || piece >= len(pieces) {
		return nil, fmt.Errorf("no piece %d", piece)
	}
	var segs []int
	for _, c := range pieces[piece].Columns {
		segs = append(segs, l.Column(c)...)
	}
	return segs, nil
}

// Blink flashes segs on the device itself, for when no daemon is streaming to
// it. nil segs means every segment of the layout.
func Blink(ip, model string, layout *config.LayoutConfig, segs []int) error {
	l, _ := DevicePieces(model, layout)
	if segs == nil {
		segs = make([]int, l.Segments)
		for i := range segs {
			segs[i] = i
		}
	}
	c, err := govee.NewLANController(govee.Device{IP: ip, Model: model},
		govee.WithListenPort(0), govee.WithLayout(l))
	if err != nil {
		return err
	}
	defer c.Close()
	return govee.BlinkSegments(c, l.Segments, segs)
}
