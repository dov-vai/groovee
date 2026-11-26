package govee

import (
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"
)

// The Forest scene (code 212) and the frames it must produce, from
// govee2mqtt's scene_command test (MIT).
const forestParam = "AyYAAQAKAgH/GQG0CgoCyBQF//8AAP//////AP//lP8AFAGWAAAAACMAAg8FAgH/FAH7AAAB+goEBP8AtP8AR///4/8AAAAAAAAAABoAAAABAgH/BQHIFBQC7hQBAP8AAAAAAAAAAA=="

var forestFrames = []string{
	"a3 00 01 07 02 03 26 00 01 00 0a 02 01 ff 19 01 b4 0a 0a d9",
	"a3 01 02 c8 14 05 ff ff 00 00 ff ff ff ff ff 00 ff ff 94 12",
	"a3 02 ff 00 14 01 96 00 00 00 00 23 00 02 0f 05 02 01 ff 0a",
	"a3 03 14 01 fb 00 00 01 fa 0a 04 04 ff 00 b4 ff 00 47 ff b3",
	"a3 04 ff e3 ff 00 00 00 00 00 00 00 00 1a 00 00 00 01 02 5d",
	"a3 05 01 ff 05 01 c8 14 14 02 ee 14 01 00 ff 00 00 00 00 92",
	"a3 ff 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 5c",
	"33 05 04 d4 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 e6",
}

func frameHex(f []byte) string {
	parts := make([]string, len(f))
	for i, b := range f {
		parts[i] = hex.EncodeToString([]byte{b})
	}
	return strings.Join(parts, " ")
}

func TestSceneFramesForest(t *testing.T) {
	param, _ := base64.StdEncoding.DecodeString(forestParam)
	got := sceneFrames("H6046", 212, param)
	if len(got) != len(forestFrames) {
		t.Fatalf("%d frames, want %d", len(got), len(forestFrames))
	}
	for i, want := range forestFrames {
		if h := frameHex(got[i]); h != want {
			t.Errorf("frame %d:\n got %s\nwant %s", i, h, want)
		}
	}
}

// A scene without animation data is just the code frame.
func TestSceneFramesCodeOnly(t *testing.T) {
	got := sceneFrames("H6046", 0x1234, nil)
	if len(got) != 1 {
		t.Fatalf("%d frames, want 1", len(got))
	}
	if h := frameHex(got[0]); !strings.HasPrefix(h, "33 05 04 34 12 00") || len(got[0]) != 20 {
		t.Errorf("code frame = %s", h)
	}
}

// The H6022 starts its data differently: a param beginning 0x41 has that byte
// replaced by 58 5a, one beginning 0x00 by 04, and no generic 02 is added
// (per the AlgoClaw notes, as implemented in dvdavd/govee-lan-ha).
func TestSceneFramesH6022Prefix(t *testing.T) {
	got := sceneFrames("H6022", 1, []byte{0x41, 0xAA, 0xBB})
	if h := frameHex(got[0][:7]); h != "a3 ff 01 01 58 5a aa" {
		t.Errorf("0x41 param starts %s, want a3 ff 01 01 58 5a aa", h)
	}
	got = sceneFrames("H6022", 1, []byte{0x00, 0xAA})
	if h := frameHex(got[0][:6]); h != "a3 ff 01 01 04 aa" {
		t.Errorf("0x00 param starts %s, want a3 ff 01 01 04 aa", h)
	}
}
