package app

import (
	"context"
	"testing"
	"time"

	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/govee"
	"github.com/dov-vai/groovee/internal/ledsync"
)

// nowhere is a device that accepts everything and shows nothing.
type nowhere struct{}

func (nowhere) SetPower(bool) error           { return nil }
func (nowhere) SetBrightness(int) error       { return nil }
func (nowhere) SetColor(govee.RGB) error      { return nil }
func (nowhere) SetColorTemperature(int) error { return nil }
func (nowhere) Status() (govee.Status, error) { return govee.Status{}, nil }
func (nowhere) Close() error                  { return nil }
func (nowhere) SegmentCount() int             { return 4 }
func (nowhere) BeginStream() error            { return nil }
func (nowhere) SetSegments([]govee.RGB) error { return nil }
func (nowhere) EndStream() error              { return nil }

type blank struct{}

func (blank) Render([]govee.RGB, govee.Layout) {}

func audioConfig() config.Config {
	c := config.Default()
	c.Mode = "audio"
	c.Device.IP = "192.0.2.1"
	return c
}

// A change Apply takes live reaches the running stream, on its render
// goroutine; one that needs a restart is refused and leaves the config alone.
func TestApplyRetunesTheRunningStream(t *testing.T) {
	p := New(audioConfig(), Hooks{})
	tuned := make(chan config.Config, 8)
	tune := func(_ *ledsync.State, cfg config.Config) { tuned <- cfg }

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go p.stream(ctx, nowhere{}, blank{}, ledsync.Options{FPS: 100}, tune)

	// The stream catches up once as it starts.
	select {
	case <-tuned:
	case <-time.After(time.Second):
		t.Fatal("the stream never caught up with the config at start")
	}

	louder := audioConfig()
	louder.Audio.BassBounce.Gain = 3
	if !p.Apply(louder) {
		t.Fatal("Apply refused a gain change, want it taken live")
	}
	select {
	case got := <-tuned:
		if got.Audio.BassBounce.Gain != 3 {
			t.Errorf("stream retuned with gain %v, want 3", got.Audio.BassBounce.Gain)
		}
	case <-time.After(time.Second):
		t.Fatal("the running stream never saw the gain change")
	}

	video := louder
	video.Mode = "video"
	if p.Apply(video) {
		t.Error("Apply took a mode change, want it refused for a restart")
	}
	if got := p.config().Mode; got != "audio" {
		t.Errorf("after a refused change the pipeline holds mode %q, want it unchanged", got)
	}
}
