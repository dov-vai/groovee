package govee

import "fmt"

// Side is where a piece of a device sits relative to the screen.
type Side string

const (
	SideLeft  Side = "left"
	SideAbove Side = "above"
	SideBelow Side = "below"
	SideRight Side = "right"
)

// Valid reports whether s is one of the four sides.
func (s Side) Valid() bool {
	switch s {
	case SideLeft, SideAbove, SideBelow, SideRight:
		return true
	}
	return false
}

// Horizontal reports whether s runs along the screen's width (above or below),
// where a piece that can lie flat does so by default.
func (s Side) Horizontal() bool { return s == SideAbove || s == SideBelow }

// Piece is one physical part of a device that gets placed around the screen:
// each H6046 bar, the whole Table Lamp 2, a strip.
type Piece struct {
	Name    string
	Columns []int      // layout columns that make up this piece
	CanLie  bool       // can lie flat (bars, strips); lamps always stand
	Side    Side       // default placement
	Crop    [2]float64 // horizontal slice of the device picture showing this piece, 0..1; {0,0} = no picture

	// PowerBit is this piece's bit in the device's per-piece power mask
	// (SetPieces), the same bit its effects use to pick it; 0 = it can't be
	// switched on its own.
	PowerBit byte

	// ColorSegments are this piece's segments as the device's static colors
	// number them (Features.SegmentColors), bottom to top.
	ColorSegments []int
}

var wholePicture = [2]float64{0, 1}

// PiecesFor returns a device's pieces. A known model uses its catalog pieces;
// an unknown model, or any layout override, gets one generic piece per column,
// since the catalog's pieces describe the catalog's layout.
func PiecesFor(model string, override *Layout) []Piece {
	if override == nil {
		if p, ok := catalog[normalizeModel(model)]; ok {
			return p.pieces
		}
	}
	layout := LayoutFor(model, 0)
	if override != nil {
		layout = *override
	}
	pieces := make([]Piece, layout.Cols())
	for c := range pieces {
		side := SideBelow
		switch c {
		case 0:
			side = SideLeft
		case 1:
			side = SideRight
		}
		pieces[c] = Piece{Name: fmt.Sprintf("Part %d", c+1), Columns: []int{c}, CanLie: true, Side: side}
	}
	return pieces
}
