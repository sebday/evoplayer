package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/sebday/evoplayer/server/ytdlp"
)

// Clip is one YouTube video shown before it is downloaded.
type Clip struct {
	ID       string
	Title    string
	Artist   string
	Duration float64
	Art      string
	URL      string
	Year     string
}

// Describe reads one video's metadata without downloading it.
func Describe(ctx context.Context, pageURL string) (Clip, error) {
	bin, err := ytdlp.Bin()
	if err != nil {
		return Clip{}, fmt.Errorf("youtube: yt-dlp is required")
	}
	info, _, err := ytdlpDump(ctx, bin, pageURL)
	if err != nil {
		return Clip{}, err
	}
	clip := clipFromInfo(info)
	if clip.ID == "" {
		return Clip{}, fmt.Errorf("youtube: empty yt-dlp metadata")
	}
	return clip, nil
}

// List reads a playlist without downloading it. truncated is set when more videos remain.
func List(ctx context.Context, pageURL string, limit int) ([]Clip, bool, error) {
	if limit <= 0 {
		limit = 80
	}
	bin, err := ytdlp.Bin()
	if err != nil {
		return nil, false, fmt.Errorf("youtube: yt-dlp is required")
	}
	var last error
	for _, browser := range ytdlp.Browsers() {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		args := append([]string{
			"--flat-playlist",
			"--ignore-errors",
			"--no-warnings",
			"--playlist-end", strconv.Itoa(limit + 1),
		}, ytdlp.CookieArgs(browser)...)
		args = append(args, "-J", "--skip-download", "--", pageURL)
		out, err := ytdlp.Output(ctx, bin, args)
		if err != nil {
			last = err
			continue
		}
		clips, trunc, perr := parseYouTubeFlat(out, limit)
		if perr != nil {
			last = perr
			continue
		}
		return clips, trunc, nil
	}
	if last == nil {
		last = fmt.Errorf("youtube: yt-dlp failed")
	}
	return nil, false, last
}

func taggedNames(info ytdlpInfo) (artist, title string) {
	artist = info.artist()
	title = strings.TrimSpace(info.Title)
	if artist == "" {
		artist = "YouTube"
	}
	if title == "" {
		title = strings.TrimSpace(info.ID)
	}
	return artist, title
}

func clipFromInfo(info ytdlpInfo) Clip {
	artist, title := taggedNames(info)
	id := strings.TrimSpace(info.ID)
	art := strings.TrimSpace(info.Thumbnail)
	if art == "" && id != "" {
		art = youtubeThumb(id)
	}
	year := ""
	if len(info.UploadDate) >= 4 {
		year = info.UploadDate[:4]
	}
	return Clip{
		ID:       id,
		Title:    title,
		Artist:   artist,
		Duration: info.Duration,
		Art:      art,
		URL:      youtubeWatch(id),
		Year:     year,
	}
}

type flatClip struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Uploader string  `json:"uploader"`
	Channel  string  `json:"channel"`
	Duration float64 `json:"duration"`
}

func parseYouTubeFlat(raw []byte, limit int) ([]Clip, bool, error) {
	if limit <= 0 {
		limit = 80
	}
	var page struct {
		Entries []json.RawMessage `json:"entries"`
	}
	if err := json.Unmarshal(raw, &page); err != nil {
		return nil, false, fmt.Errorf("youtube: parse yt-dlp metadata: %w", err)
	}
	var src []flatClip
	if len(page.Entries) == 0 {
		var one flatClip
		if err := json.Unmarshal(raw, &one); err != nil {
			return nil, false, fmt.Errorf("youtube: parse yt-dlp metadata: %w", err)
		}
		src = []flatClip{one}
	} else {
		src = make([]flatClip, 0, len(page.Entries))
		for _, rawEntry := range page.Entries {
			trimmed := bytes.TrimSpace(rawEntry)
			if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
				continue
			}
			var one flatClip
			if err := json.Unmarshal(trimmed, &one); err != nil {
				continue
			}
			src = append(src, one)
		}
	}
	out := make([]Clip, 0, min(len(src), limit))
	trunc := false
	for _, entry := range src {
		clip, ok := clipFromFlat(entry)
		if !ok {
			continue
		}
		if len(out) >= limit {
			trunc = true
			break
		}
		out = append(out, clip)
	}
	if len(out) == 0 {
		return nil, false, fmt.Errorf("youtube: empty playlist")
	}
	return out, trunc, nil
}

func clipFromFlat(entry flatClip) (Clip, bool) {
	id := strings.TrimSpace(entry.ID)
	if !youtubeVideoLike(id) {
		return Clip{}, false
	}
	title := strings.TrimSpace(entry.Title)
	switch strings.ToLower(title) {
	case "[private video]", "[deleted video]":
		return Clip{}, false
	}
	if title == "" {
		title = id
	}
	artist := strings.TrimSpace(entry.Uploader)
	if artist == "" {
		artist = strings.TrimSpace(entry.Channel)
	}
	if artist == "" {
		artist = "YouTube"
	}
	return Clip{
		ID:       id,
		Title:    title,
		Artist:   artist,
		Duration: entry.Duration,
		Art:      youtubeThumb(id),
		URL:      youtubeWatch(id),
	}, true
}

func youtubeVideoLike(id string) bool {
	if id == "" || strings.Contains(id, " ") {
		return false
	}
	switch {
	case strings.HasPrefix(id, "PL"), strings.HasPrefix(id, "UU"), strings.HasPrefix(id, "OL"),
		strings.HasPrefix(id, "RD"), strings.HasPrefix(id, "LL"), strings.HasPrefix(id, "WL"):
		return false
	default:
		return true
	}
}

func youtubeWatch(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	return "https://www.youtube.com/watch?v=" + url.QueryEscape(id)
}

func youtubeThumb(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	return "https://i.ytimg.com/vi/" + url.PathEscape(id) + "/hqdefault.jpg"
}
