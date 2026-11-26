package govee

import (
	"bytes"
	"encoding/base64"
)

// Built-in scenes (the Govee app's "Scenes") run on the device itself: it gets
// the scene's animation data once and plays it until told otherwise. Over the
// LAN they travel in the undocumented "ptReal" command, as the same 20-byte
// packets the app sends over Bluetooth:
//
//   - the scene's data (scenceParam from Govee's catalog), split into lines:
//     a3 <line> <19 bytes>, where the first line also carries 01 <line count>
//     and the last line's number is ff;
//   - then 33 05 04 <code lo> <code hi>, naming the scene.
//
// Every packet is padded to 19 bytes and ends in an XOR checksum. References:
// the AlgoClaw/Govee notes (decoded/v1.2) and dvdavd/govee-lan-ha's encoder.

// prefixRule rewrites the start of a scene's data for models whose firmware
// expects a different lead-in than the generic 02.
type prefixRule struct {
	remove, add []byte
}

// genericPrefix is put in front of the data for every model without rules of
// its own; the H6046 takes it.
var genericPrefix = []byte{0x02}

// scenePrefixes holds the models whose data starts differently. The first rule
// whose remove matches wins; none matching falls back to the generic prefix.
var scenePrefixes = map[string][]prefixRule{
	"H6022": {
		{remove: []byte{0x41}, add: []byte{0x58, 0x5a}},
		{remove: []byte{0x00}, add: []byte{0x04}},
	},
}

// sceneFrames encodes a scene as ptReal packets for model. param is the
// decoded scenceParam; a scene without one is just its code packet.
func sceneFrames(model string, code uint16, param []byte) [][]byte {
	var frames [][]byte
	if len(param) > 0 {
		data := append([]byte(nil), genericPrefix...)
		data = append(data, param...)
		for _, r := range scenePrefixes[normalizeModel(model)] {
			if bytes.HasPrefix(param, r.remove) {
				data = append(append([]byte(nil), r.add...), param[len(r.remove):]...)
				break
			}
		}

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
		stream[lastLine] = 0xff
		stream[3] = byte(lines + 1)
		for i := 0; i < len(stream); i += 19 {
			frames = append(frames, finishFrame(stream[i:min(i+19, len(stream))]))
		}
	}
	return append(frames, finishFrame([]byte{0x33, 0x05, 0x04, byte(code), byte(code >> 8)}))
}

// finishFrame pads a packet to 19 bytes and appends its XOR checksum.
func finishFrame(b []byte) []byte {
	f := make([]byte, 20)
	copy(f, b)
	f[19] = xorChecksum(f[:19])
	return f
}

// SetScene starts one of the device's built-in scenes. Streaming is switched
// off first, since a device in segment-streaming mode shows the stream.
func (c *LANController) SetScene(code uint16, param []byte) error {
	if err := c.EndStream(); err != nil {
		return err
	}
	frames := sceneFrames(c.device.Model, code, param)
	command := make([]string, len(frames))
	for i, f := range frames {
		command[i] = base64.StdEncoding.EncodeToString(f)
	}
	return c.send(newCommand("ptReal", map[string][]string{"command": command}))
}
