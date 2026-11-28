// Package ledsync drives a Govee device's segments from a frame Source at a
// fixed frame rate. Audio sync and screen sync are implemented as Sources; the
// Runner here owns the streaming lifecycle (begin/end) and pacing, so a Source
// only has to fill one frame at a time.
package ledsync

import (
	"context"
	"time"

	"github.com/dov-vai/groovee/internal/govee"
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

// DefaultKeepAlive is used when Options.KeepAlive is non-positive. Govee devices
// leave segment-streaming (DreamView) mode after a stretch with no razer
// packets and revert as if off, so we refresh at least this often even when the
// frame hasn't changed.
const DefaultKeepAlive = time.Second

// Options tunes the runner for overhead and latency.
type Options struct {
	// FPS is how often the Source is sampled. 0 uses DefaultFPS. For ambient
	// light 30 is plenty; higher just adds capture and packet load.
	FPS int

	// DeltaThreshold skips a device write when no segment's channel moved more
	// than this (0-255). It decouples sampling rate from packet rate: a static
	// screen sends nothing. 0 disables skipping (always send).
	DeltaThreshold int

	// KeepAlive bounds how long the device can go without a write while frames
	// are being skipped. On a keepalive refresh we also re-assert streaming
	// mode so the device never silently reverts (and recovers if it did).
	// 0 uses DefaultKeepAlive.
	KeepAlive time.Duration

	// Updates, when set, delivers changes to a running stream (see Update), so
	// settings can change without tearing streaming mode down and back up.
	Updates <-chan Update
}

// State is what a running stream renders: the Source, the layout it renders
// into, and the frame rate. It starts as Run's src, the target's layout and
// Options.FPS.
type State struct {
	Source Source
	Layout govee.Layout
	FPS    int // non-positive uses DefaultFPS
}

// Update changes a running stream's State. It runs on the runner's goroutine,
// between frames — the same goroutine that calls Render — so it may modify the
// Source, or anything only the Source reads, without locking.
type Update func(*State)

// Run streams frames from src to target until ctx is cancelled.
//
// It enters segment-streaming mode before the first frame and leaves it on
// return, so callers just cancel ctx to stop cleanly. With a DeltaThreshold,
// frames that barely change are computed but not transmitted.
func Run(ctx context.Context, target govee.SyncTarget, src Source, opts Options) error {
	keepAlive := opts.KeepAlive
	if keepAlive <= 0 {
		keepAlive = DefaultKeepAlive
	}
	st := State{Source: src, Layout: layoutOf(target), FPS: opts.FPS}
	reassert := reasserts(target)

	if err := target.BeginStream(); err != nil {
		return err
	}
	defer target.EndStream()

	frame := make([]govee.RGB, st.Layout.Segments)
	var sent []govee.RGB // last frame actually transmitted
	var lastSend time.Time
	lastBegin := time.Now() // last time streaming mode was asserted
	ticker := time.NewTicker(interval(st.FPS))
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case update := <-opts.Updates: // a nil channel never delivers
			prev := st
			update(&st)
			if st.FPS != prev.FPS {
				ticker.Reset(interval(st.FPS))
			}
			if st.Layout.Segments != len(frame) {
				frame = make([]govee.RGB, st.Layout.Segments)
				sent = nil // nothing comparable was sent; send the next frame
			}
		case now := <-ticker.C:
			st.Source.Render(frame, st.Layout)

			// Re-assert streaming mode on its own clock, changing frames or
			// not: something else can switch it off mid-stream (a blink from
			// the GUI ends with streaming off) and frames alone don't bring
			// it back.
			if reassert && now.Sub(lastBegin) >= keepAlive {
				if err := target.BeginStream(); err != nil {
					return err
				}
				lastBegin = now
			}

			unchanged := sent != nil && !changed(frame, sent, opts.DeltaThreshold)
			if unchanged && now.Sub(lastSend) < keepAlive {
				continue // nothing changed and not yet due for an idle refresh
			}
			if err := target.SetSegments(frame); err != nil {
				return err
			}
			if sent == nil {
				sent = make([]govee.RGB, len(frame))
			}
			copy(sent, frame)
			lastSend = now
		}
	}
}

// Blink returns an update that flashes segments white over whatever the stream
// is showing, so a person can see which physical piece they are, then steps
// aside: the source keeps rendering underneath throughout, so the stream
// carries on as if nothing happened.
func Blink(segments []int) Update {
	return func(st *State) {
		st.Source = &blinkOverlay{under: st.Source, segments: segments, start: time.Now(), now: time.Now}
	}
}

// blinkOverlay is a Source that draws a blink over another one.
type blinkOverlay struct {
	under    Source
	segments []int
	start    time.Time
	now      func() time.Time
}

func (b *blinkOverlay) Render(dst []govee.RGB, layout govee.Layout) {
	b.under.Render(dst, layout)
	lit, over := govee.BlinkPhase(b.now().Sub(b.start))
	if over {
		return
	}
	c := govee.RGB{}
	if lit {
		c = govee.RGB{R: 255, G: 255, B: 255}
	}
	for _, seg := range b.segments {
		if seg >= 0 && seg < len(dst) {
			dst[seg] = c
		}
	}
}

// interval is the time between frames at fps, using DefaultFPS when fps is
// non-positive.
func interval(fps int) time.Duration {
	if fps <= 0 {
		fps = DefaultFPS
	}
	return time.Second / time.Duration(fps)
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

// reasserts reports whether streaming mode may be re-asserted mid-stream: yes
// unless the target says otherwise (govee.LANController.ReassertsStream).
func reasserts(target govee.SyncTarget) bool {
	if r, ok := target.(interface{ ReassertsStream() bool }); ok {
		return r.ReassertsStream()
	}
	return true
}

// layoutOf returns the target's physical layout when it exposes one, or a
// single-column fallback covering its segment count.
func layoutOf(target govee.SyncTarget) govee.Layout {
	if l, ok := target.(interface{ Layout() govee.Layout }); ok {
		return l.Layout()
	}
	return govee.SingleRun(target.SegmentCount())
}
