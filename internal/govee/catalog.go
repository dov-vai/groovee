package govee

import "strings"

// Govee LAN never reports a device's segment count or physical geometry, so
// known models are described here. Only the H6046 is confirmed on hardware;
// the rest come from OpenRGB's Govee table (RGBController_Govee.cpp), whose
// H6046 entry matched our measurement. Unknown models fall back to a
// single-bar layout at DefaultSegmentCount.

// profile is a known model's segment geometry.
type profile struct {
	segments int
	bars     []Bar
}

var catalog = map[string]profile{
	// H6046 gaming light bar pair: 20 native DreamView segments, 10 per bar,
	// each ordered bottom->top. Segments 0-9 = left bar, 10-19 = right bar.
	"H6046": {
		segments: 20,
		bars:     []Bar{{Start: 0, Count: 10}, {Start: 10, Count: 10}},
	},

	// Table Lamp 2: a 12-wide grid of 11 rows, numbered from the bottom row
	// with each row running opposite to the one below (serpentine). Layout
	// can't describe a grid yet, so it's one run for now: effects that fill
	// bottom to top rise row by row, zigzagging within each row.
	"H6022": linear(132),

	"H612F": linear(12),  // Strip Light S (3m)
	"H6159": linear(1),   // RGB Strip Light: one color zone
	"H619A": linear(20),  // RGBIC LED Strip Lights
	"H70B1": linear(20),  // LED Curtain Lights
	"H607C": linear(174), // Floor Lamp 2
	"H6069": linear(20),  // Mini Panel Lights, 20-panel kit
}

// linear is a single run of n segments.
func linear(n int) profile {
	return profile{segments: n, bars: []Bar{{Start: 0, Count: n}}}
}

func normalizeModel(model string) string {
	return strings.ToUpper(strings.TrimSpace(model))
}

// SegmentCountFor returns a model's native segment count, or
// DefaultSegmentCount if the model is unknown.
func SegmentCountFor(model string) int {
	if p, ok := catalog[normalizeModel(model)]; ok {
		return p.segments
	}
	return DefaultSegmentCount
}

// LayoutFor returns the physical layout for a model. For unknown models it
// returns a single bar spanning `segments` (a safe generic fallback).
func LayoutFor(model string, segments int) Layout {
	if p, ok := catalog[normalizeModel(model)]; ok {
		return Layout{Segments: p.segments, Bars: p.bars}
	}
	if segments <= 0 {
		segments = DefaultSegmentCount
	}
	return Layout{Segments: segments, Bars: []Bar{{Start: 0, Count: segments}}}
}
