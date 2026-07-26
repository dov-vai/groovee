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

// DefaultFPS is used when Run is given a non-positive fps.
const DefaultFPS = 30

// Run streams frames from src to target at fps until ctx is cancelled.
//
// It enters segment-streaming mode before the first frame and leaves it on
// return, so callers just cancel ctx to stop cleanly.
func Run(ctx context.Context, target govee.SyncTarget, src Source, fps int) error {
	if fps <= 0 {
		fps = DefaultFPS
	}
	layout := layoutOf(target)

	if err := target.BeginStream(); err != nil {
		return err
	}
	defer target.EndStream()

	frame := make([]govee.RGB, layout.Segments)
	ticker := time.NewTicker(time.Second / time.Duration(fps))
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			src.Render(frame, layout)
			if err := target.SetSegments(frame); err != nil {
				return err
			}
		}
	}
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
