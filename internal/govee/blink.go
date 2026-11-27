package govee

import "time"

// blinkStep is how long each on or off frame of a blink lasts: slow enough to
// read as a few flashes rather than a strobe.
var blinkStep = 300 * time.Millisecond

const blinkFrames = 6 // 3 on, 3 off: about 1.8 s

// BlinkDuration is how long a blink lasts.
const BlinkDuration = blinkFrames * 300 * time.Millisecond

// BlinkPhase says, for a blink started elapsed ago, whether its segments are lit
// now and whether it's over. It's the same rhythm BlinkSegments sends, for
// blinking inside a running stream.
func BlinkPhase(elapsed time.Duration) (lit, over bool) {
	step := BlinkDuration / blinkFrames
	n := int(elapsed / step)
	return n%2 == 0, n >= blinkFrames
}

// BlinkSegments flashes segs white three times over about 1.8 s, everything else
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
