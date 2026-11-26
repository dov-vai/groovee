package main

import (
	"flag"
	"fmt"
	"strconv"
	"time"

	"github.com/dov-vai/groovee/internal/govee"
)

// runSegLayout shows a static frame with a distinct color per segment so you
// can read the physical layout at a glance: confirm the segment count, see
// which end is segment 0, and note the travel direction — all needed to map
// screen regions onto the bars later.
//
// -crisp clears the frame's gradient flag, so each segment shows as its own
// block instead of blending into its neighbors; run it both ways to compare.
func runSegLayout(args []string) error {
	fs := flag.NewFlagSet("seglayout", flag.ContinueOnError)
	crisp := fs.Bool("crisp", false, "send discrete segments (gradient flag off)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	args = fs.Args()
	if len(args) < 1 {
		return fmt.Errorf("usage: groovee seglayout [-crisp] <ip> [count]")
	}
	count := 20
	if len(args) >= 2 {
		n, err := strconv.Atoi(args[1])
		if err != nil || n <= 0 || n > govee.MaxSegments {
			return fmt.Errorf("invalid count %q (1-%d)", args[1], govee.MaxSegments)
		}
		count = n
	}

	c, err := govee.NewLANController(govee.Device{IP: args[0]},
		govee.WithSegmentCount(count), govee.WithGradient(!*crisp))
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
	mode := "blended (gradient on)"
	if *crisp {
		mode = "crisp (gradient off)"
	}
	fmt.Printf("Showing %d bold segments, %s (cycling %d colors, static ~10s).\n",
		count, mode, len(boldPalette))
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
