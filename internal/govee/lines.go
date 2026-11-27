package govee

// lineFrames splits an effect's data into the numbered "a3" lines the device
// takes ahead of the command that starts the effect (scenes, music color
// lists, DIY effects):
//
//   - line 0 is a3 00 01 <line count> and the first 15 bytes of data;
//   - each next line is a3 <n> and the next 17 bytes;
//   - the last line is numbered ff instead.
//
// Data that fits in line 0 makes line 0 the last line (a3 ff 01 01 …), the
// form scene encoders use. Every line is padded and checksummed by
// finishFrame.
func lineFrames(data []byte) [][]byte { return splitLines(data, false) }

// listFrames is lineFrames for the effects the Govee app always sends as at
// least two lines (music color lists, DIY effects): data that fits in line 0 is
// still followed by an empty ff line, as captured for a 3-color list.
func listFrames(data []byte) [][]byte { return splitLines(data, true) }

func splitLines(data []byte, twoLines bool) [][]byte {
	stream := []byte{0xa3, 0x00, 0x01, 0x00} // line count patched below
	lines := 0
	lastLine := 1 // index of the current line's number byte
	for _, b := range data {
		if len(stream)%19 == 0 {
			lines++
			stream = append(stream, 0xa3, byte(lines))
			lastLine = len(stream) - 1
		}
		stream = append(stream, b)
	}
	if lines == 0 && twoLines { // all in line 0: close with an empty last line
		lines++
		stream = append(stream, make([]byte, 19-len(stream))...)
		stream = append(stream, 0xa3, byte(lines))
		lastLine = len(stream) - 1
	}
	stream[lastLine] = 0xff
	stream[3] = byte(lines + 1)
	var frames [][]byte
	for i := 0; i < len(stream); i += 19 {
		frames = append(frames, finishFrame(stream[i:min(i+19, len(stream))]))
	}
	return frames
}
