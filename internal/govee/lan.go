package govee

import (
	"encoding/json"
	"fmt"
	"net"
	"time"
)

// LANController controls a single Govee device over the LAN UDP API.
// It implements Controller. Create one with NewLANController.
type LANController struct {
	device Device
	conn   *net.UDPConn
	addr   *net.UDPAddr
}

// NewLANController opens a UDP socket for talking to the given device.
// Call Close when done.
func NewLANController(device Device) (*LANController, error) {
	if device.IP == "" {
		return nil, fmt.Errorf("device has no IP address")
	}
	ip := net.ParseIP(device.IP)
	if ip == nil {
		return nil, fmt.Errorf("invalid device IP %q", device.IP)
	}
	// Bind to the listen port so status replies (sent to :4002) reach us.
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: ListenPort})
	if err != nil {
		return nil, fmt.Errorf("binding UDP port %d: %w", ListenPort, err)
	}
	return &LANController{
		device: device,
		conn:   conn,
		addr:   &net.UDPAddr{IP: ip, Port: device.controlPort()},
	}, nil
}

func (c *LANController) send(cmd command) error {
	payload, err := json.Marshal(cmd)
	if err != nil {
		return err
	}
	if _, err := c.conn.WriteToUDP(payload, c.addr); err != nil {
		return fmt.Errorf("sending %q to %s: %w", cmd.Msg.Cmd, c.device.IP, err)
	}
	return nil
}

func (c *LANController) SetPower(on bool) error {
	return c.send(newCommand("turn", map[string]int{"value": boolToInt(on)}))
}

func (c *LANController) SetBrightness(percent int) error {
	return c.send(newCommand("brightness", map[string]int{"value": clamp(percent, 0, 100)}))
}

func (c *LANController) SetColor(r, g, b uint8) error {
	return c.send(newCommand("colorwc", map[string]interface{}{
		"color":            map[string]uint8{"r": r, "g": g, "b": b},
		"colorTemInKelvin": 0,
	}))
}

func (c *LANController) SetColorTemperature(kelvin int) error {
	return c.send(newCommand("colorwc", map[string]interface{}{
		"colorTemInKelvin": kelvin,
	}))
}

// Status queries the device and waits briefly for its reply.
func (c *LANController) Status() (Status, error) {
	if err := c.send(newCommand("devStatus", map[string]interface{}{})); err != nil {
		return Status{}, err
	}

	c.conn.SetReadDeadline(time.Now().Add(time.Second))
	buf := make([]byte, 4096)
	for {
		n, src, err := c.conn.ReadFromUDP(buf)
		if err != nil {
			return Status{}, fmt.Errorf("waiting for status from %s: %w", c.device.IP, err)
		}
		// Ignore unrelated traffic on the shared broadcast port.
		if src.IP.String() != c.device.IP {
			continue
		}
		var reply statusReply
		if err := json.Unmarshal(buf[:n], &reply); err != nil {
			continue
		}
		if reply.Msg.Cmd != "devStatus" && reply.Msg.Cmd != "status" {
			continue
		}
		d := reply.Msg.Data
		return Status{
			PowerOn:    d.OnOff != 0,
			Brightness: d.Brightness,
			Color:      [3]uint8{uint8(d.Color.R), uint8(d.Color.G), uint8(d.Color.B)},
			ColorTempK: d.ColorTemInKelvin,
		}, nil
	}
}

func (c *LANController) Close() error {
	return c.conn.Close()
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
