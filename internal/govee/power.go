package govee

import "encoding/base64"

// piecesFrame is the packet switching a device's pieces on and off on their
// own (the H6046's two bars): mask has the PowerBit of every piece that should
// be on. A whole-device power cycle switches every piece back on.
func piecesFrame(mask byte) []byte {
	return finishFrame([]byte{0x33, 0x33, mask})
}

// SetPieces switches the device's pieces on and off (see piecesFrame). Unlike
// an effect it doesn't end streaming first: a piece switched off stays dark
// while streaming, so sync carries on on the others.
func (c *LANController) SetPieces(mask byte) error {
	command := []string{base64.StdEncoding.EncodeToString(piecesFrame(mask))}
	return c.send(newCommand("ptReal", map[string][]string{"command": command}))
}
