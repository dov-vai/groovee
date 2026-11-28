package panels

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPiecesH6046HasTwoSwitchableBars(t *testing.T) {
	ps := Pieces("H6046", nil)
	if len(ps) != 2 || !ps[0].CanSwitch || !ps[1].CanSwitch {
		t.Fatalf("Pieces(H6046) = %+v, want 2 switchable bars", ps)
	}
}

func TestPieceSegmentsOutOfRange(t *testing.T) {
	if _, err := PieceSegments("H6046", nil, 5); err == nil {
		t.Fatal("PieceSegments(piece 5) = nil error, want one")
	}
}

func TestSceneIconRefusesOtherHosts(t *testing.T) {
	if got := SceneIcon(context.Background(), t.TempDir(), "https://example.com/a.png"); got != "" {
		t.Fatalf("SceneIcon(other host) = %q, want \"\"", got)
	}
}

func TestDeviceImageUnknownModel(t *testing.T) {
	if got := DeviceImage(context.Background(), t.TempDir(), "NOPE"); got != "" {
		t.Fatalf("DeviceImage(unknown) = %q, want \"\"", got)
	}
}

// A picture downloaded once is served from the cache after the host is gone.
func TestCachedImageServesFromCache(t *testing.T) {
	png := append([]byte("\x89PNG\r\n\x1a\n"), 1, 2, 3)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(png) }))
	dir := t.TempDir()
	url := srv.URL + "/abc-pic.png"
	if got, err := cachedImage(context.Background(), dir, url, "device-images"); err != nil || !bytes.Equal(got, png) {
		t.Fatalf("first fetch = %v, %v", got, err)
	}
	srv.Close()
	if got, err := cachedImage(context.Background(), dir, url, "device-images"); err != nil || !bytes.Equal(got, png) {
		t.Fatalf("cached fetch = %v, %v", got, err)
	}
}
