package soundcloud

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/sebday/evoplayer/server/syncarchive"
	"github.com/sebday/evoplayer/server/tags"
	"github.com/sebday/evoplayer/server/ytdlp"
)

type ytdlpFlatEntry struct {
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	Uploader   string  `json:"uploader"`
	Duration   float64 `json:"duration"`
	Thumbnail  string  `json:"thumbnail"`
	WebpageURL string  `json:"webpage_url"`
	URL        string  `json:"url"`
	IEKey      string  `json:"ie_key"`
	Extractor  string  `json:"extractor"`
	Thumbnails []struct {
		URL string `json:"url"`
	} `json:"thumbnails"`
}

type ytdlpFlatPlaylist struct {
	Entries []ytdlpFlatEntry `json:"entries"`
}

func ytdlpFlatEntries(ctx context.Context, pageURL, oauthToken, clientID string) ([]ytdlpFlatEntry, error) {
	return ytdlpFlatEntriesLimited(ctx, pageURL, oauthToken, clientID, 0)
}

func ytdlpFlatEntriesLimited(ctx context.Context, pageURL, oauthToken, clientID string, limit int) ([]ytdlpFlatEntry, error) {
	bin, err := ytdlp.Bin()
	if err != nil {
		return nil, err
	}
	base, cleanup, err := ytDlpArgs(oauthToken, clientID)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	args := []string{"-J", "--flat-playlist"}
	if limit > 0 {
		args = append(args, "--playlist-end", strconv.Itoa(limit))
	}
	args = append(args, "--", pageURL)
	var lastErr error
	for _, browser := range cookieOrder(oauthToken) {
		out, err := ytdlp.Output(ctx, bin, slices.Concat(base, ytdlp.CookieArgs(browser), args))
		if err == nil {
			var entries []ytdlpFlatEntry
			if entries, err = parseFlatPlaylist(out); err == nil {
				return entries, nil
			}
		}
		lastErr = err
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, lastErr
}

func parseFlatPlaylist(raw []byte) ([]ytdlpFlatEntry, error) {
	var playlist ytdlpFlatPlaylist
	if err := json.Unmarshal(raw, &playlist); err == nil && len(playlist.Entries) > 0 {
		return filterFlatEntries(playlist.Entries), nil
	}
	var one ytdlpFlatEntry
	if err := json.Unmarshal(raw, &one); err != nil {
		return nil, fmt.Errorf("yt-dlp: parse playlist: %w", err)
	}
	if strings.TrimSpace(one.ID) == "" {
		return nil, fmt.Errorf("yt-dlp: empty playlist")
	}
	return filterFlatEntries([]ytdlpFlatEntry{one}), nil
}

func filterFlatEntries(in []ytdlpFlatEntry) []ytdlpFlatEntry {
	out := make([]ytdlpFlatEntry, 0, len(in))
	for _, e := range in {
		if strings.TrimSpace(e.ID) == "" {
			continue
		}
		out = append(out, e)
	}
	return out
}

func flatEntryURL(e ytdlpFlatEntry) string {
	if u := strings.TrimSpace(e.WebpageURL); u != "" {
		return u
	}
	return strings.TrimSpace(e.URL)
}

func flatDestPath(incoming string, e ytdlpFlatEntry) string {
	artist := tags.SanitizeFilenamePart(strings.TrimSpace(e.Uploader))
	if artist == "" {
		artist = "SoundCloud"
	}
	title := tags.SanitizeFilenamePart(strings.TrimSpace(e.Title))
	if title == "" {
		title = strings.TrimSpace(e.ID)
	}
	return filepath.Join(incoming, artist+" - "+title+".mp3")
}

func archiveHasFlatEntry(a *syncarchive.Archive, e ytdlpFlatEntry) bool {
	id := strings.TrimSpace(e.ID)
	if n, err := strconv.ParseInt(id, 10, 64); err == nil {
		return a.HasSC(n)
	}
	return false
}

func archiveAddFlatEntry(a *syncarchive.Archive, e ytdlpFlatEntry) error {
	id := strings.TrimSpace(e.ID)
	if n, err := strconv.ParseInt(id, 10, 64); err == nil {
		return a.AddSC(n)
	}
	return nil
}

// ListFlat reads a SoundCloud page as tracks without downloading them.
func ListFlat(ctx context.Context, oauthToken, clientID, pageURL string, limit int) ([]SimilarTrack, bool, error) {
	if limit <= 0 {
		limit = 80
	}
	entries, err := ytdlpFlatEntriesLimited(ctx, pageURL, oauthToken, clientID, limit+1)
	if err != nil {
		return nil, false, err
	}
	out := make([]SimilarTrack, 0, len(entries))
	trunc := false
	for _, entry := range entries {
		row, ok := flatSimilar(entry)
		if !ok {
			continue
		}
		if len(out) >= limit {
			trunc = true
			break
		}
		out = append(out, row)
	}
	return out, trunc, nil
}

func flatSimilar(entry ytdlpFlatEntry) (SimilarTrack, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(entry.ID), 10, 64)
	if err != nil || id == 0 {
		return SimilarTrack{}, false
	}
	title := strings.TrimSpace(entry.Title)
	if title == "" {
		return SimilarTrack{}, false
	}
	art := strings.TrimSpace(entry.Thumbnail)
	if !strings.HasPrefix(art, "http") {
		art = ""
		for i := len(entry.Thumbnails) - 1; i >= 0; i-- {
			if u := strings.TrimSpace(entry.Thumbnails[i].URL); strings.HasPrefix(u, "http") {
				art = u
				break
			}
		}
	}
	page := flatEntryURL(entry)
	if strings.Contains(page, "api.soundcloud.com") || strings.Contains(page, "api-v2.soundcloud.com") || !strings.HasPrefix(page, "http") {
		page = ""
	}
	return SimilarTrack{
		ID:        id,
		Title:     title,
		Artist:    strings.TrimSpace(entry.Uploader),
		Duration:  entry.Duration,
		Artwork:   artworkThumb(Track{ArtworkURL: art}),
		Permalink: page,
	}, true
}
