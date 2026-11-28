package main

import (
	"os"
	"path/filepath"

	"github.com/dov-vai/groovee/internal/panels"
)

// cacheDir is groovee's cache directory, where device pictures and the scene
// catalog are kept.
func cacheDir() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "groovee"), nil
}

// Products returns how every known model is presented, so the UI can label
// devices without asking per device.
func (a *App) Products() []panels.Product {
	return panels.Products()
}

// DeviceImage returns a model's picture as a data URL, or "" if the model has
// none or it can't be loaded.
func (a *App) DeviceImage(model string) string {
	dir, err := cacheDir()
	if err != nil {
		return ""
	}
	return panels.DeviceImage(a.ctx, dir, model)
}
