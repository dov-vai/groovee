package govee

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"slices"

	"github.com/dov-vai/groovee/internal/mathx"
	"time"
)

// DefaultSegmentCount is used when a caller does not specify one. The Govee
// gaming light bars (H6046) expose a modest number of zones; 10 is a safe
// generic default, overridable with WithSegmentCount.
const DefaultSegmentCount = 10

// LANController controls a single Govee device over the LAN UDP API.
// It implements SyncTarget (Controller + SegmentStreamer). Create one with
// NewLANController and Close it when done.
type LANController struct {
	device     Device
	conn       *net.UDPConn
	addr       *net.UDPAddr
	segments   int
	layout     *Layout // optional explicit override of the model's catalog geometry
	listenPort int     // local UDP port to bind (0 = ephemeral)
	gradient   bool    // ask the firmware to blend between segments
}

// Option configures a LANController at construction time.
type Option func(*LANController)

// WithSegmentCount sets how many segments SetSegments frames should target.
// Govee LAN does not reliably report this, so it's supplied by the caller.
func WithSegmentCount(n int) Option {
	return func(c *LANController) {
		if n > 0 && n <= MaxSegments {
			c.segments = n
		}
	}
}

// WithLayout overrides the model's catalog geometry with an explicit layout.
// It also sets the segment count to the layout's total so frames are sized to
// match. Invalid layouts (no segments) are ignored.
func WithLayout(l Layout) Option {
	return func(c *LANController) {
		if l.Segments <= 0 || l.Segments > MaxSegments {
			return
		}
		lc := l
		c.layout = &lc
		c.segments = l.Segments
	}
}

// WithGradient sets the gradient flag on every segment frame. On (the
// default), the firmware blends neighboring segment colors into each other; off,
// each segment is a discrete block of its own color.
func WithGradient(on bool) Option {
	return func(c *LANController) { c.gradient = on }
}

// WithListenPort sets the local UDP port to bind. The default is ListenPort
// (4002), where the device sends status replies. Pass 0 for an ephemeral port
// when only sending fire-and-forget commands (e.g. a one-off brightness change),
// so it doesn't contend for :4002 with a running daemon.
func WithListenPort(port int) Option {
	return func(c *LANController) {
		if port >= 0 && port <= 65535 {
			c.listenPort = port
		}
	}
}

// NewLANController opens a UDP socket for talking to the given device.
// Call Close when done.
func NewLANController(device Device, opts ...Option) (*LANController, error) {
	if device.IP == "" {
		return nil, fmt.Errorf("device has no IP address")
	}
	ip := net.ParseIP(device.IP)
	if ip == nil {
		return nil, fmt.Errorf("invalid device IP %q", device.IP)
	}
	c := &LANController{
		device:     device,
		addr:       &net.UDPAddr{IP: ip, Port: device.controlPort()},
		segments:   SegmentCountFor(device.Model), // known models auto-configure
		listenPort: ListenPort,
		gradient:   true,
	}
	for _, opt := range opts {
		opt(c) // options (incl. listen port) apply before we bind
	}
	// Bind the listen port so status replies (sent to :4002) reach us.
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: c.listenPort})
	if err != nil {
		return nil, fmt.Errorf("binding UDP port %d: %w", c.listenPort, err)
	}
	c.conn = conn
	return c, nil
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
	return c.send(newCommand("brightness", map[string]int{"value": mathx.Clamp(percent, 0, 100)}))
}

func (c *LANController) SetColor(col RGB) error {
	return c.send(newCommand("colorwc", map[string]any{
		"color":            map[string]uint8{"r": col.R, "g": col.G, "b": col.B},
		"colorTemInKelvin": 0,
	}))
}

func (c *LANController) SetColorTemperature(kelvin int) error {
	// Send the equivalent RGB alongside the Kelvin value, mirroring Govee
	// Desktop: firmware that reads the RGB then renders the correct white.
	col := KelvinToRGB(kelvin)
	return c.send(newCommand("colorwc", map[string]any{
		"color":            map[string]uint8{"r": col.R, "g": col.G, "b": col.B},
		"colorTemInKelvin": kelvin,
	}))
}

// SegmentCount reports the configured number of addressable segments.
func (c *LANController) SegmentCount() int { return c.segments }

// SetSegmentCount changes how many segments SetSegments frames target. Intended
// for setup/diagnostics (e.g. probing a device's resolution); not safe to call
// concurrently with SetSegments. Out-of-range values are ignored.
func (c *LANController) SetSegmentCount(n int) {
	if n > 0 && n <= MaxSegments {
		c.segments = n
	}
}

// BeginStream enables the device's segment-streaming (DreamView/razer) mode.
func (c *LANController) BeginStream() error {
	return c.sendRazer(razerModeFrame(true))
}

// ReassertsStream reports whether the handshake can be re-sent mid-stream
// without showing, to bring back a device something else switched out of
// streaming. The Table Lamp 2 restarts streaming on every handshake, going
// dark for a moment, so it only takes the first.
func (c *LANController) ReassertsStream() bool {
	p, ok := catalog[normalizeModel(c.device.Model)]
	return !ok || !p.beginRestarts
}

