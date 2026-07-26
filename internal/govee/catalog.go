package govee

import "strings"

// Govee LAN never reports a device's segment count or physical geometry, so
// known models are described here. Counts are empirically confirmed; unknown
// models fall back to a single-bar layout at DefaultSegmentCount.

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
