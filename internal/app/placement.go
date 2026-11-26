package app

import (
	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/govee"
	"github.com/dov-vai/groovee/internal/screen"
)

// Placed is one piece of the device with its placement settled.
type Placed struct {
	Piece    govee.Piece
	Side     govee.Side
	Lying    bool
	Reversed bool
}

// Resolve pairs each piece with its saved placement. A piece without one takes
// its default side, lying flat when it can and the side runs along the screen's
// width. Lying and Reversed only apply to pieces that can lie. Saved entries
// beyond the pieces are ignored.
func Resolve(pieces []govee.Piece, saved []config.Placement) []Placed {
	out := make([]Placed, len(pieces))
	for i, p := range pieces {
		pl := Placed{Piece: p, Side: p.Side, Lying: p.CanLie && p.Side.Horizontal()}
		if i < len(saved) {
			pl.Side = govee.Side(saved[i].Side)
			pl.Lying, pl.Reversed = saved[i].Lying, saved[i].Reversed
		}
		if !p.CanLie {
			pl.Lying, pl.Reversed = false, false
		}
		out[i] = pl
	}
	return out
}

// Arrange works out the layout the device should be driven with and where its
// pieces sit. Reversed pieces have their columns flipped in the layout itself,
// so every effect and video see the same orientation without handling it.
func Arrange(cfg config.Config) (govee.Layout, []screen.PlacedPiece) {
	layout := govee.LayoutFor(cfg.Device.Model, 0)
	var override *govee.Layout
	if cfg.Layout != nil {
		layout = cfg.Layout.Layout()
		override = &layout
	}

	placed := Resolve(govee.PiecesFor(cfg.Device.Model, override), cfg.Device.Placement)
	var reversed []int
	pieces := make([]screen.PlacedPiece, len(placed))
	for i, p := range placed {
		if p.Reversed {
			reversed = append(reversed, p.Piece.Columns...)
		}
		pieces[i] = screen.PlacedPiece{Columns: p.Piece.Columns, Side: p.Side, Lying: p.Lying}
	}
	return layout.ReverseColumns(reversed...), pieces
}
