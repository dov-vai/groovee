package bridge

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/dov-vai/groovee/internal/config"
)

const devicesFile = "devices.json"

// loadDevices reads the phone's saved devices. A missing file is no devices; a
// file that can't be read or parsed is an error, so the app never saves an
// empty list over a setup it failed to read.
func loadDevices() ([]config.DeviceConfig, error) {
	dir, _, err := dirs()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, devicesFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var devs []config.DeviceConfig
	if err := json.Unmarshal(data, &devs); err != nil {
		return nil, fmt.Errorf("reading %s: %w", devicesFile, err)
	}
	return devs, nil
}

// saveDevices writes the list atomically (temp file, then rename), so an
// interrupted save leaves the previous file intact.
func saveDevices(devs []config.DeviceConfig) error {
	dir, _, err := dirs()
	if err != nil {
		return err
	}
	if devs == nil {
		devs = []config.DeviceConfig{}
	}
	data, err := json.MarshalIndent(devs, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, devicesFile+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once renamed
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, devicesFile))
}
