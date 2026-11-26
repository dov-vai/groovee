// Package scenes reads the catalog of built-in scenes Govee offers for a model.
//
// The catalog comes from the same public endpoint the Govee app uses (no
// account needed) and is cached per model, so the scenes stay pickable offline
// once seen. It's Govee's data: groovee fetches it at runtime and never ships it.
package scenes

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Category is one of the app's scene groups ("Natural", "Life", ...).
type Category struct {
	Name   string  `json:"name"`
	Scenes []Scene `json:"scenes"`
}

// Scene is one built-in scene: what to send for it, and its icons.
type Scene struct {
	Name  string `json:"name"`
	Code  uint16 `json:"code"`
	Param string `json:"param"` // base64 animation data; "" for code-only scenes
	// Icon is drawn for a dark background; IconActive marks the scene playing.
	Icon       string `json:"icon"`
	IconActive string `json:"iconActive"`
}

// endpoint is the catalog the Govee app reads; any AppVersion header is
// accepted, and no account is needed.
const endpoint = "https://app2.govee.com/appsku/v1/light-effect-libraries?sku="

// maxAge is how long a cached catalog is used before asking again. Govee only
// adds scenes now and then.
const maxAge = 7 * 24 * time.Hour

// Fetch downloads the raw catalog for model.
func Fetch(ctx context.Context, url string) ([]byte, error) {
	// Govee's server can take well over 10 s to send the 85 KB catalog;
	// it's fetched once a week, so waiting is better than failing.
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("AppVersion", "9999999")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetching scenes: %s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}

// Load returns model's scenes, from the cache in dir while it's fresh, from
// fetch otherwise. When fetching fails, a stale cache still beats nothing.
func Load(ctx context.Context, model, dir string, fetch func(context.Context, string) ([]byte, error)) ([]Category, error) {
	model = strings.ToUpper(strings.TrimSpace(model))
	file := filepath.Join(dir, model+".json")

	cached, cacheErr := os.ReadFile(file)
	if cacheErr == nil {
		if info, err := os.Stat(file); err == nil && time.Since(info.ModTime()) < maxAge {
			if cats, err := Parse(cached); err == nil {
				return cats, nil
			}
		}
	}

	raw, err := fetch(ctx, endpoint+model)
	if err == nil {
		var cats []Category
		if cats, err = Parse(raw); err == nil {
			writeCache(file, raw) // a failed write only costs a fetch next time
			return cats, nil
		}
	}
	if cacheErr == nil {
		if cats, perr := Parse(cached); perr == nil {
			return cats, nil
		}
	}
	return nil, err
}

// reply is the part of Govee's catalog reply groovee uses.
type reply struct {
	Status int `json:"status"`
	Data   struct {
		Categories []struct {
			CategoryName string `json:"categoryName"`
			Scenes       []struct {
				SceneName    string   `json:"sceneName"`
				IconURLs     []string `json:"iconUrls"`
				LightEffects []struct {
					SceneCode   uint16 `json:"sceneCode"`
					ScenceParam string `json:"scenceParam"`
				} `json:"lightEffects"`
			} `json:"scenes"`
		} `json:"categories"`
	} `json:"data"`
}

// Parse reads a catalog reply. Scenes without an effect to send are left out.
func Parse(raw []byte) ([]Category, error) {
	var r reply
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("reading scenes: %w", err)
	}
	if r.Status != http.StatusOK {
		return nil, fmt.Errorf("reading scenes: status %d", r.Status)
	}
	var out []Category
	for _, c := range r.Data.Categories {
		cat := Category{Name: c.CategoryName}
		for _, s := range c.Scenes {
			if len(s.LightEffects) == 0 {
				continue
			}
			e := s.LightEffects[0]
			scene := Scene{Name: s.SceneName, Code: e.SceneCode, Param: e.ScenceParam}
			for _, u := range s.IconURLs {
				switch {
				case strings.Contains(u, "_dark"):
					scene.Icon = u
				case strings.Contains(u, "_press"):
					scene.IconActive = u
				}
			}
			cat.Scenes = append(cat.Scenes, scene)
		}
		if len(cat.Scenes) > 0 {
			out = append(out, cat)
		}
	}
	return out, nil
}

// writeCache stores raw via a temp file and rename, so a reader never sees half
// a catalog.
func writeCache(file string, raw []byte) {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), ".scenes-*.tmp")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name())
	_, werr := tmp.Write(raw)
	if cerr := tmp.Close(); werr != nil || cerr != nil {
		return
	}
	os.Rename(tmp.Name(), file)
}
