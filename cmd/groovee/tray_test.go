package main

import (
	"slices"
	"testing"

	"github.com/dov-vai/groovee/internal/daemon"
)

var twoDevices = []daemon.DeviceStatus{
	{IP: "10.0.0.2", Name: "TV Light Bars", Model: "H6046", Mode: "video", On: true, Brightness: 80},
	{IP: "10.0.0.3", Name: "Table Lamp 2", Model: "H6076", Mode: "audio", On: false},
}

func TestTooltipListsDevices(t *testing.T) {
	want := "groovee\nTV Light Bars: Video · 80%\nTable Lamp 2: off"
	if got := trayTooltip(twoDevices); got != want {
		t.Fatalf("tooltip = %q, want %q", got, want)
	}
}

func TestTooltipWithoutDevices(t *testing.T) {
	if got := trayTooltip(nil); got != "groovee" {
		t.Fatalf("tooltip = %q", got)
	}
}

func TestDeviceNameFallsBack(t *testing.T) {
	if got := deviceName(daemon.DeviceStatus{IP: "10.0.0.9", Model: "nonsense"}); got != "nonsense" {
		t.Fatalf("model fallback = %q", got)
	}
	if got := deviceName(daemon.DeviceStatus{IP: "10.0.0.9"}); got != "10.0.0.9" {
		t.Fatalf("ip fallback = %q", got)
	}
}

func TestMenuIsFlatForOneDevice(t *testing.T) {
	titles := menuShape(twoDevices[:1])
	if !slices.Contains(titles, "Video sync") {
		t.Fatalf("no Video sync in %v", titles)
	}
	if slices.Contains(titles, "All off") {
		t.Fatalf("All off in a one-device menu: %v", titles)
	}
}

func TestMenuHasSubmenusForTwo(t *testing.T) {
	titles := menuShape(twoDevices)
	for _, want := range []string{"TV Light Bars", "Table Lamp 2", "All off", "All on"} {
		if !slices.Contains(titles, want) {
			t.Fatalf("%q missing from %v", want, titles)
		}
	}
}

func TestMenuWithoutDevices(t *testing.T) {
	if got := menuShape(nil); !slices.Equal(got, []string{"Configure…", "Quit"}) {
		t.Fatalf("menu = %v", got)
	}
}

func TestEmptyUpdatesRebuildOnce(t *testing.T) {
	shape := menuShape(nil)
	if !needsRebuild(false, nil, shape) {
		t.Fatal("first build must happen")
	}
	if needsRebuild(true, shape, menuShape(nil)) {
		t.Fatal("a second empty update must not rebuild")
	}
	if !needsRebuild(true, shape, menuShape(twoDevices)) {
		t.Fatal("a changed shape must rebuild")
	}
}
