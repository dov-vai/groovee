package scenes

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// Shaped like Govee's light-effect-libraries reply, trimmed to what matters.
const sample = `{"message":"success","status":200,"data":{"categories":[
 {"categoryName":"Natural","scenes":[
  {"sceneName":"Aurora","iconUrls":[
    "https://d1f2504ijhdyjw.cloudfront.net/img/a-northern_light%403x.png",
    "https://d1f2504ijhdyjw.cloudfront.net/img/b-northern_light_press%403x.png",
    "https://d1f2504ijhdyjw.cloudfront.net/img/c-northern_light_dark%403x.png"],
   "lightEffects":[{"sceneCode":24,"scenceParam":""}]},
  {"sceneName":"Fire","iconUrls":[],"lightEffects":[{"sceneCode":2440,"scenceParam":"AQID"}]},
  {"sceneName":"Broken","iconUrls":[],"lightEffects":[]}
 ]},
 {"categoryName":"Life","scenes":[
  {"sceneName":"Reading","iconUrls":[],"lightEffects":[{"sceneCode":7,"scenceParam":""}]}
 ]}
]}}`

func TestParse(t *testing.T) {
	got, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	want := []Category{
		{Name: "Natural", Scenes: []Scene{
			{
				Name:       "Aurora",
				Code:       24,
				Icon:       "https://d1f2504ijhdyjw.cloudfront.net/img/c-northern_light_dark%403x.png",
				IconActive: "https://d1f2504ijhdyjw.cloudfront.net/img/b-northern_light_press%403x.png",
			},
			{Name: "Fire", Code: 2440, Param: "AQID"},
		}},
		{Name: "Life", Scenes: []Scene{{Name: "Reading", Code: 7}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Parse =\n%+v\nwant\n%+v", got, want)
	}
}

func TestParseRejectsFailureReply(t *testing.T) {
	if _, err := Parse([]byte(`{"message":"bad sku","status":400}`)); err == nil {
		t.Error("a failure reply parsed without error")
	}
}

func TestLoadCaches(t *testing.T) {
	dir := t.TempDir()
	fetches := 0
	fetch := func(context.Context, string) ([]byte, error) {
		fetches++
		return []byte(sample), nil
	}

	if _, err := Load(context.Background(), "h6046", dir, fetch); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(context.Background(), "H6046", dir, fetch); err != nil {
		t.Fatal(err)
	}
	if fetches != 1 {
		t.Errorf("fetched %d times, want 1 (second load from the cache)", fetches)
	}

	// A week later the cache is stale and gets refreshed.
	old := time.Now().Add(-8 * 24 * time.Hour)
	if err := os.Chtimes(filepath.Join(dir, "H6046.json"), old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(context.Background(), "H6046", dir, fetch); err != nil {
		t.Fatal(err)
	}
	if fetches != 2 {
		t.Errorf("fetched %d times after the cache went stale, want 2", fetches)
	}
}

// Offline with an old cache: the old scenes beat none.
func TestLoadFallsBackToStaleCache(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "H6046.json"), []byte(sample), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-30 * 24 * time.Hour)
	os.Chtimes(filepath.Join(dir, "H6046.json"), old, old)

	offline := func(context.Context, string) ([]byte, error) { return nil, errors.New("no network") }
	got, err := Load(context.Background(), "H6046", dir, offline)
	if err != nil || len(got) != 2 {
		t.Errorf("Load offline with a stale cache = %d categories, %v; want the cached 2", len(got), err)
	}

	if _, err := Load(context.Background(), "H6022", dir, offline); err == nil {
		t.Error("Load offline with no cache succeeded, want an error")
	}
}
