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
}

func (t *target) SetPower(bool) error             { return nil }
func (t *target) SetBrightness(int) error         { return nil }
func (t *target) SetColor(govee.RGB) error        { return nil }
func (t *target) SetColorTemperature(int) error   { return nil }
func (t *target) Status() (govee.Status, error)   { return govee.Status{}, nil }
func (t *target) Close() error                    { return nil }
func (t *target) SegmentCount() int               { return 4 }
func (t *target) EndStream() error                { return nil }
func (t *target) SetSegments(f []govee.RGB) error { t.mu.Lock(); t.frames++; t.mu.Unlock(); return nil }
func (t *target) BeginStream() error              { t.mu.Lock(); t.begins++; t.mu.Unlock(); return nil }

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
