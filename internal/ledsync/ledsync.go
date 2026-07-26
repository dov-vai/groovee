// Package ledsync drives a Govee device's segments from a frame Source at a
// fixed frame rate. Audio sync and screen sync are implemented as Sources; the
// Runner here owns the streaming lifecycle (begin/end) and pacing, so a Source
// only has to fill one frame at a time.
package ledsync

import (
	"context"
	"time"

	"github.com/dov-vai/govee-sync/internal/govee"
)

// Source produces animation frames for a device. Screen sync and audio sync
// are Sources.
//
// Render fills dst (len == layout.Segments) with the next frame. It's called
// once per tick on the Runner's goroutine and must not retain dst. The Layout
// lets a Source address each physical bar independently rather than assuming
// one continuous strip.
type Source interface {
	Render(dst []govee.RGB, layout govee.Layout)
}

// DefaultFPS is used when Options.FPS is non-positive.
const DefaultFPS = 30

// Options tunes the runner for overhead and latency.
type Options struct {
	// FPS is how often the Source is sampled. 0 uses DefaultFPS. For ambient
	// light 30 is plenty; higher just adds capture and packet load.
	FPS int

	// DeltaThreshold skips a device write when no segment's channel moved more
	// than this (0-255). It decouples sampling rate from packet rate: a static
	// screen sends nothing. 0 disables skipping (always send).
	DeltaThreshold int
}

// Run streams frames from src to target until ctx is cancelled.
//
// It enters segment-streaming mode before the first frame and leaves it on
// return, so callers just cancel ctx to stop cleanly. With a DeltaThreshold,
// frames that barely change are computed but not transmitted.
func Run(ctx context.Context, target govee.SyncTarget, src Source, opts Options) error {
	fps := opts.FPS
	if fps <= 0 {
		fps = DefaultFPS
	}
	layout := layoutOf(target)

	if err := target.BeginStream(); err != nil {
		return err
	}
	defer target.EndStream()

	frame := make([]govee.RGB, layout.Segments)
	var sent []govee.RGB // last frame actually transmitted
	ticker := time.NewTicker(time.Second / time.Duration(fps))
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			src.Render(frame, layout)
			if sent != nil && !changed(frame, sent, opts.DeltaThreshold) {
				continue // nothing meaningful changed — save a packet
			}
			if err := target.SetSegments(frame); err != nil {
				return err
			}
			if sent == nil {
				sent = make([]govee.RGB, len(frame))
			}
			copy(sent, frame)
		}
	}
}

// changed reports whether any channel of any segment differs from prev by more
// than threshold. A threshold of 0 means any difference counts.
func changed(cur, prev []govee.RGB, threshold int) bool {
	for i := range cur {
		if absDiff(cur[i].R, prev[i].R) > threshold ||
			absDiff(cur[i].G, prev[i].G) > threshold ||
			absDiff(cur[i].B, prev[i].B) > threshold {
			return true
		}
	}
	return false
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

// layoutOf returns the target's physical layout when it exposes one, or a
// single-bar fallback covering its segment count.
func layoutOf(target govee.SyncTarget) govee.Layout {
	if l, ok := target.(interface{ Layout() govee.Layout }); ok {
		return l.Layout()
	}
	n := target.SegmentCount()
	return govee.Layout{Segments: n, Bars: []govee.Bar{{Start: 0, Count: n}}}
}
