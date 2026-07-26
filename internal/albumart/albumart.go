// Package albumart provides a live color palette derived from the cover art of
// the currently playing media player. It watches MPRIS over the D-Bus session
// bus, and whenever the track's art changes it extracts the dominant colors and
// exposes them as gradient stops.
package albumart

import (
	"context"
	"image"
	_ "image/gif"  // register decoders used by image.Decode
	_ "image/jpeg" // ...
	_ "image/png"  // ...
	"math"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dov-vai/govee-sync/internal/govee"
	"github.com/dov-vai/govee-sync/internal/palette"
	"github.com/godbus/dbus/v5"
)

const (
	pollInterval = 2 * time.Second
	stopCount    = 4 // colors sampled from the art to form the gradient
)

// fallback is shown until (and whenever) no art is available. It is a soft
// multi-color ramp so silence-before-first-track still looks alive.
var fallback = []govee.RGB{
	{R: 0x10, G: 0xb9, B: 0x81},
	{R: 0x22, G: 0xd3, B: 0xee},
	{R: 0x8b, G: 0x5c, B: 0xf6},
	{R: 0xf4, G: 0x72, B: 0xb6},
}

var httpClient = &http.Client{Timeout: 5 * time.Second}

// Palette is a palette.Palette whose stops follow the current album art. It is
// safe for concurrent use: the effect reads Color while a background goroutine
// refreshes the stops.
type Palette struct {
	mu    sync.RWMutex
	stops []govee.RGB
}

// New starts watching MPRIS and returns a palette that updates until ctx is
// cancelled. If the session bus is unavailable it simply stays on the fallback.
func New(ctx context.Context) *Palette {
	p := &Palette{stops: append([]govee.RGB(nil), fallback...)}
	go p.watch(ctx)
	return p
}

// Color returns the gradient color at position t in [0,1].
func (p *Palette) Color(t float64) govee.RGB {
	p.mu.RLock()
	stops := p.stops
	p.mu.RUnlock()
	return palette.Gradient{Stops: stops}.Color(t)
}

func (p *Palette) set(stops []govee.RGB) {
	if len(stops) == 0 {
		return
	}
	p.mu.Lock()
	p.stops = stops
	p.mu.Unlock()
}

func (p *Palette) watch(ctx context.Context) {
	conn, err := dbus.SessionBus()
	if err != nil {
		return // no session bus: keep the fallback colors
	}

	lastURL := ""
	refresh := func() {
		u := currentArtURL(conn)
		if u == "" || u == lastURL {
			return // nothing playing, or same art we already extracted
		}
		img, err := loadImage(u)
		if err != nil {
			return // unreadable art: keep whatever we had
		}
		lastURL = u
		p.set(extractStops(img, stopCount))
	}

	refresh()
	tick := time.NewTicker(pollInterval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			refresh()
		}
	}
}

// currentArtURL returns the art URL of the active player, preferring one that is
// actually Playing over one that is merely open.
func currentArtURL(conn *dbus.Conn) string {
	firstArt := ""
	for _, name := range listPlayers(conn) {
		obj := conn.Object(name, "/org/mpris/MediaPlayer2")
		art := getArt(obj)
		if art == "" {
			continue
		}
		if getString(obj, "org.mpris.MediaPlayer2.Player.PlaybackStatus") == "Playing" {
			return art
		}
		if firstArt == "" {
			firstArt = art
		}
	}
	return firstArt
}

func listPlayers(conn *dbus.Conn) []string {
	var names []string
	if err := conn.BusObject().Call("org.freedesktop.DBus.ListNames", 0).Store(&names); err != nil {
		return nil
	}
	var players []string
	for _, n := range names {
		if strings.HasPrefix(n, "org.mpris.MediaPlayer2.") {
			players = append(players, n)
		}
	}
	return players
}

