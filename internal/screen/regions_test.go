package screen

import (
	"testing"

	"github.com/dov-vai/groovee/internal/govee"
)

// A 160x90 frame with edgeFrac 0.15: side bands 24 px wide, top and bottom
// bands 13 px deep, middle thirds x 53..106 and y 30..60.
const tw, th, tfrac = 160, 90, 0.15

func lampPieces(side govee.Side, lying bool) []PlacedPiece {
	cols := make([]int, 12)
	for c := range cols {
		cols[c] = c
	}
	return []PlacedPiece{{Columns: cols, Side: side, Lying: lying}}
}

// Bars standing at the sides sample exactly what the old default did.
func TestRegionsStandingSidesMatchOldBehavior(t *testing.T) {
	layout := govee.LayoutFor("H6046", 0)
	pieces := []PlacedPiece{
		{Columns: []int{0}, Side: govee.SideLeft},
		{Columns: []int{1}, Side: govee.SideRight},
	}
	r := Regions(tw, th, tfrac, layout, pieces)
	cases := map[int]Region{
		0:  {0, 24, 81, 90},
		9:  {0, 24, 0, 9},
		10: {136, 160, 81, 90},
	}
	for seg, want := range cases {
		if r[seg] != want {
			t.Errorf("segment %d = %+v, want %+v", seg, r[seg], want)
		}
	}
}

func TestRegionsLyingBelow(t *testing.T) {
	r := Regions(tw, th, tfrac, govee.SingleRun(10), []PlacedPiece{{Columns: []int{0}, Side: govee.SideBelow, Lying: true}})
	if want := (Region{0, 16, 77, 90}); r[0] != want {
		t.Errorf("segment 0 = %+v, want %+v", r[0], want)
	}
	if want := (Region{144, 160, 77, 90}); r[9] != want {
		t.Errorf("segment 9 = %+v, want %+v", r[9], want)
	}
}

func TestRegionsStandingBelowLamp(t *testing.T) {
	layout := govee.SerpentineLayout(12, 11, true)
	r := Regions(tw, th, tfrac, layout, lampPieces(govee.SideBelow, false))
	if got := r[layout.At(0, 0)]; got.X0 != 53 || got.Y1 != 90 {
		t.Errorf("column 0 bottom = %+v, want X0 53, Y1 90", got)
	}
	if got := r[layout.At(11, 0)]; got.X1 != 106 {
		t.Errorf("column 11 bottom = %+v, want X1 106", got)
	}
	if got := r[layout.At(5, 10)]; got.Y0 < 77 {
		t.Errorf("top row = %+v, want Y0 >= 77", got)
	}
}

func TestRegionsLyingLeftAndStandingAbove(t *testing.T) {
	r := Regions(tw, th, tfrac, govee.SingleRun(10), []PlacedPiece{{Columns: []int{0}, Side: govee.SideLeft, Lying: true}})
	if got := r[0]; got.X0 != 0 || got.X1 > 24 || got.Y0 != 30 || got.Y1 != 60 {
		t.Errorf("lying left segment 0 = %+v, want x from 0 within 24, y 30..60", got)
	}
	r = Regions(tw, th, tfrac, govee.SingleRun(10), []PlacedPiece{{Columns: []int{0}, Side: govee.SideAbove}})
	if got := r[0]; got.Y1 != 13 {
		t.Errorf("standing above segment 0 = %+v, want Y1 13", got)
	}
}

// However small the frame, every segment gets a real, in-bounds box.
func TestRegionsTinyFrame(t *testing.T) {
	const w, h = 8, 6
	layout := govee.SerpentineLayout(12, 11, true)
	for _, side := range []govee.Side{govee.SideLeft, govee.SideAbove, govee.SideBelow, govee.SideRight} {
		for _, lying := range []bool{false, true} {
			for seg, got := range Regions(w, h, 0.01, layout, lampPieces(side, lying)) {
				if got.X1 <= got.X0 || got.Y1 <= got.Y0 || got.X0 < 0 || got.Y0 < 0 || got.X1 > w || got.Y1 > h {
					t.Errorf("%s lying=%v segment %d = %+v, want a non-empty box inside %dx%d", side, lying, seg, got, w, h)
				}
			}
		}
	}
}

// Without placement, column 0 is the left edge and the rest the right.
func TestDefaultPieces(t *testing.T) {
	p := DefaultPieces(govee.LayoutFor("H6046", 0))
	if len(p) != 2 || p[0].Side != govee.SideLeft || p[1].Side != govee.SideRight || p[1].Columns[0] != 1 {
		t.Errorf("default pieces = %+v", p)
	}
}
