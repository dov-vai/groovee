package govee

// Controller is the transport-agnostic surface for controlling one device.
// Today the only implementation is LAN (UDP), but keeping callers on this
// interface leaves room for other transports (e.g. BLE) later.
type Controller interface {
	// SetPower turns the device on or off.
	SetPower(on bool) error
	// SetBrightness sets overall brightness in percent (0-100).
	SetBrightness(percent int) error
	// SetColor sets a single solid RGB color for the whole device.
	SetColor(r, g, b uint8) error
	// SetColorTemperature sets a tunable-white color temperature in Kelvin.
	SetColorTemperature(kelvin int) error
	// Status queries the device for its current state.
	Status() (Status, error)
	// Close releases any transport resources.
	Close() error
}

// Status is a snapshot of a device's current state.
type Status struct {
	PowerOn    bool
	Brightness int   // 0-100
	Color      [3]uint8
	ColorTempK int
}
