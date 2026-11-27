package govee

import (
	"reflect"
	"testing"
)

// Every catalog model's pieces list each layout column exactly once.
func TestPiecesCoverColumns(t *testing.T) {
	for model := range catalog {
		layout := LayoutFor(model, 0)
		seen := make(map[int]int)
		for _, p := range PiecesFor(model, nil) {
			if !p.Side.Valid() {
				t.Errorf("%s: piece %q has side %q", model, p.Name, p.Side)
			}
			for _, c := range p.Columns {
				seen[c]++
			}
		}
		for c := range layout.Cols() {
			if seen[c] != 1 {
				t.Errorf("%s: column %d is in %d pieces, want 1", model, c, seen[c])
			}
		}
		if len(seen) != layout.Cols() {
			t.Errorf("%s: pieces name %d columns, layout has %d", model, len(seen), layout.Cols())
		}
	}
}

func TestPiecesH6046(t *testing.T) {
	want := []Piece{
		{Name: "Bar 1", Columns: []int{0}, CanLie: true, Side: SideLeft, Crop: [2]float64{47.0 / 162, 83.0 / 162}, PowerBit: 0x01, ColorSegments: []int{0, 1, 2, 3, 4}},
		{Name: "Bar 2", Columns: []int{1}, CanLie: true, Side: SideRight, Crop: [2]float64{86.0 / 162, 122.0 / 162}, PowerBit: 0x10, ColorSegments: []int{5, 6, 7, 8, 9}},
	}
	if got := PiecesFor("h6046", nil); !reflect.DeepEqual(got, want) {
		t.Errorf("H6046 pieces = %+v\nwant %+v", got, want)
	}
}

func TestPiecesLamp(t *testing.T) {
	got := PiecesFor("H6022", nil)
	if len(got) != 1 {
		t.Fatalf("H6022 has %d pieces, want 1", len(got))
	}
	p := got[0]
	if p.Name != "Table Lamp 2" || len(p.Columns) != 12 || p.Columns[11] != 11 ||
		p.CanLie || p.Side != SideBelow || p.Crop != [2]float64{0, 1} {
		t.Errorf("H6022 piece = %+v", p)
	}
}

func TestPiecesOverrideAndUnknown(t *testing.T) {
	override := RunsLayout(30, Run{0, 10}, Run{10, 10}, Run{20, 10})
	got := PiecesFor("H6046", &override)
	sides := []Side{SideLeft, SideRight, SideBelow}
	if len(got) != 3 {
		t.Fatalf("override pieces = %d, want 3", len(got))
	}
	for i, p := range got {
		want := Piece{
			Name:    []string{"Part 1", "Part 2", "Part 3"}[i],
			Columns: []int{i},
			CanLie:  true,
			Side:    sides[i],
		}
		if !reflect.DeepEqual(p, want) {
			t.Errorf("override piece %d = %+v, want %+v", i, p, want)
		}
	}

	unknown := PiecesFor("H0000", nil)
	if len(unknown) != 1 || unknown[0].Name != "Part 1" || !reflect.DeepEqual(unknown[0].Columns, []int{0}) {
		t.Errorf("unknown model pieces = %+v", unknown)
	}
}

func TestReverseColumns(t *testing.T) {
	l := RunsLayout(20, Run{0, 10}, Run{10, 10})
	r := l.ReverseColumns(1)
	want := []int{19, 18, 17, 16, 15, 14, 13, 12, 11, 10}
	if got := r.Column(1); !reflect.DeepEqual(got, want) {
		t.Errorf("reversed column 1 = %v, want %v", got, want)
	}
	if r.At(1, 0) != 19 {
		t.Errorf("reversed At(1,0) = %d, want 19", r.At(1, 0))
	}
	if got := r.Column(0); got[0] != 0 || got[9] != 9 {
		t.Errorf("column 0 changed: %v", got)
	}
	if got := l.Column(1); got[0] != 10 || l.At(1, 0) != 10 {
		t.Errorf("original layout was modified: %v", got)
	}
}
