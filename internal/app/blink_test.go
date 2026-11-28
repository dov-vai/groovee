package app

import (
	"testing"

	"github.com/dov-vai/groovee/internal/config"
)

// With nothing streaming there's no stream to blink in; the caller blinks the
// device directly instead.
func TestBlinkWithoutAStream(t *testing.T) {
	p := New(config.DefaultDevice("192.0.2.1", "H6046"), nil)
	if p.Blink([]int{0, 1}) {
		t.Error("Blink on a pipeline that isn't streaming reported true")
	}
}