func getArt(obj dbus.BusObject) string {
	v, err := obj.GetProperty("org.mpris.MediaPlayer2.Player.Metadata")
	if err != nil {
		return ""
	}
	meta, ok := v.Value().(map[string]dbus.Variant)
	if !ok {
		return ""
	}
	art, ok := meta["mpris:artUrl"]
	if !ok {
		return ""
	}
	s, _ := art.Value().(string)
	return s
}

func getString(obj dbus.BusObject, prop string) string {
	v, err := obj.GetProperty(prop)
	if err != nil {
		return ""
	}
	s, _ := v.Value().(string)
	return s
}

func loadImage(rawURL string) (image.Image, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	switch u.Scheme {
	case "file":
		f, err := os.Open(u.Path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		img, _, err := image.Decode(f)
		return img, err
	case "http", "https":
		resp, err := httpClient.Get(rawURL)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		img, _, err := image.Decode(resp.Body)
		return img, err
	default:
		return nil, os.ErrInvalid
	}
}

// extractStops reduces the image to its n most prominent, colorful stops,
// ordered by hue so the resulting gradient flows smoothly.
func extractStops(img image.Image, n int) []govee.RGB {
	type bucket struct {
		count   int
		r, g, b uint64
	}
	buckets := map[uint16]*bucket{}

	b := img.Bounds()
	stepX := max(1, b.Dx()/64)
	stepY := max(1, b.Dy()/64)
	for y := b.Min.Y; y < b.Max.Y; y += stepY {
		for x := b.Min.X; x < b.Max.X; x += stepX {
			r16, g16, b16, a16 := img.At(x, y).RGBA()
			if a16 < 0x8000 {
				continue // mostly transparent
			}
			r, g, bl := uint8(r16>>8), uint8(g16>>8), uint8(b16>>8)
			key := uint16(r>>4)<<8 | uint16(g>>4)<<4 | uint16(bl>>4)
			bk := buckets[key]
			if bk == nil {
				bk = &bucket{}
				buckets[key] = bk
			}
			bk.count++
			bk.r += uint64(r)
			bk.g += uint64(g)
			bk.b += uint64(bl)
		}
	}

	type scored struct {
		c     govee.RGB
		score float64
	}
	cols := make([]scored, 0, len(buckets))
	for _, bk := range buckets {
		c := govee.RGB{
			R: uint8(bk.r / uint64(bk.count)),
			G: uint8(bk.g / uint64(bk.count)),
			B: uint8(bk.b / uint64(bk.count)),
		}
		cols = append(cols, scored{c, colorScore(c, bk.count)})
	}
	sort.Slice(cols, func(i, j int) bool { return cols[i].score > cols[j].score })

	out := make([]govee.RGB, 0, n)
	for _, s := range cols {
		if len(out) >= n {
			break
		}
		out = append(out, s.c)
	}
	if len(out) == 0 {
		return nil
	}
	sort.Slice(out, func(i, j int) bool { return hue(out[i]) < hue(out[j]) })
	return out
}

// colorScore favors popular, saturated, mid-bright colors and heavily discounts
// near-black or gray buckets so a dark background doesn't dominate the gradient.
func colorScore(c govee.RGB, count int) float64 {
	_, s, v := hsv(c)
	w := (0.2 + 0.8*s) * (0.15 + 0.85*v)
	if v < 0.1 || s < 0.12 {
		w *= 0.2
	}
	return float64(count) * w
}

func hsv(c govee.RGB) (h, s, v float64) {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	mx := math.Max(r, math.Max(g, b))
	mn := math.Min(r, math.Min(g, b))
	v = mx
	d := mx - mn
	if mx > 0 {
		s = d / mx
	}
	if d == 0 {
		return 0, s, v
	}
	switch mx {
	case r:
		h = math.Mod((g-b)/d, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h /= 6
	if h < 0 {
		h++
	}
	return h, s, v
}

func hue(c govee.RGB) float64 {
	h, _, _ := hsv(c)
	return h
}
