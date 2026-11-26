package govee

import "time"

// blinkStep is how long each on or off frame of a blink lasts: 4 Hz.
var blinkStep = 125 * time.Millisecond

const blinkFrames = 12 // 6 on, 6 off: about 1.5 s

// BlinkSegments flashes segs white on and off for about 1.5 s, everything else
// black, so a person can see which physical piece those segments are. total is
// the frame length. It turns streaming on and off around the flashes.
func BlinkSegments(s SegmentStreamer, total int, segs []int) error {
	if err := s.BeginStream(); err != nil {
		return err
	}
	defer s.EndStream()

	frame := make([]RGB, total)
	for i := range blinkFrames {
		color := RGB{}
		if i%2 == 0 {
			color = RGB{255, 255, 255}
		}
		for _, seg := range segs {
			if seg >= 0 && seg < total {
				frame[seg] = color
			}
		}
		if err := s.SetSegments(frame); err != nil {
			return err
		}
		time.Sleep(blinkStep)
	}
	return nil
}
