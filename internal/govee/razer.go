package govee

import "encoding/base64"

// The Govee "razer" (DreamView) protocol streams per-segment color. Frames are
// raw byte packets, XOR-checksummed, base64-encoded, and sent as the "pt"
// field of a razer command. Two frame kinds are used:
//
//   - a mode frame, which turns segment streaming on/off, and
//   - a segment frame, which carries one RGB triple per segment.

// MaxSegments is the most segments a single razer frame can address: the
// segment count is encoded in a single byte.
const MaxSegments = 255

// razerModeFrame builds the packet that enables or disables segment streaming.
func razerModeFrame(on bool) []byte {
	frame := []byte{0xBB, 0x00, 0x01, 0xB1, boolToByte(on)}
	return append(frame, xorChecksum(frame))
}

// razerSegmentFrame builds a packet carrying one color per segment.
//
// Layout: 0xBB, len_hi, len_lo, 0xB0, gradient, N, [R,G,B]*N, checksum
// where len = 2 + N*3 (the gradient flag + segment count + the RGB triples).
//
// With gradient set, the firmware blends between neighboring colors across its
// LEDs; without it, each segment shows its own color as a discrete block (what
// OpenRGB sends by default).
func razerSegmentFrame(colors []RGB, gradient bool) []byte {
	n := len(colors)
	dataLen := 2 + n*3
	frame := make([]byte, 0, 6+n*3+1)
	frame = append(frame,
		0xBB,
		byte(dataLen>>8),
		byte(dataLen),
		0xB0,
		boolToByte(gradient),
		byte(n),
	)
	for _, c := range colors {
		frame = append(frame, c.R, c.G, c.B)
	}
	return append(frame, xorChecksum(frame))
}

// parseStreamState decodes the razer status packet a device may attach to its
// "status" reply: exactly 0xBB 0x00 0x01 0xB2 <0|1> <checksum>, where the
// fifth byte says whether streaming is on. Anything else, including an empty
// string, means the device didn't report streaming support.
func parseStreamState(pt string) StreamState {
	b, err := base64.StdEncoding.DecodeString(pt)
	if err != nil || len(b) != 6 {
		return StreamState{}
	}
	if b[0] != 0xBB || b[1] != 0x00 || b[2] != 0x01 || b[3] != 0xB2 || b[4] > 1 {
		return StreamState{}
	}
	if xorChecksum(b[:5]) != b[5] {
		return StreamState{}
	}
	return StreamState{Supported: true, Active: b[4] == 1}
}

// fitColors resizes a frame to exactly count segments by cycling the samples,
// mirroring how the sync engine's arbitrary-length color list is mapped onto a
// device's fixed segment count. An empty input yields all-black.
func fitColors(colors []RGB, count int) []RGB {
	if count <= 0 {
		return nil
	}
	out := make([]RGB, count)
	if len(colors) == 0 {
		return out // zero value RGB{} is black
	}
	for i := range out {
		out[i] = colors[i%len(colors)]
	}
	return out
}

func xorChecksum(b []byte) byte {
	var c byte
	for _, x := range b {
		c ^= x
	}
	return c
}

func boolToByte(b bool) byte {
	if b {
		return 1
	}
	return 0
}
