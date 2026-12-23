package lyrics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

const maxLyrics = 256 << 10

var (
	stamp     = regexp.MustCompile(`\[(\d{1,3}:[0-5]\d)(?:[.:](\d{1,3}))?\]`)
	wordTime  = regexp.MustCompile(`<\d{1,3}:[0-5]\d(?:[.:]\d{1,3})?>`)
	metadata  = regexp.MustCompile(`(?i)^\[(ar|ti|al|by|re|ve|length|au):`)
	offsetTag = regexp.MustCompile(`(?i)^\[offset:\s*([-+]?\d{1,7})\s*\]$`)
	featured  = regexp.MustCompile(`(?i)\s*([[(（【]\s*(feat(uring)?|ft)\.?\s+[^])）】]+[])）】]|\s+(feat(uring)?|ft)\.?\s+.+$)`)
	separator = regexp.MustCompile(`(?i)[,，、;/&]|\b(feat(uring)?|ft)\.?\s+`)
)

// cleanText keeps terminal controls out of local and remote lyric lines.
func cleanText(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\t' {
			return ' '
		}
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s)
	r := []rune(strings.Join(strings.Fields(s), " "))
	return string(r[:min(len(r), 1024)])
}

func parseLRC(data string, allowPlain bool) *Doc {
	if len(data) > maxLyrics {
		return nil
	}
	var timed, plain []Line
	var offset time.Duration
	hasWords := false
	for _, line := range strings.Split(strings.TrimPrefix(data, "\uFEFF"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || metadata.MatchString(line) {
			continue
		}
		if tag := offsetTag.FindStringSubmatch(line); tag != nil {
			ms, _ := strconv.Atoi(tag[1])
			offset = time.Duration(ms) * time.Millisecond
			continue
		}
		tags := stamp.FindAllStringSubmatch(line, 32)
		words := cleanText(wordTime.ReplaceAllString(stamp.ReplaceAllString(line, ""), ""))
		if len(tags) == 0 && allowPlain && words != "" {
			plain = append(plain, Line{Text: words})
		}
		for _, tag := range tags {
			// Empty time cues end the previous line in an instrumental break.
			at := parseTime(tag[1] + "." + tag[2] + "0")
			timed = append(timed, Line{Start: at, Text: words})
			hasWords = hasWords || words != ""
		}
		if len(timed)+len(plain) > 5000 {
			return nil
		}
	}
	if !hasWords {
		if len(plain) == 0 {
			return nil
		}
		return &Doc{Lines: plain}
	}
	slices.SortStableFunc(timed, func(a, b Line) int {
		if a.Start < b.Start || a.Start == b.Start && a.Text == "" && b.Text != "" {
			return -1
		}
		if a.Start > b.Start || a.Start == b.Start && a.Text != "" && b.Text == "" {
			return 1
		}
		return 0
	})
	for i := range timed {
		timed[i].Start -= offset
		if i > 0 {
			timed[i-1].End = timed[i].Start
		}
	}
	return &Doc{Lines: timed, Synced: true}
}

func shortTitle(s string) string {
	return strings.Join(strings.Fields(featured.ReplaceAllString(s, "")), " ")
}

func songKey(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, norm.NFKC.String(s))
}

func localLyrics(title, artist string) *Doc {
	dir := os.Getenv("AMQ_LYRICS_DIR")
	if dir == "" {
		base := os.Getenv("XDG_DATA_HOME")
		if base == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return nil
			}
			base = filepath.Join(home, ".local", "share")
		}
		dir = filepath.Join(base, "am", "lyrics")
	}
	for _, name := range slices.Compact([]string{title, shortTitle(title)}) {
		stem := strings.NewReplacer("/", "_", "\\", "_").Replace(artist + " - " + name)
		for _, ext := range []string{".lrc", ".txt"} {
			filename := filepath.Join(dir, stem+ext)
			info, err := os.Lstat(filename)
			if err != nil || !info.Mode().IsRegular() || info.Size() > maxLyrics {
				continue
			}
			f, err := os.Open(filename)
			if err != nil {
				continue
			}
			data, err := io.ReadAll(io.LimitReader(f, maxLyrics+1))
			f.Close()
			if err == nil {
				if doc := parseLRC(string(data), true); doc != nil {
					return doc
				}
			}
		}
	}
	return nil
}

type record struct {
	TrackName, ArtistName, SyncedLyrics, PlainLyrics string
	Instrumental                                     bool
	Duration                                         float64
}

// bestMatch checks the version as well as the song. A live or remixed track
// should not silently acquire timestamps from the studio recording.
func bestMatch(hits []record, title, artist string, seconds float64) *Doc {
	name, key := songKey(shortTitle(title)), songKey(artist)
	if name == "" || key == "" {
		return nil
	}
	var best *Doc
	bestScore := -1.0
	for _, hit := range hits[:min(len(hits), 40)] {
		if hit.Instrumental || songKey(shortTitle(hit.TrackName)) != name {
			continue
		}
		fullArtist := songKey(hit.ArtistName) == key
		if !fullArtist && !slices.ContainsFunc(separator.Split(hit.ArtistName, -1), func(s string) bool { return songKey(s) == key }) {
			continue
		}
		diff := 0.0
		if seconds > 0 {
			diff = math.Abs(hit.Duration - seconds)
			if diff > 4 {
				continue
			}
		}
		doc := parseLRC(hit.SyncedLyrics, false)
		if doc == nil {
			doc = parseLRC(hit.PlainLyrics, true)
		}
		if doc == nil {
			continue
		}
		score := 4 - diff
		if fullArtist {
			score += 5
		}
		if songKey(title) == songKey(hit.TrackName) {
			score += 10
		}
		if doc.Synced {
			score += 20
		}
		if score > bestScore {
			best, bestScore = doc, score
		}
	}
	return best
}

func search(ctx context.Context, params url.Values) ([]record, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://lrclib.net/api/search?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "AppleMusicTUI/0.3 (lyrics fallback)")
	client := http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("LRCLIB request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("LRCLIB HTTP %d", resp.StatusCode)
	}
	const limit = 2 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	var hits []record
	if len(raw) > limit || json.Unmarshal(raw, &hits) != nil || hits == nil {
		return nil, errors.New("invalid LRCLIB response")
	}
	return hits, nil
}

// Fallback is called only on an explicit lyrics request. The external
// service receives just the artist and title, never an Apple ID or session.
func Fallback(ctx context.Context, title, artist string, seconds float64) (*Doc, string, error) {
	mode := strings.ToLower(os.Getenv("AMQ_LYRICS"))
	if mode == "apple" {
		return nil, "", ErrNone
	}
	if doc := localLyrics(title, artist); doc != nil {
		return doc, "local", nil
	}
	short := shortTitle(title)
	if mode != "" && mode != "auto" || short == "" || artist == "" {
		return nil, "", ErrNone
	}
	for _, params := range []url.Values{{"q": {artist + " " + short}}, {"track_name": {short}, "artist_name": {artist}}} {
		hits, err := search(ctx, params)
		if err != nil {
			return nil, "", err
		}
		if doc := bestMatch(hits, title, artist, seconds); doc != nil {
			return doc, "LRCLIB", nil
		}
	}
	return nil, "", ErrNone
}
