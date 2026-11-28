package main

import (
	"github.com/dov-vai/groovee/internal/panels"
	"github.com/dov-vai/groovee/internal/scenes"
)

// Scenes returns the built-in scenes Govee offers for model, grouped as in the
// Govee app.
func (a *App) Scenes(model string) ([]scenes.Category, error) {
	dir, err := cacheDir()
	if err != nil {
		return nil, err
	}
	return panels.Scenes(a.ctx, dir, model)
}

// SceneIcon returns a scene icon as a data URL, or "" when it can't be loaded
// (the tab then shows the name alone).
func (a *App) SceneIcon(iconURL string) string {
	dir, err := cacheDir()
	if err != nil {
		return ""
	}
	return panels.SceneIcon(a.ctx, dir, iconURL)
}
