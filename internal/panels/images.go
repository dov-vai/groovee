package panels

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/dov-vai/groovee/internal/govee"
	"github.com/dov-vai/groovee/internal/scenes"
)

// Device pictures are Govee's own artwork, so groovee doesn't ship them: the
// catalog holds each model's URL on Govee's image host, and the first time a
// model is shown its picture is downloaded into the cache directory. After
// that it loads offline. Any failure just means no picture, and the UI falls
// back to an icon. cacheDir is groovee's cache root.

const (
	imageTimeout = 5 * time.Second
	maxImageSize = 1 << 20 // Govee's pictures are a few KB; refuse anything odd
)

// iconHost is the only host scene icons are fetched from. The catalog supplies
// the URLs, so anything else is refused rather than fetched.
const iconHost = "d1f2504ijhdyjw.cloudfront.net"

var pngMagic = []byte("\x89PNG\r\n\x1a\n")

// Scenes returns the built-in scenes Govee offers for model, grouped as in the
// Govee app. The catalog is cached for a week and still served stale when
// Govee can't be reached.
func Scenes(ctx context.Context, cacheDir, model string) ([]scenes.Category, error) {
	return scenes.Load(ctx, model, filepath.Join(cacheDir, "scenes"), scenes.Fetch)
}

// SceneIcon returns a scene icon as a data URL, or "" when it can't be loaded
// (the tab then shows the name alone).
func SceneIcon(ctx context.Context, cacheDir, iconURL string) string {
	u, err := url.Parse(iconURL)
	if err != nil || u.Scheme != "https" || u.Host != iconHost {
		return ""
	}
	data, err := cachedImage(ctx, cacheDir, iconURL, "scene-icons")
	if err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
}

// DeviceImage returns a model's picture as a data URL, or "" if the model has
// none or it can't be loaded. A data URL keeps the webview from ever fetching
// Govee's host itself.
func DeviceImage(ctx context.Context, cacheDir, model string) string {
	p, ok := govee.ProductFor(model)
	if !ok || p.Image == "" {
		return ""
	}
	data, err := cachedImage(ctx, cacheDir, p.Image, "device-images")
	if err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
}

// cachedImage returns the image at url, from the cache (in subdir of cacheDir)
// when it's there and downloading it into the cache when it isn't. The file is
// named after the URL's last path element, which carries Govee's content hash,
// so a replaced picture gets a new file rather than a stale hit.
func cachedImage(ctx context.Context, cacheDir, url, subdir string) ([]byte, error) {
	file := filepath.Join(cacheDir, subdir, path.Base(url))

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
