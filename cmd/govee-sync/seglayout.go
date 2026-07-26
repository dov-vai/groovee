package main

import (
	"fmt"
	"strconv"
	"time"

	"github.com/dov-vai/govee-sync/internal/govee"
)

// runSegLayout shows a static frame with a distinct color per segment so you
// can read the physical layout at a glance: confirm the segment count, see
// which end is segment 0, and note the travel direction — all needed to map
// screen regions onto the bars later.
func runSegLayout(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: govee-sync seglayout <ip> [count]")
	}
	count := 20
	if len(args) >= 2 {
		n, err := strconv.Atoi(args[1])
		if err != nil || n <= 0 || n > govee.MaxSegments {
			return fmt.Errorf("invalid count %q (1-%d)", args[1], govee.MaxSegments)
		}
		count = n
	}

	c, err := govee.NewLANController(govee.Device{IP: args[0]}, govee.WithSegmentCount(count))
	if err != nil {
		return err
	}
	defer c.Close()
	if err := c.BeginStream(); err != nil {
		return err
	}
	defer c.EndStream()

	// Cycle a small palette of full-brightness, maximally-distinct colors so
	// every neighboring segment is obviously different and easy to count.
	frame := make([]govee.RGB, count)
	for i := range frame {
		frame[i] = boldPalette[i%len(boldPalette)].c
	}
	fmt.Printf("Showing %d bold segments (cycling %d colors, static ~10s).\n",
		count, len(boldPalette))
	fmt.Println("Count the color blocks per bar; note which end/bar is segment 0 (red):")
	for i := range frame {
		fmt.Printf("  segment %2d = %s\n", i, boldPalette[i%len(boldPalette)].name)
	}

	// Re-send periodically so the device stays in streaming mode.
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if err := c.SetSegments(frame); err != nil {
			return err
		}
		time.Sleep(500 * time.Millisecond)
	}
	return nil
}

// boldPalette is a set of full-brightness, high-contrast colors used to make
// adjacent segments easy to tell apart when reading the physical layout.
var boldPalette = []struct {
	name string
	c    govee.RGB
}{
	{"red", govee.RGB{R: 255}},
	{"green", govee.RGB{G: 255}},
	{"blue", govee.RGB{B: 255}},
	{"yellow", govee.RGB{R: 255, G: 255}},
	{"magenta", govee.RGB{R: 255, B: 255}},
}
