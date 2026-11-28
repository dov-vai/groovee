package bridge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/govee"
)

func initTemp(t *testing.T) {
	t.Helper()
	Init(t.TempDir(), t.TempDir())
}

func TestCallBeforeInitIsAnError(t *testing.T) {
	filesDir, cache = "", ""
	if _, err := Call("Devices", "[]"); err == nil {
		t.Fatal("Call before Init = nil error, want one")
	}
}

func TestCallRejectsUnknownAndMalformed(t *testing.T) {
	initTemp(t)
	for _, c := range []struct{ method, args string }{
		{"Nope", "[]"}, {"Identify", "not json"}, {"Identify", "[]"}, {"SetPower", `["1.2.3.4","yes"]`},
	} {
		if _, err := Call(c.method, c.args); err == nil {
			t.Errorf("Call(%q, %q) = nil error, want one", c.method, c.args)
		}
	}
}

// Call's result encoder turns nil slices into [] so a scan that finds nothing
// reaches JS as an array.
func TestCallEncodesEmptyListsAsArrays(t *testing.T) {
	got, err := encodeResult([]govee.Device(nil))
	if err != nil || got != "[]" {
		t.Fatalf("encodeResult(nil devices) = %q, %v; want \"[]\"", got, err)
	}
}

func TestDevicesMissingFileIsEmpty(t *testing.T) {
	initTemp(t)
	if got, err := Call("Devices", "[]"); err != nil || got != "[]" {
		t.Fatalf("Devices() = %q, %v; want \"[]\"", got, err)
	}
}

func TestDevicesRoundTrip(t *testing.T) {
	initTemp(t)
	if _, err := Call("SaveDevices", `[[{"ip":"192.168.1.42","model":"H6022","name":"Lamp","mode":"scene"}]]`); err != nil {
		t.Fatal(err)
	}
	got, _ := Call("Devices", "[]")
	var devs []config.DeviceConfig
	if err := json.Unmarshal([]byte(got), &devs); err != nil || len(devs) != 1 || devs[0].Name != "Lamp" || devs[0].Mode != "scene" {
		t.Fatalf("Devices() = %s, %v", got, err)
	}
}

func TestDevicesCorruptFileIsAnError(t *testing.T) {
	files := t.TempDir()
	Init(files, t.TempDir())
	os.WriteFile(filepath.Join(files, "devices.json"), []byte("{broken"), 0o600)
	if _, err := Call("Devices", "[]"); err == nil {
		t.Fatal("Devices() with a corrupt file = nil error, want one")
	}
}

func TestCallDeviceOnUnreachableFailsFast(t *testing.T) {
	initTemp(t)
	start := time.Now()
	if _, err := Call("DeviceOn", `["192.0.2.1"]`); err == nil {
		t.Fatal("DeviceOn(unreachable) = nil error, want one")
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("DeviceOn(unreachable) took %v, want under 5s", d)
	}
}

// Overlapping status reads share :4002, so they must queue rather than fail to
// bind.
func TestCallConcurrentDeviceOnQueuesOnPort(t *testing.T) {
	initTemp(t)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = Call("DeviceOn", `["192.0.2.1"]`)
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err == nil || strings.Contains(err.Error(), "address already in use") {
			t.Errorf("call %d: err = %v, want a timeout, not a bind error", i, err)
		}
	}
}
