package govee

// RGB is a 24-bit color. It's used both for a single solid color and, as a
// slice, for per-segment frames pushed during sync.
type RGB struct {
	R, G, B uint8
}

// Controller is the transport-agnostic surface for controlling one device.
// Today the only implementation is LAN (UDP), but keeping callers on this
// interface leaves room for other transports (e.g. BLE) later.
type Controller interface {
	// SetPower turns the device on or off.
	SetPower(on bool) error
	// SetBrightness sets overall brightness in percent (0-100).
	SetBrightness(percent int) error
	// SetColor sets a single solid color for the whole device.
	SetColor(c RGB) error
	// SetColorTemperature sets a tunable-white color temperature in Kelvin.
	SetColorTemperature(kelvin int) error
	// Status queries the device for its current state.
	Status() (Status, error)
	// Close releases any transport resources.
	Close() error
}

// SegmentStreamer is implemented by devices that support independently
// addressable color segments (Govee "DreamView"/razer mode). This is the
// interface the audio- and screen-sync features target: produce a frame of
// SegmentCount colors and push it every tick.
//
// Typical use:
//
//	s.BeginStream()
//	defer s.EndStream()
//	for frame := range frames {   // ~30-60 fps
//		s.SetSegments(frame)
//	}
type SegmentStreamer interface {
	// SegmentCount reports how many independently colored segments the device
	// has. Callers should size each frame to this length.
	SegmentCount() int
	// BeginStream puts the device into segment-streaming mode. Call once before
	// the first SetSegments.
	BeginStream() error
	// SetSegments pushes one frame of per-segment colors. The frame is resized
	// defensively to SegmentCount, so callers need not match it exactly.
	SetSegments(frame []RGB) error
	// EndStream leaves streaming mode. Call once when the sync run stops.
	EndStream() error
}

// SyncTarget is a device the sync engine can drive: full control plus segment
// streaming. LANController satisfies it.
type SyncTarget interface {
	Controller
	SegmentStreamer
}

// Status is a snapshot of a device's current state.
type Status struct {
	PowerOn    bool
	Brightness int // 0-100
	Color      RGB
	ColorTempK int
}
