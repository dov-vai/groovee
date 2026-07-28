// Package assets holds the embedded artwork. It's a package because go:embed
// only reaches inside its own directory, and both binaries need the icon.
package assets

import _ "embed"

// Icon is the full-colour mark: GUI window icon, desktop entry, GUI header.
//
//go:embed icon.png
var Icon []byte

// TrayIcon is a white 64px silhouette of the mark. The gradient renders washed
// out in the tray — half the icon is partial-alpha and panels composite that
// badly — and one flat colour has nothing left to get wrong.
//
//go:embed tray.png
var TrayIcon []byte
