package main

import (
	"fmt"

	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/govee"
	"github.com/dov-vai/groovee/internal/ipc"
)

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

// devicePieces returns the device's layout and pieces, honoring a layout
// override (nil = none).
func devicePieces(model string, layout *config.LayoutConfig) (govee.Layout, []govee.Piece) {
	if layout == nil {
		return govee.LayoutFor(model, 0), govee.PiecesFor(model, nil)
	}
	l := layout.Layout()
	return l, govee.PiecesFor(model, &l)
}

// Pieces lists the device's pieces for the setup card. layout is the override
// as currently edited in the window, so the card matches what the device will
// do once saved.
func (a *App) Pieces(model string, layout *config.LayoutConfig) []PieceInfo {
	_, pieces := devicePieces(model, layout)
	out := make([]PieceInfo, len(pieces))
	for i, p := range pieces {
		out[i] = PieceInfo{Name: p.Name, CanLie: p.CanLie, Side: string(p.Side), Crop: p.Crop,
			CanSwitch: p.PowerBit != 0, ColorSegments: p.ColorSegments}
	}
	return out
}

// BlinkPiece flashes one piece on the real device so you can tell which
// physical piece it is. If sync is streaming at the same time the two
// interleave, so the blink can look choppy.
func (a *App) BlinkPiece(ip, model string, layout *config.LayoutConfig, piece int) error {
	l, pieces := devicePieces(model, layout)
	if piece < 0 || piece >= len(pieces) {
		return fmt.Errorf("no piece %d", piece)
	}
	var segs []int
	for _, c := range pieces[piece].Columns {
		segs = append(segs, l.Column(c)...)
	}
	// Through the daemon when it drives this device: it blinks inside the
	// running stream, which would otherwise paint straight over the flashes.
	if a.viaDaemon(ip, ipc.Message{Type: ipc.TypeBlink, Segments: segs}) {
		return nil
	}
	return blinkDirect(ip, model, l, segs)
}

// BlinkDevice flashes the whole device, every segment of its layout, so you can
// tell which one it is among several.
func (a *App) BlinkDevice(ip, model string, layout *config.LayoutConfig) error {
	l, _ := devicePieces(model, layout)
	// No segments means the whole device, to the daemon.
	if a.viaDaemon(ip, ipc.Message{Type: ipc.TypeBlink}) {
		return nil
	}
	segs := make([]int, l.Segments)
	for i := range segs {
		segs[i] = i
	}
	return blinkDirect(ip, model, l, segs)
}

// blinkDirect flashes segs on the device itself, for when no daemon is
// streaming to it.
func blinkDirect(ip, model string, l govee.Layout, segs []int) error {
	c, err := govee.NewLANController(govee.Device{IP: ip, Model: model},
		govee.WithListenPort(0), govee.WithLayout(l))
	if err != nil {
		return err
	}
	defer c.Close()
	return govee.BlinkSegments(c, l.Segments, segs)
}

// Features says what the model plays by itself beyond scenes, so the Device tab
// shows only what works on it.
func (a *App) Features(model string) govee.Features {
	return govee.FeaturesFor(model)
}
