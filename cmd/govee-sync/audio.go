package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/dov-vai/govee-sync/internal/audio"
	"github.com/dov-vai/govee-sync/internal/govee"
	"github.com/dov-vai/govee-sync/internal/ledsync"
)

// runAudio drives the bass-bounce effect from system audio. It captures the
// default sink's monitor and streams the effect to the bars until interrupted.
func runAudio(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: govee-sync audio <ip> [model]")
	}
	model := "H6046"
	if len(args) >= 2 {
		model = args[1]
	}

	c, err := govee.NewLANController(govee.Device{IP: args[0], Model: model})
	if err != nil {
		return err
	}
	defer c.Close()

	fmt.Println("Capturing system audio (default sink monitor)...")
	cap, err := audio.Open(audio.Options{})
	if err != nil {
		return err
	}
	defer cap.Close()

	layout := c.Layout()
	fmt.Printf("Bass-bounce on a %s (%d segments, %d bars). Play something. Ctrl-C to stop.\n",
		model, layout.Segments, len(layout.Bars))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	src := &audio.BassBounce{Meter: cap}
	err = ledsync.Run(ctx, c, src, ledsync.Options{FPS: 30, DeltaThreshold: 2})
	if err == context.Canceled {
		return nil
	}
	return err
}
