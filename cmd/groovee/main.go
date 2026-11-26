// Command groovee discovers and controls Govee LED devices over the LAN.
package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"text/tabwriter"
	"time"

	"github.com/dov-vai/groovee/internal/govee"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	var err error
	switch os.Args[1] {
	case "discover":
		err = runDiscover()
	case "on", "off":
		err = runPower(os.Args[1] == "on", os.Args[2:])
	case "brightness":
		err = runBrightness(os.Args[2:])
	case "color":
		err = runColor(os.Args[2:])
	case "status":
		err = runStatus(os.Args[2:])
	case "probe":
		err = runProbe(os.Args[2:])
	case "seglayout":
		err = runSegLayout(os.Args[2:])
	case "layouttest":
		err = runLayoutTest(os.Args[2:])
	case "screen":
		err = runScreen(os.Args[2:])
	case "audio":
		err = runAudio(os.Args[2:])
	case "daemon":
		err = runDaemon(os.Args[2:])
	case "-h", "--help", "help":
		usage()
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `groovee — discover and control Govee LAN devices

Usage:
  groovee discover                 Find devices on the LAN
  groovee on <ip>                  Turn a device on
  groovee off <ip>                 Turn a device off
  groovee brightness <ip> <0-100>  Set brightness
  groovee color <ip> <r> <g> <b>   Set RGB color (0-255 each)
  groovee status <ip>              Query current state
  groovee probe <ip>               Ask whether a device supports segment streaming
  groovee seglayout [-crisp] <ip> [count]
                                   Show bold colors per segment to count zones
  groovee layouttest [-sweep] <ip> [model]
                                   Paint the model's layout to check it on the device
  groovee screen <ip> [model]      Mirror monitor edges onto the bars (Wayland)
  groovee audio <ip> [model]       Bass-bounce from system audio
  groovee daemon                   Run the tray daemon (reacts to the config file)

The config window is the separate groovee-gui binary (see gui/README.md),
launched from the daemon's tray.

Tip: enable "LAN Control" for the device in the Govee Home app.
`)
}

func runDiscover() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	fmt.Println("Scanning for Govee devices...")
	devices, err := govee.Discover(ctx)
	if err != nil {
		return err
	}
	if len(devices) == 0 {
		fmt.Println("No devices found. Ensure LAN Control is enabled and you're on the same network.")
		return nil
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, "MODEL\tIP\tMAC")
	for _, d := range devices {
		fmt.Fprintf(w, "%s\t%s\t%s\n", d.Model, d.IP, d.MAC)
	}
	return w.Flush()
}

// controllerFor builds a LAN controller for a device addressed only by IP.
func controllerFor(ip string) (govee.Controller, error) {
	return govee.NewLANController(govee.Device{IP: ip})
}

func runPower(on bool, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: groovee %s <ip>", powerWord(on))
	}
	c, err := controllerFor(args[0])
	if err != nil {
		return err
	}
	defer c.Close()
	return c.SetPower(on)
}

func runBrightness(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: groovee brightness <ip> <0-100>")
	}
	pct, err := strconv.Atoi(args[1])
	if err != nil {
		return fmt.Errorf("invalid brightness %q", args[1])
	}
	c, err := controllerFor(args[0])
	if err != nil {
		return err
	}
	defer c.Close()
	return c.SetBrightness(pct)
}

func runColor(args []string) error {
	if len(args) < 4 {
		return fmt.Errorf("usage: groovee color <ip> <r> <g> <b>")
	}
	rgb := [3]uint8{}
	for i := range 3 {
		v, err := strconv.Atoi(args[i+1])
		if err != nil || v < 0 || v > 255 {
			return fmt.Errorf("invalid color component %q (want 0-255)", args[i+1])
		}
		rgb[i] = uint8(v)
	}
	c, err := controllerFor(args[0])
	if err != nil {
		return err
	}
	defer c.Close()
	return c.SetColor(govee.RGB{R: rgb[0], G: rgb[1], B: rgb[2]})
}

func runStatus(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: groovee status <ip>")
	}
	c, err := controllerFor(args[0])
	if err != nil {
		return err
	}
	defer c.Close()
	s, err := c.Status()
	if err != nil {
		return err
	}
	fmt.Printf("power:      %v\n", s.PowerOn)
	fmt.Printf("brightness: %d%%\n", s.Brightness)
	fmt.Printf("color:      rgb(%d, %d, %d)\n", s.Color.R, s.Color.G, s.Color.B)
	fmt.Printf("color temp: %dK\n", s.ColorTempK)
	return nil
}

// runProbe reports whether a device says it supports segment streaming, which
// is how to check a model groovee has no catalog entry for.
func runProbe(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: groovee probe <ip>")
	}
	c, err := govee.NewLANController(govee.Device{IP: args[0]})
	if err != nil {
		return err
	}
	defer c.Close()
	st, err := c.ProbeStreaming()
	if err != nil {
		return err
	}
	if !st.Supported {
		fmt.Println("streaming: not reported (the device may still support it; older firmware doesn't say)")
		return nil
	}
	fmt.Println("streaming: supported")
	fmt.Printf("active:    %v\n", st.Active)
	return nil
}

func powerWord(on bool) string {
	if on {
		return "on"
	}
	return "off"
}
