package app

import (
	"context"
	"testing"
	"time"

	"github.com/dov-vai/groovee/internal/capture"
	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/govee"
	"github.com/dov-vai/groovee/internal/ledsync"
	"github.com/dov-vai/groovee/internal/screen"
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

func audioConfig() config.DeviceConfig {
	c := config.DefaultDevice("192.0.2.1", "H6046")
	c.Mode = "audio"
	return c
}

// A change Apply takes live reaches the running stream, on its render
// goroutine; one that needs a restart is refused and leaves the config alone.
func TestApplyRetunesTheRunningStream(t *testing.T) {
	p := New(audioConfig(), nil)
	tuned := make(chan config.DeviceConfig, 8)
	tune := func(_ *ledsync.State, cfg config.DeviceConfig) { tuned <- cfg }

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

// fakeScreen is a capture that shows nothing and notes when it is closed.
type fakeScreen struct{ closed chan struct{} }

func (fakeScreen) Latest() *screen.Frame { return nil }
func (f fakeScreen) Close() error        { close(f.closed); return nil }

// fakeRecording is a recording that never hears anything and notes when it is
// closed.
type fakeRecording struct{ closed chan struct{} }

func (fakeRecording) Subscribe() (<-chan []float64, func()) { return make(chan []float64), func() {} }
func (f fakeRecording) Close() error                        { close(f.closed); return nil }

// The pipeline only borrows the screen: once it stops, the capture's last
// lease is gone and the capture closes.
func TestRunVideoReleasesItsScreenLease(t *testing.T) {
	closed := make(chan struct{})
	hub := capture.NewHubWith(func(string, int) (capture.ScreenCapture, string, error) {
		return fakeScreen{closed}, "", nil
	}, nil, nil)
	cfg := config.DefaultDevice("192.0.2.1", "H6046")
	cfg.Mode = "video"
	p := New(cfg, hub)
	_, pieces := Arrange(cfg)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- p.runVideo(ctx, cfg, nowhere{}, pieces) }()

	time.Sleep(100 * time.Millisecond) // let it take its lease and stream
	select {
	case <-closed:
		t.Fatal("the capture closed while the pipeline was still streaming")
	default:
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("runVideo = %v, want nil on a clean cancel", err)
	}
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("the screen capture stayed open after the pipeline stopped")
	}
}

// The audio lease goes back too, including when the pipeline fails after
// taking it.
func TestRunAudioReleasesItsAudioLease(t *testing.T) {
	for _, tt := range []struct {
		name   string
		effect string
		stop   bool // cancel the context rather than expect an error
	}{
		{"clean cancel", "bassBounce", true},
		{"unknown effect", "nope", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			closed := make(chan struct{})
			hub := capture.NewHubWith(nil, func(string) (capture.Recording, error) {
				return fakeRecording{closed}, nil
			}, nil)
			cfg := audioConfig()
			cfg.Audio.Effect = tt.effect
			p := New(cfg, hub)

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- p.runAudio(ctx, cfg, nowhere{}) }()

			if tt.stop {
				time.Sleep(100 * time.Millisecond)
				cancel()
			}
			err := <-done
			if tt.stop && err != nil {
				t.Fatalf("runAudio = %v, want nil on a clean cancel", err)
			}
			if !tt.stop && err == nil {
				t.Fatal("runAudio succeeded, want an error")
			}
			select {
			case <-closed:
			case <-time.After(time.Second):
				t.Fatal("the recording stayed open after the pipeline stopped")
			}
		})
	}
}
