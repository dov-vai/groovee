// Package assets holds the app's artwork, embedded so the binaries stay
// self-contained. It's a package rather than a bare file because go:embed only
// reaches inside its own directory: the tray daemon and the GUI both need the
// icon, so it lives here and both import it.
package assets

import _ "embed"

// Icon is the groovee mark at full size: the GUI's window icon, the installed
// desktop-entry icon, and the image in the GUI header (the frontend imports the
// PNG directly).
//
//go:embed icon.png
var Icon []byte

// TrayIcon is the same mark as a white silhouette, pre-scaled to 64px square.
//
// Two reasons it isn't just Icon. Size: panels draw the tray at ~22px (44 on
// HiDPI) and scale whatever they're handed, so 64px stays sharp on both without
// pushing half a megabyte of pixels through DBus. Colour: the gradient version
// renders washed out in the tray, because the icon is nearly half
// partial-alpha pixels and the panel composites those badly — one flat colour
// has nothing left to get wrong, and monochrome is the tray convention anyway.
// The colours stay in the GUI, which draws Icon directly.
//
//go:embed tray.png
var TrayIcon []byte
