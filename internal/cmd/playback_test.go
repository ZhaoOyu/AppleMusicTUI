package cmd

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/kuzhienterprises/AppleMusicTUI/internal/apple"
	"github.com/kuzhienterprises/AppleMusicTUI/internal/auth"
)

func TestLyricsQueueKeepsPlaybackAndCatalogueIDsSeparate(t *testing.T) {
	t.Setenv("AMQ_LYRICS", "local")
	dir := t.TempDir()
	t.Setenv("AMQ_LYRICS_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "A - Song.lrc"), []byte("[00:02.00]local words"), 0600); err != nil {
		t.Fatal(err)
	}
	tracks, _, _ := buildTracks([]apple.Song{{ID: "i.library", CatalogID: "101", Name: "Song", Artist: "A"}}, false)
	if len(tracks) != 1 || tracks[0].ID != "i.library" {
		t.Fatal("lost library playback ID")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/catalog/cn/songs/101/lyrics" {
			t.Errorf("incorrect lyric path %q", r.URL.Path)
		}
		w.Write([]byte(`{"data":[{"attributes":{"ttml":"<tt><body><p begin='1' end='2'>catalogue words</p></body></tt>"}}]}`))
	}))
	defer server.Close()
	client := apple.NewClient("test", "", "cn")
	client.LyricsHosts = []string{server.URL}
	doc, err := lyricsQueue(&auth.Session{Client: client})(t.Context(), tracks[0])
	if err != nil || doc == nil || doc.Lines[0].Text != "catalogue words" {
		t.Fatalf("catalogue lookup: %+v, %v", doc, err)
	}
	doc, err = lyricsQueue(nil)(t.Context(), tracks[0])
	if err != nil || doc == nil || doc.Lines[0].Text != "local words" {
		t.Fatalf("local lookup: %+v, %v", doc, err)
	}
}