// EndStream disables segment-streaming mode.
func (c *LANController) EndStream() error {
	return c.sendRazer(razerModeFrame(false))
}

// SetSegments pushes one frame of per-segment colors. The frame is resized to
// SegmentCount by cycling samples, so callers may pass any length.
//
// A device that takes short frames as rings (the Table Lamp 2) gets one color
// per row instead whenever each row of the frame is a single color, as in
// edge glow and the audio effects: it shows 132 colors a frame late, and a
// color per ring much sooner.
func (c *LANController) SetSegments(frame []RGB) error {
	colors := fitColors(frame, c.segments)
	if rings, ok := ringColors(c.device.Model, colors); ok {
		colors = rings
	}
	return c.sendRazer(razerSegmentFrame(colors, c.gradient))
}

// ringColors returns colors as one color per row, bottom to top, when model
// takes short frames as rings and every row of colors (indexed by segment) is
// a single color.
func ringColors(model string, colors []RGB) ([]RGB, bool) {
	p, ok := catalog[normalizeModel(model)]
	if !ok || !p.ringFrames || len(colors) != p.layout.Segments {
		return nil, false
	}
	l := p.layout
	rings := make([]RGB, l.Rows())
	for r := range rings {
		rings[r] = colors[l.At(0, r)]
		for col := 1; col < l.Cols(); col++ {
			if colors[l.At(col, r)] != rings[r] {
				return nil, false
			}
		}
	}
	return rings, true
}

// sendRazer base64-encodes a razer packet and sends it as a razer command.
func (c *LANController) sendRazer(frame []byte) error {
	pt := base64.StdEncoding.EncodeToString(frame)
	return c.send(newCommand("razer", map[string]string{"pt": pt}))
}

// statusCommands are the LAN status queries to try, in order. Firmware answers
// one or both, so asking only one way can make a reachable device look offline.
// Keep "devStatus" first: its reply can carry color and color temperature,
// where "status" may report only power and brightness.
var statusCommands = []string{"devStatus", "status"}

// statusTimeout is the total budget for a status query, split across the
// commands tried.
const statusTimeout = time.Second

// Status queries the device and waits briefly for its reply.
func (c *LANController) Status() (Status, error) {
	var err error
	per := statusTimeout / time.Duration(len(statusCommands))
	for _, cmd := range statusCommands {
		var st Status
		if st, err = c.queryStatus(cmd, per); err == nil {
			return st, nil
		}
	}
	return Status{}, err
}

// queryStatus sends one status command and waits up to timeout for a reply.
func (c *LANController) queryStatus(cmd string, timeout time.Duration) (Status, error) {
	// Accept either reply kind, whichever was asked: firmware doesn't always
	// answer under the name it was asked by.
	reply, err := c.query(cmd, timeout, "devStatus", "status")
	if err != nil {
		return Status{}, err
	}
	d := reply.Msg.Data
	return Status{
		PowerOn:    d.OnOff != 0,
		Brightness: d.Brightness,
		Color:      RGB{uint8(d.Color.R), uint8(d.Color.G), uint8(d.Color.B)},
		ColorTempK: d.ColorTemInKelvin,
	}, nil
}

// query sends a status-type command and waits up to timeout for a reply from
// the device whose cmd is one of accept, skipping unrelated traffic on the
// shared port.
func (c *LANController) query(cmd string, timeout time.Duration, accept ...string) (statusReply, error) {
	if err := c.send(newCommand(cmd, map[string]any{})); err != nil {
		return statusReply{}, err
	}

	c.conn.SetReadDeadline(time.Now().Add(timeout))
	buf := make([]byte, 4096)
	for {
		n, src, err := c.conn.ReadFromUDP(buf)
		if err != nil {
			return statusReply{}, fmt.Errorf("waiting for %s reply from %s: %w", cmd, c.device.IP, err)
		}
		if src.IP.String() != c.device.IP {
			continue
		}
		var reply statusReply
		if err := json.Unmarshal(buf[:n], &reply); err != nil {
			continue
		}
		if slices.Contains(accept, reply.Msg.Cmd) {
			return reply, nil
		}
	}
}

// StreamState is what a device says about segment streaming.
type StreamState struct {
	Supported bool // the device answered with a valid streaming status packet
	Active    bool // streaming mode is currently on
}

// ProbeStreaming asks the device whether it supports segment streaming. It
// sends "status" and checks the reply for a razer status packet, the way
// OpenRGB detects support for models it doesn't know.
//
// A reply without the packet means Supported is false, not an error: older
// firmware answers "status" without it. Supported proves the device speaks the
// streaming protocol, not how many segments it has.
func (c *LANController) ProbeStreaming() (StreamState, error) {
	reply, err := c.query("status", statusTimeout, "status")
	if err != nil {
		return StreamState{}, err
	}
	return parseStreamState(reply.Msg.Data.Pt), nil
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
