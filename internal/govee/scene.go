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
// The H6022's rules are confirmed on a real lamp (2026-11-28): a 41 scene, a
// 00 scene and a code-only one all played as in the Govee app.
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

		frames = lineFrames(data)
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
	return c.sendFrames(sceneFrames(c.device.Model, code, param))
}

// sendFrames plays an effect the device runs by itself: streaming is switched
// off first, since a device in segment-streaming mode shows the stream, then
// the effect's packets go out in one ptReal command.
func (c *LANController) sendFrames(frames [][]byte) error {
	if err := c.EndStream(); err != nil {
		return err
	}
	command := make([]string, len(frames))
	for i, f := range frames {
		command[i] = base64.StdEncoding.EncodeToString(f)
	}
	return c.send(newCommand("ptReal", map[string][]string{"command": command}))
}
