package screen

import "github.com/dov-vai/groovee/internal/govee"

// PlacedPiece is one piece of the device as placed around the screen. Its
// columns already carry any reversal (the layout was built that way), so
// regions here never flip anything.
type PlacedPiece struct {
	Columns []int
	Side    govee.Side
	Lying   bool
}

// Region is a pixel box [X0,X1) x [Y0,Y1) of the captured frame.
type Region struct {
	X0, X1, Y0, Y1 int
}

// middleFrac is how much of an edge counts as "the middle of that edge": a
// piece standing above or below the screen, or lying at a side, samples only
// this centered share of it.
const middleFrac = 1.0 / 3

// DefaultPieces places each column as its own standing piece, column 0 at the
// left edge and the rest at the right: the behavior before placement existed,
// kept for callers that have none (the CLI).
func DefaultPieces(layout govee.Layout) []PlacedPiece {
	pieces := make([]PlacedPiece, layout.Cols())
	for c := range pieces {
		side := govee.SideRight
		if c == 0 {
			side = govee.SideLeft
		}
		pieces[c] = PlacedPiece{Columns: []int{c}, Side: side}
	}
	return pieces
}

// Regions returns the screen region each segment samples, indexed by segment.
// Segments in no piece get the zero Region. edgeFrac sets the depth of the
// band sampled at every side.
//
//   - Standing left/right: a vertical band, the piece's length along the height.
//   - Lying above/below: a horizontal band, the length along the width.
//   - Standing above/below: the middle of that band, the piece's columns side by
//     side across it and its rows going up (below) or down (above) into it.
//   - Lying left/right: the middle of that band, the length from the screen
//     edge inward.
func Regions(w, h int, edgeFrac float64, layout govee.Layout, pieces []PlacedPiece) []Region {
	out := make([]Region, layout.Segments)
	d := max(1, int(edgeFrac*float64(w)))
	dh := max(1, int(edgeFrac*float64(h)))
	midX0, midX1 := middle(w)
	midY0, midY1 := middle(h)

	for _, p := range pieces {
		m := len(p.Columns)
		for k, c := range p.Columns {
			col := layout.Column(c)
			n := len(col)
			for z, seg := range col {
				if seg < 0 || seg >= len(out) {
					continue
				}
				var r Region
				switch {
				case !p.Side.Horizontal() && !p.Lying:
					r.X0, r.X1 = 0, d
					if p.Side == govee.SideRight {
						r.X0, r.X1 = w-d, w
					}
					r.Y0, r.Y1 = h*(n-1-z)/n, h*(n-z)/n
				case p.Side.Horizontal() && p.Lying:
					r.X0, r.X1 = w*z/n, w*(z+1)/n
					r.Y0, r.Y1 = 0, dh
					if p.Side == govee.SideBelow {
						r.Y0, r.Y1 = h-dh, h
					}
				case p.Side.Horizontal():
					span := midX1 - midX0
					r.X0, r.X1 = midX0+span*k/m, midX0+span*(k+1)/m
					edge := dh // above: rows run from the band's inner side up
					if p.Side == govee.SideBelow {
						edge = h // below: rows run from the screen's bottom up
					}
					r.Y0, r.Y1 = edge-dh*(z+1)/n, edge-dh*z/n
				default: // lying at a side
					r.X0, r.X1 = d*z/n, d*(z+1)/n
					if p.Side == govee.SideRight {
						r.X0, r.X1 = w-d*(z+1)/n, w-d*z/n
					}
					r.Y0, r.Y1 = midY0, midY1
				}
				out[seg] = clampRegion(r, w, h)
			}
		}
	}
	return out
}

// middle returns the centered middleFrac share of a length.
func middle(length int) (int, int) {
	l := float64(length)
	return int(l * (1 - middleFrac) / 2), int(l * (1 + middleFrac) / 2)
}

// clampRegion keeps a box inside the frame and at least one pixel each way.
func clampRegion(r Region, w, h int) Region {
	r.X0 = min(max(r.X0, 0), w-1)
	r.X1 = min(max(r.X1, r.X0+1), w)
	r.Y0 = min(max(r.Y0, 0), h-1)
	r.Y1 = min(max(r.Y1, r.Y0+1), h)
	return r
}
