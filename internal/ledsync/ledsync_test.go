package ledsync

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/dov-vai/groovee/internal/govee"
)

// target records how often streaming mode is asserted.
type target struct {
	mu     sync.Mutex
	begins int
	frames int
	last   []govee.RGB // the last frame sent
}

func (t *target) SetPower(bool) error           { return nil }
func (t *target) SetBrightness(int) error       { return nil }
func (t *target) SetColor(govee.RGB) error      { return nil }
func (t *target) SetColorTemperature(int) error { return nil }
func (t *target) Status() (govee.Status, error) { return govee.Status{}, nil }
func (t *target) Close() error                  { return nil }
func (t *target) SegmentCount() int             { return 4 }
func (t *target) EndStream() error              { return nil }
func (t *target) SetSegments(f []govee.RGB) error {
	t.mu.Lock()
	t.frames++
	t.last = append(t.last[:0], f...)
	t.mu.Unlock()
	return nil
}
func (t *target) BeginStream() error { t.mu.Lock(); t.begins++; t.mu.Unlock(); return nil }

// changing renders a different frame every tick, like moving video or music.
type changing struct{ n uint8 }

func (c *changing) Render(dst []govee.RGB, _ govee.Layout) {
	c.n += 50
	for i := range dst {
		dst[i] = govee.RGB{R: c.n}
	}
}

// Something else (a blink from the GUI) can switch streaming off while frames
// keep changing; the runner must re-assert it at the keep-alive interval even
// though no frame is ever skipped.
func TestRunReassertsStreamingWhileFramesChange(t *testing.T) {
	tg := &target{}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	Run(ctx, tg, &changing{}, Options{FPS: 200, KeepAlive: 20 * time.Millisecond})

	tg.mu.Lock()
	defer tg.mu.Unlock()
	if tg.frames < 10 {
		t.Fatalf("only %d frames sent; the test didn't run long enough to judge", tg.frames)
	}
	if tg.begins < 3 {
		t.Errorf("BeginStream called %d times over %d changing frames, want it re-asserted every keep-alive (>= 3)", tg.begins, tg.frames)
	}
}

// lamp is a target that restarts streaming on every handshake, as the Table
// Lamp 2 does, and says so.
type lamp struct{ target }

func (*lamp) ReassertsStream() bool { return false }

// A target that restarts streaming on a handshake gets only the first, moving
// picture or not: each re-assert would blink it.
func TestRunAssertsOnceWhenTheTargetRestarts(t *testing.T) {
	tg := &lamp{}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	Run(ctx, tg, &changing{}, Options{FPS: 200, KeepAlive: 20 * time.Millisecond})

	tg.mu.Lock()
	defer tg.mu.Unlock()
	if tg.frames < 10 {
		t.Fatalf("only %d frames sent; the test didn't run long enough to judge", tg.frames)
	}
	if tg.begins != 1 {
		t.Errorf("BeginStream called %d times, want only the first", tg.begins)
	}
}

// fixed renders one color and remembers the layout it was last handed. Its
// fields are deliberately unguarded: updates must reach it on the render
// goroutine, which -race checks.
type fixed struct {
	color  govee.RGB
	layout govee.Layout
}

func (f *fixed) Render(dst []govee.RGB, layout govee.Layout) {
	f.layout = layout
	for i := range dst {
		dst[i] = f.color
	}
}

// An update changes what a running stream renders between frames, without
// restarting it: later frames come from the new source, with the new layout.
func TestRunAppliesUpdatesBetweenFrames(t *testing.T) {
	tg := &target{}
	before := &fixed{color: govee.RGB{R: 10}}
	after := &fixed{color: govee.RGB{G: 200}}
	flipped := govee.SingleRun(4).ReverseColumns(0)

	updates := make(chan Update, 1)
	applied := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Run(ctx, tg, before, Options{FPS: 200, Updates: updates}) }()

	updates <- func(s *State) {
		s.Source = after
		s.Layout = flipped
		close(applied)
	}
	<-applied
	time.Sleep(50 * time.Millisecond) // a few frames at 200 fps
	cancel()
	<-done

	tg.mu.Lock()
	defer tg.mu.Unlock()
	if len(tg.last) == 0 || tg.last[0] != after.color {
		t.Errorf("last frame sent = %v, want the new source's %v", tg.last, after.color)
	}
	if got := after.layout.Column(0); len(got) != 4 || got[0] != 3 {
		t.Errorf("new source rendered column %v, want the updated (reversed) layout", got)
	}
	if tg.begins != 1 {
		t.Errorf("BeginStream called %d times, want the stream kept, not restarted", tg.begins)
	}
}

// solid fills every segment with one color.
type solid struct{ c govee.RGB }

func (s solid) Render(dst []govee.RGB, _ govee.Layout) {
	for i := range dst {
		dst[i] = s.c
	}
}

// A blink flashes its segments white over the running source, then steps
// aside, leaving the source's frames as they were.
func TestBlinkOverlay(t *testing.T) {
	red := govee.RGB{R: 255}
	white := govee.RGB{R: 255, G: 255, B: 255}
	var now time.Time
	o := &blinkOverlay{under: solid{red}, segments: []int{1, 2}, start: now, now: func() time.Time { return now }}
	layout := govee.SingleRun(4)
	frame := make([]govee.RGB, 4)

	o.Render(frame, layout)
	if frame[0] != red || frame[1] != white || frame[2] != white || frame[3] != red {
		t.Errorf("start of the blink: %v, want segments 1-2 white over red", frame)
	}

	now = now.Add(govee.BlinkDuration + time.Millisecond)
	o.Render(frame, layout)
	for i, c := range frame {
		if c != red {
			t.Errorf("after the blink, segment %d = %v, want the source's red", i, c)
		}
	}
}
