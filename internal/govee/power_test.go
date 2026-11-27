package govee

import (
	"bytes"
	"testing"
)

// The per-bar power packet, as the Govee app sent it to switch Bar 1 off.
func TestPiecesFrame(t *testing.T) {
	want := finishFrame([]byte{0x33, 0x33, 0x10})
	if got := piecesFrame(0x10); !bytes.Equal(got, want) {
		t.Errorf("piecesFrame(0x10) = % x, want % x", got, want)
	}
}
