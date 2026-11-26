package main

import (
	"encoding/base64"
	"net/url"
	"os"
	"path/filepath"

	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/scenes"
)

// iconHost is the only host scene icons are fetched from. The catalog supplies
// the URLs, so anything else is refused rather than fetched.
const iconHost = "d1f2504ijhdyjw.cloudfront.net"

// Scenes returns the built-in scenes Govee offers for model, grouped as in the
// Govee app. The catalog is cached for a week and still served stale when
// Govee can't be reached.
func (a *App) Scenes(model string) ([]scenes.Category, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	return scenes.Load(a.ctx, model, filepath.Join(dir, "groovee", "scenes"), scenes.Fetch)
}

// SceneIcon returns a scene icon as a data URL, or "" when it can't be loaded
// (the tab then shows the name alone).
func (a *App) SceneIcon(iconURL string) string {
	u, err := url.Parse(iconURL)
	if err != nil || u.Scheme != "https" || u.Host != iconHost {
		return ""
	}
	data, err := cachedImage(a.ctx, iconURL, "scene-icons")
	if err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
}

// ApplyScene switches the lights to a built-in scene right away. It writes only
// the mode and the scene into the saved config, leaving every other setting as
// saved (unsaved edits in the window stay unsaved); the daemon sees the change
// and plays the scene.
func (a *App) ApplyScene(scene config.Scene) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.Mode = "scene"
	cfg.Scene = &scene
	return config.Save(cfg)
}
