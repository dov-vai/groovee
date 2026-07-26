package govee

// Bar is one physical piece of a device: a contiguous run of segments within
// the flat frame. For the H6046 each light bar is a Bar of 10 segments.
//
// Segment indices increase in the device's physical order. For the H6046 that
// order is bottom->top, so within a bar index Start is the bottom and
// Start+Count-1 is the top.
type Bar struct {
	Start int // index of the bar's first segment in the frame
	Count int // number of segments in the bar
}

// Layout describes how a device's flat segment frame maps to physical pieces.
// Effects use it to address each bar independently instead of treating the
// device as one continuous strip — which is what causes the uneven split when
// a multi-bar device is driven as a single run.
type Layout struct {
	Segments int   // total segment count (sum of the bars' Count)
	Bars     []Bar // physical pieces, in frame order
}

// Layout returns the physical layout for this controller's device. An explicit
// override set via WithLayout takes precedence over the model's catalog entry.
func (c *LANController) Layout() Layout {
	if c.layout != nil {
		return *c.layout
	}
	return LayoutFor(c.device.Model, c.segments)
}
