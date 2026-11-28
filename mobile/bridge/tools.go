//go:build tools

package bridge

// gomobile bind needs golang.org/x/mobile/bind in the module; this keeps it
// required without linking it into normal builds.
import _ "golang.org/x/mobile/bind"
