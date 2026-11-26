package govee

import (
	"strings"
	"testing"
)

// Every catalog layout must place each segment of its frame in exactly one
// cell, within what one frame can address.
func TestCatalogLayoutsCoverSegments(t *testing.T) {
	for model, p := range catalog {
		l := p.layout
		if l.Segments <= 0 || l.Segments > MaxSegments {
			t.Errorf("%s: %d segments, want 1-%d", model, l.Segments, MaxSegments)
		}
		seen := make(map[int]bool)
		for c := range l.Cols() {
			for r := range l.Rows() {
				seg := l.At(c, r)
				if seg == noSegment {
					continue
				}
				if seg < 0 || seg >= l.Segments || seen[seg] {
					t.Errorf("%s: cell (%d,%d) = segment %d, out of range or repeated", model, c, r, seg)
				}
				seen[seg] = true
			}
		}
		if len(seen) != l.Segments {
			t.Errorf("%s: grid places %d segments, want %d", model, len(seen), l.Segments)
		}
	}
}

func TestLayoutForKnownAndUnknown(t *testing.T) {
	lamp := LayoutFor(" h6022 ", 0)
	if lamp.Segments != 132 || lamp.Cols() != 12 || lamp.Rows() != 11 || !lamp.Wrap {
		t.Errorf("H6022 layout: %d segments, %d cols x %d rows, wrap %v; want 132, 12x11, wrap",
			lamp.Segments, lamp.Cols(), lamp.Rows(), lamp.Wrap)
	}
	bars := LayoutFor("H6046", 0)
	if bars.Cols() != 2 || bars.Rows() != 10 || bars.At(1, 0) != 10 || bars.At(0, 9) != 9 {
		t.Errorf("H6046 layout: %d cols x %d rows, (1,0)=%d (0,9)=%d; want 2x10, 10, 9",
			bars.Cols(), bars.Rows(), bars.At(1, 0), bars.At(0, 9))
	}
	if n := SegmentCountFor("H6046"); n != 20 {
		t.Errorf("H6046 segments = %d, want 20", n)
	}
	if l := LayoutFor("H0000", 0); l.Segments != DefaultSegmentCount {
		t.Errorf("unknown model segments = %d, want %d", l.Segments, DefaultSegmentCount)
	}
}

// Every catalog model must be presentable: a name, a kind and an image URL on
// Govee's image host.
func TestCatalogProducts(t *testing.T) {
	for model, p := range Products() {
		if p.Name == "" || p.Kind == "" {
			t.Errorf("%s: product %+v is missing a name or kind", model, p)
		}
		if !strings.HasPrefix(p.Image, imageBase) || !strings.HasSuffix(p.Image, ".png") {
			t.Errorf("%s: image %q is not a PNG on %s", model, p.Image, imageBase)
		}
	}
	if p, ok := ProductFor(" h6046 "); !ok || p.Kind != KindLightBars {
		t.Errorf("ProductFor(h6046) = %+v, %v", p, ok)
	}
	if _, ok := ProductFor("H0000"); ok {
		t.Error("unknown model reported as known")
	}
}

func TestRunsLayoutUnevenColumns(t *testing.T) {
	l := RunsLayout(15, Run{Start: 0, Count: 10}, Run{Start: 10, Count: 5})
	if l.Rows() != 10 || l.At(1, 4) != 14 || l.At(1, 5) != noSegment {
		t.Errorf("rows %d, (1,4)=%d, (1,5)=%d; want 10, 14, empty", l.Rows(), l.At(1, 4), l.At(1, 5))
	}
	if col := l.Column(1); len(col) != 5 || col[0] != 10 {
		t.Errorf("column 1 = %v, want 10..14", col)
	}
	if l.At(2, 0) != noSegment || l.Column(5) != nil {
		t.Error("out-of-range cells should be empty")
	}
}

// The zigzag: the bottom row runs right to left, the next left to right.
func TestSerpentineLayout(t *testing.T) {
	l := SerpentineLayout(12, 11, true)
	cells := []struct{ col, row, want int }{
		{11, 0, 0},   // segment 0: bottom right
		{0, 0, 11},   // bottom row ends at the left
		{0, 1, 12},   // second row starts back at the left
		{11, 1, 23},  // and ends at the right
		{11, 2, 24},  // third row starts at the right again
		{0, 10, 131}, // top row runs right to left, ending top left
	}
	for _, c := range cells {
		if got := l.At(c.col, c.row); got != c.want {
			t.Errorf("At(%d,%d) = %d, want %d", c.col, c.row, got, c.want)
		}
	}
	if col := l.Column(0); len(col) != 11 || col[0] != 11 || col[1] != 12 || col[2] != 35 {
		t.Errorf("column 0 = %v, want 11, 12, 35, ...", col)
	}
}
