package config

import "testing"

func TestPieceMask(t *testing.T) {
	h6046 := func(off ...bool) Config {
		cfg := Default()
		cfg.Device.Model = "H6046"
		for i, o := range off {
			cfg.Device.Placement = append(cfg.Device.Placement, Placement{Side: []string{"left", "right"}[i], Off: o})
		}
		return cfg
	}
	tests := []struct {
		name string
		cfg  Config
		mask byte
		ok   bool
	}{
		{"no placement: both on", h6046(), 0x11, true},
		{"bar 1 off", h6046(true, false), 0x10, true},
		{"bar 2 off", h6046(false, true), 0x01, true},
		{"both off", h6046(true, true), 0x11, true}, // never send 00
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mask, ok := tt.cfg.PieceMask()
			if mask != tt.mask || ok != tt.ok {
				t.Errorf("PieceMask = %#x, %v; want %#x, %v", mask, ok, tt.mask, tt.ok)
			}
		})
	}

	lamp := Default()
	lamp.Device.Model = "H6022"
	if _, ok := lamp.PieceMask(); ok {
		t.Error("H6022 has a piece mask, want none (its pieces can't be switched alone)")
	}
}
