package app

import (
	"reflect"
	"testing"

	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/govee"
)

func TestResolveDefaults(t *testing.T) {
	bars := Resolve(govee.PiecesFor("H6046", nil), nil)
	if len(bars) != 2 || bars[0].Side != govee.SideLeft || bars[0].Lying ||
		bars[1].Side != govee.SideRight || bars[1].Lying {
		t.Errorf("H6046 defaults = %+v, want left and right standing", bars)
	}
	strip := Resolve(govee.PiecesFor("H612F", nil), nil)
	if len(strip) != 1 || strip[0].Side != govee.SideBelow || !strip[0].Lying {
		t.Errorf("strip default = %+v, want below lying", strip)
	}
}

func TestResolveMismatchedSaved(t *testing.T) {
	pieces := govee.PiecesFor("H6046", nil)

	got := Resolve(pieces, []config.Placement{{Side: "below", Lying: true, Reversed: true}})
	if len(got) != 2 || got[0].Side != govee.SideBelow || !got[0].Lying || !got[0].Reversed ||
		got[1].Side != govee.SideRight || got[1].Lying || got[1].Reversed {
		t.Errorf("one saved entry = %+v, want piece 0 as saved, piece 1 default", got)
	}

	extra := []config.Placement{{Side: "left"}, {Side: "right"}, {Side: "above"}}
	if got := Resolve(pieces, extra); len(got) != 2 {
		t.Errorf("three saved entries for two pieces gave %d results", len(got))
	}
}

func TestResolveCantLie(t *testing.T) {
	got := Resolve(govee.PiecesFor("H6022", nil), []config.Placement{{Side: "left", Lying: true, Reversed: true}})
	if len(got) != 1 || got[0].Side != govee.SideLeft || got[0].Lying || got[0].Reversed {
		t.Errorf("lamp = %+v, want left, standing, not reversed", got)
	}
}

func TestArrangeReverses(t *testing.T) {
	cfg := config.Default()
	cfg.Device.Model = "H6046"
	cfg.Device.Placement = []config.Placement{{Side: "left", Reversed: true}}

	layout, pieces := Arrange(cfg)
	if got, want := layout.Column(0), []int{9, 8, 7, 6, 5, 4, 3, 2, 1, 0}; !reflect.DeepEqual(got, want) {
		t.Errorf("column 0 = %v, want %v", got, want)
	}
	if got := layout.Column(1); got[0] != 10 || got[9] != 19 {
		t.Errorf("column 1 = %v, want 10..19", got)
	}
	if len(pieces) != 2 || pieces[0].Side != govee.SideLeft || pieces[1].Side != govee.SideRight {
		t.Errorf("placed pieces = %+v, want left and right", pieces)
	}
}
