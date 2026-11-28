package app

import (
	"reflect"

	"github.com/dov-vai/groovee/internal/config"
)

// change is how a running pipeline takes a new config.
type change int

const (
	// unaffected: nothing the running pipeline uses changed (a session
	// preference, or another mode's settings), so the new config is just adopted.
	unaffected change = iota
	// live: the running stream can be retuned in place, between frames.
	live
	// restart: only a fresh pipeline can apply it.
	restart
)

func (c change) String() string {
	return [...]string{"unaffected", "live", "restart"}[c]
}

// classify says how a pipeline running cur takes next.
//
// Restarts are what this exists to avoid — restarting video reopens the screen
// cast, a visible pause — so they're kept to what really is fixed once a
// pipeline starts: the mode, the device and its geometry, and per mode what it
// opened at the start (the capture's rate, the scene sent). The screen's restore
// token and the audio source are shared by every device, so the daemon restarts
// the affected pipelines itself when they change.
func classify(cur, next config.DeviceConfig) change {
	if cur.Mode != next.Mode ||
		cur.IP != next.IP ||
		cur.Model != next.Model ||
		!reflect.DeepEqual(cur.Layout, next.Layout) {
		return restart
	}

	switch cur.Mode {
	case "video":
		v, w := cur.Video, next.Video
		if v.FPS != w.FPS {
			return restart
		}
		if !reflect.DeepEqual(v, w) || placementChanged(cur, next) {
			return live
		}
	case "audio":
		a, b := cur.Audio, next.Audio
		if !reflect.DeepEqual(a, b) || placementChanged(cur, next) {
			return live
		}
	case "scene", "music", "color", "diy":
		// Sent once, so a change is sent again; placement doesn't matter.
		if !reflect.DeepEqual(cur.DeviceEffect(), next.DeviceEffect()) {
			return restart
		}
	}
	return unaffected
}

func placementChanged(cur, next config.DeviceConfig) bool {
	return !reflect.DeepEqual(cur.Placement, next.Placement)
}
