package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/dov-vai/groovee/internal/govee"
	"github.com/dov-vai/groovee/internal/ledsync"
	"github.com/dov-vai/groovee/internal/screen"
)

// runScreen mirrors the monitor edges onto the device's bars. It requests
// screen access through the desktop portal (KDE shows a picker), captures
// downscaled frames, and streams edge colors until interrupted (Ctrl-C).
func runScreen(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: groovee screen <ip> [model]")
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

	fmt.Println("Requesting screen access (approve the share in the KDE dialog)...")
	// No token: the one-shot CLI always picks fresh (the daemon is what
	// remembers a monitor across runs).
	sess, err := screen.Open("")
	if err != nil {
		return err
	}
	defer sess.Close()

	cap, err := screen.NewCapturer(sess.FD, sess.NodeID, 30)
	if err != nil {
		return err
	}
	defer cap.Close()

	layout := c.Layout()
	fmt.Printf("Mirroring monitor edges to a %s (%d segments, %d columns). Ctrl-C to stop.\n",
		model, layout.Segments, layout.Cols())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	src := &screen.EdgeSource{
		Cap:          cap,
		EdgeSettings: screen.EdgeSettings{EdgeFrac: 0.15, Smoothing: 0.5, Saturation: 1.2},
	}
	err = ledsync.Run(ctx, c, src, ledsync.Options{FPS: 30, DeltaThreshold: 4})
	if err == context.Canceled {
		return nil // clean Ctrl-C exit
	}
	return err
}
