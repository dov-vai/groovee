package main

import (
	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/govee"
	"github.com/dov-vai/groovee/internal/ipc"
	"github.com/dov-vai/groovee/internal/panels"
)

// Pieces lists the device's pieces for the setup card. layout is the override
// as currently edited in the window, so the card matches what the device will
// do once saved.
func (a *App) Pieces(model string, layout *config.LayoutConfig) []panels.PieceInfo {
	return panels.Pieces(model, layout)
}

// BlinkPiece flashes one piece on the real device so you can tell which
// physical piece it is. If sync is streaming at the same time the two
// interleave, so the blink can look choppy.
func (a *App) BlinkPiece(ip, model string, layout *config.LayoutConfig, piece int) error {
	segs, err := panels.PieceSegments(model, layout, piece)
	if err != nil {
		return err
	}
	// Through the daemon when it drives this device: it blinks inside the
	// running stream, which would otherwise paint straight over the flashes.
	if a.viaDaemon(ip, ipc.Message{Type: ipc.TypeBlink, Segments: segs}) {
		return nil
	}
	return panels.Blink(ip, model, layout, segs)
}

// BlinkDevice flashes the whole device, every segment of its layout, so you can
// tell which one it is among several.
func (a *App) BlinkDevice(ip, model string, layout *config.LayoutConfig) error {
	// No segments means the whole device, to the daemon.
	if a.viaDaemon(ip, ipc.Message{Type: ipc.TypeBlink}) {
		return nil
	}
	return panels.Blink(ip, model, layout, nil)
}

// Features says what the model plays by itself beyond scenes, so the Device tab
// shows only what works on it.
func (a *App) Features(model string) govee.Features {
	return govee.FeaturesFor(model)
}
