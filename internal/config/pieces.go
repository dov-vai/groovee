package config

import "github.com/dov-vai/groovee/internal/govee"

// PieceMask is the per-piece power mask the device config asks for (govee.SetPieces): the
// PowerBit of every piece not switched off. ok is false when the device has no
// pieces that switch on their own.
//
// With every piece switched off the mask would be 0, which the firmware's
// handling of is unknown; that's treated as all on (the GUI doesn't offer it:
// the whole-device power switch is for that).
func (d DeviceConfig) PieceMask() (mask byte, ok bool) {
	pieces := govee.PiecesFor(d.Model, nil)
	if d.Layout != nil {
		l := d.Layout.Layout()
		pieces = govee.PiecesFor(d.Model, &l)
	}
	var all byte
	for i, p := range pieces {
		all |= p.PowerBit
		if i < len(d.Placement) && d.Placement[i].Off {
			continue
		}
		mask |= p.PowerBit
	}
	if all == 0 {
		return 0, false
	}
	if mask == 0 {
		mask = all
	}
	return mask, true
}
