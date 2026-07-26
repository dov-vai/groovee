package govee

import "fmt"

// Default UDP ports used by the Govee LAN API.
//
// A device listens for scan probes on ScanPort and for control commands on
// ControlPort. Our own socket binds to ListenPort to receive replies.
const (
	ScanPort    = 4001
	ControlPort = 4003
	ListenPort  = 4002
)

// Multicast/broadcast targets a scan probe is sent to. Trying both improves
// compatibility across networks that filter one or the other.
var scanTargets = []string{"239.255.255.250", "255.255.255.255"}

// Device is a single Govee light discovered on the LAN.
type Device struct {
	MAC   string // stable unique id reported by the device
	Model string // Govee SKU, e.g. "H6159"
	IP    string // current LAN address
	Port  int    // control port (defaults to ControlPort)
}

// controlPort returns the port to send commands to, falling back to the
// default when discovery did not report one.
func (d Device) controlPort() int {
	if d.Port > 0 && d.Port <= 65535 {
		return d.Port
	}
	return ControlPort
}

func (d Device) String() string {
	return fmt.Sprintf("%s (%s) @ %s", d.Model, d.MAC, d.IP)
}
