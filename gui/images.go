package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/dov-vai/groovee/internal/govee"
)

// Device pictures are Govee's own artwork, so groovee doesn't ship them: the
// catalog holds each model's URL on Govee's image host, and the first time a
// model is shown its picture is downloaded into the user's cache directory.
// After that it loads offline. Any failure just means no picture, and the UI
// falls back to an icon.

const (
	imageTimeout = 5 * time.Second
	maxImageSize = 1 << 20 // Govee's pictures are a few KB; refuse anything odd
)

var pngMagic = []byte("\x89PNG\r\n\x1a\n")

// Product is how one known model is presented. It's a flat list entry rather
// than a map value because Wails doesn't generate TypeScript for map values.
type Product struct {
	Model string `json:"model"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`
}

// Products returns how every known model is presented, so the UI can label
// devices without asking per device. Pictures come separately from
// DeviceImage, which hides the remote URL from the webview.
func (a *App) Products() []Product {
	all := govee.Products()
	out := make([]Product, 0, len(all))
	for model, p := range all {
		out = append(out, Product{Model: model, Name: p.Name, Kind: string(p.Kind)})
	}
	return out
}

// DeviceImage returns a model's picture as a data URL, or "" if the model has
// none or it can't be loaded. A data URL keeps the webview from ever fetching
// Govee's host itself.
func (a *App) DeviceImage(model string) string {
	p, ok := govee.ProductFor(model)
	if !ok || p.Image == "" {
		return ""
	}
	data, err := cachedImage(a.ctx, p.Image, "device-images")
	if err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
}

// cachedImage returns the image at url, from the cache (in subdir of groovee's
// cache directory) when it's there and downloading it into the cache when it
// isn't. The file is named after the
// URL's last path element, which carries Govee's content hash, so a replaced
// picture gets a new file rather than a stale hit.
func cachedImage(ctx context.Context, url, subdir string) ([]byte, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	file := filepath.Join(dir, "groovee", subdir, path.Base(url))

	if data, err := os.ReadFile(file); err == nil && bytes.HasPrefix(data, pngMagic) {
		return data, nil
	}

	data, err := download(ctx, url)
	if err != nil {
		return nil, err
	}
	// A failed write only costs a re-download next time.
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err == nil {
		writeAtomic(file, data)
	}
	return data, nil
}

func download(ctx context.Context, url string) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, imageTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetching %s: %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxImageSize || !bytes.HasPrefix(data, pngMagic) {
		return nil, fmt.Errorf("fetching %s: not a PNG under %d bytes", url, maxImageSize)
	}
	return data, nil
}

// writeAtomic writes via a temp file and rename, so a crash mid-write can't
// leave a truncated picture that later reads would serve.
func writeAtomic(file string, data []byte) {
	tmp, err := os.CreateTemp(filepath.Dir(file), ".img-*.tmp")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name()) // no-op once renamed
	_, werr := tmp.Write(data)
	if cerr := tmp.Close(); werr != nil || cerr != nil {
		return
	}
	os.Rename(tmp.Name(), file)
}
