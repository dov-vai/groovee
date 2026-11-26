package main

import (
	"context"
	"flag"
	"fmt"
	"time"

	"github.com/dov-vai/groovee/internal/govee"
)

// runLayoutTest paints a device's catalog layout so you can check it against
// the real thing.
//
// The default pattern fades every column from red at the bottom to blue at the
// top, with a white dot at the bottom of column 0. If the layout is right the
// device shows clean vertical stripes; a wrong one shows a zigzag mess.
//
// -sweep instead lights the segments one at a time in frame order, leaving the
// earlier ones dimly lit, which shows where segment 0 is and which way the
// wiring runs.
func runLayoutTest(args []string) error {
	fs := flag.NewFlagSet("layouttest", flag.ContinueOnError)
	sweep := fs.Bool("sweep", false, "light segments one at a time in frame order")
	if err := fs.Parse(args); err != nil {
		return err
	}
	args = fs.Args()
	if len(args) < 1 {
		return fmt.Errorf("usage: groovee layouttest [-sweep] <ip> [model]")
	}
	ip := args[0]

	model := ""
	if len(args) >= 2 {
		model = args[1]
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		d, err := govee.Identify(ctx, ip)
		cancel()
		if err != nil {
			return fmt.Errorf("%w (pass the model to skip the lookup)", err)
		}
		model = d.Model
	}

	c, err := govee.NewLANController(govee.Device{IP: ip, Model: model}, govee.WithListenPort(0))
	if err != nil {
		return err
	}
	defer c.Close()
	layout := c.Layout()
	fmt.Printf("%s: %d segments, %d columns x %d rows, wrap %v\n",
		model, layout.Segments, layout.Cols(), layout.Rows(), layout.Wrap)

	if err := c.BeginStream(); err != nil {
		return err
	}
	defer c.EndStream()

	if *sweep {
		return sweepSegments(c, layout)
	}
	return showColumns(c, layout)
}

// showColumns holds the red-to-blue column pattern for 15 seconds.
func showColumns(c *govee.LANController, layout govee.Layout) error {
	frame := make([]govee.RGB, layout.Segments)
	for col := range layout.Cols() {
		segs := layout.Column(col)
		for i, seg := range segs {
			t := 0.0
			if len(segs) > 1 {
				t = float64(i) / float64(len(segs)-1)
			}
			frame[seg] = govee.RGB{R: uint8(255 * (1 - t)), B: uint8(255 * t)}
		}
		if col == 0 && len(segs) > 0 {
			frame[segs[0]] = govee.RGB{R: 255, G: 255, B: 255}
		}
	}
	fmt.Println("Each column: red at the bottom fading to blue at the top.")
	fmt.Println("White dot: the bottom of column 0. Holding for 15s.")
	return hold(c, frame, 15*time.Second)
}

// sweepSegments lights each segment in frame order, leaving a dim trail.
func sweepSegments(c *govee.LANController, layout govee.Layout) error {
	step := 120 * time.Millisecond
	fmt.Printf("Lighting segments 0-%d one at a time (%.0fs), then holding the trail for 5s.\n",
		layout.Segments-1, (time.Duration(layout.Segments) * step).Seconds())
	frame := make([]govee.RGB, layout.Segments)
	for seg := range frame {
		if seg > 0 {
			frame[seg-1] = govee.RGB{B: 60} // dim trail of the path so far
		}
		frame[seg] = govee.RGB{R: 255, G: 255, B: 255}
		if err := c.SetSegments(frame); err != nil {
			return err
		}
		time.Sleep(step)
	}
	return hold(c, frame, 5*time.Second)
}

// hold re-sends a frame until d has passed, so the device stays in streaming
// mode.
func hold(c *govee.LANController, frame []govee.RGB, d time.Duration) error {
	for end := time.Now().Add(d); time.Now().Before(end); {
		if err := c.SetSegments(frame); err != nil {
			return err
		}
		time.Sleep(500 * time.Millisecond)
	}
	return nil
}
