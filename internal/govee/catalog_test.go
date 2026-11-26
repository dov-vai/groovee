package govee

import (
	"strings"
	"testing"
)

// Every catalog entry's bars must tile its segments exactly: in order, no gaps,
// no overlap, and within what one frame can address.
func TestCatalogBarsTileSegments(t *testing.T) {
	for model, p := range catalog {
		if p.segments <= 0 || p.segments > MaxSegments {
			t.Errorf("%s: %d segments, want 1-%d", model, p.segments, MaxSegments)
		}
		next := 0
		for i, b := range p.bars {
			if b.Start != next || b.Count <= 0 {
				t.Errorf("%s: bar %d = %+v, want start %d and count > 0", model, i, b, next)
			}
			next = b.Start + b.Count
		}
		if next != p.segments {
			t.Errorf("%s: bars cover %d segments, want %d", model, next, p.segments)
		}
	}
}

func TestLayoutForKnownAndUnknown(t *testing.T) {
	if l := LayoutFor(" h6022 ", 0); l.Segments != 132 || len(l.Bars) != 1 {
		t.Errorf("H6022 layout = %+v, want one run of 132", l)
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
