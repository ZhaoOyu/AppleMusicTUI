package lyrics

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFallbackLocal(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AMQ_LYRICS_DIR", dir)
	t.Setenv("AMQ_LYRICS", "local")
	const title = "Dream with You (feat. Sam Darton)"
	const filename = "BLVMENKIND - Dream with You.lrc"
	data := "\uFEFF[ar:artist]\n[offset:100]\n[00:04.00][00:02.00]<00:02.1> Test\x1b\x07\n[00:03.50]\n"
	if err := os.WriteFile(filepath.Join(dir, filename), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	doc, source, err := Fallback(t.Context(), title, "BLVMENKIND", 257)
	if err != nil || source != "local" || !doc.Synced || len(doc.Lines) != 3 {
		t.Fatalf("unexpected lookup: %+v, %q, %v", doc, source, err)
	}
	if doc.Lines[0].Start != 1900*time.Millisecond || doc.Lines[0].Text != "Test" || doc.Lines[1].Text != "" || doc.LineAt(4*time.Second) != 2 {
		t.Fatalf("bad cues: %+v", doc.Lines)
	}
	t.Setenv("AMQ_LYRICS", "apple")
	if _, _, err := Fallback(t.Context(), title, "BLVMENKIND", 257); !errors.Is(err, ErrNone) {
		t.Fatalf("apple-only mode used fallback: %v", err)
	}
}

func TestLRCRejectsOversizedOrEmptyFiles(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AMQ_LYRICS_DIR", dir)
	t.Setenv("AMQ_LYRICS", "local")
	if err := os.WriteFile(filepath.Join(dir, "a - b.txt"), []byte(strings.Repeat("x", maxLyrics+1)), 0600); err != nil {
		t.Fatal(err)
	}
	if doc, _, err := Fallback(t.Context(), "b", "a", 0); doc != nil || !errors.Is(err, ErrNone) {
		t.Error("oversized file accepted")
	}
	if parseLRC("[00:02.0]", true) != nil {
		t.Error("empty cue counted as words")
	}
	if doc := parseLRC("第一行\n第二行", true); doc == nil || doc.Synced || len(doc.Lines) != 2 {
		t.Fatalf("plain lyrics: %+v", doc)
	}
}

func TestMatchVersionArtistTiming(t *testing.T) {
	const title = "Dream with You (feat. Sam Darton)"
	const artist = "BLVMENKIND"
	valid := record{TrackName: "Dream With You", ArtistName: "BLVMENKIND, Sam Darton", Duration: 256, SyncedLyrics: "[00:01.25]candidate"}
	for _, change := range []func(*record){
		func(r *record) { r.ArtistName = "another artist" },
		func(r *record) { r.TrackName += " (Live)" },
		func(r *record) { r.Duration += 10 },
		func(r *record) { r.Instrumental = true },
	} {
		bad := valid
		change(&bad)
		if bestMatch([]record{bad}, title, artist, 257) != nil {
			t.Fatalf("bad match: %+v", bad)
		}
	}
	plain := record{TrackName: title, ArtistName: artist, Duration: 257, PlainLyrics: "untimed"}
	got := bestMatch([]record{plain, valid}, title, artist, 257)
	if got == nil || !got.Synced || got.Lines[0].Start != 1250*time.Millisecond {
		t.Fatalf("timed result not preferred: %+v", got)
	}
}
