package soundcloud

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/sebday/evoplayer/server/secrets"
)

type Transcoding struct {
	URL    string `json:"url"`
	Format struct {
		Protocol string `json:"protocol"`
		MimeType string `json:"mime_type"`
	} `json:"format"`
	Quality string `json:"quality"`
}

type Track struct {
	ID           int64  `json:"id"`
	Kind         string `json:"kind"`
	Title        string `json:"title"`
	Genre        string `json:"genre"`
	TagList      string `json:"tag_list"`
	PermalinkURL string `json:"permalink_url"`
	CreatedAt    string `json:"created_at"`
	ArtworkURL   string `json:"artwork_url"`
	Duration     int64  `json:"duration"`
	Plays        int64  `json:"playback_count"`
	Likes        int64  `json:"likes_count"`
	Policy       string `json:"policy"`
	Streamable   *bool  `json:"streamable"`
	User         struct {
		Username  string `json:"username"`
		AvatarURL string `json:"avatar_url"`
	} `json:"user"`
	Media struct {
		Transcodings []Transcoding `json:"transcodings"`
	} `json:"media"`
}

type collectionPage struct {
	Collection []struct {
		Track Track `json:"track"`
	} `json:"collection"`
	NextHref string `json:"next_href"`
}

func (c *Client) ResolveURL(pageURL string) (*Track, error) {
	pageURL = strings.TrimSpace(pageURL)
	if pageURL == "" {
		return nil, fmt.Errorf("soundcloud: empty url")
	}
	path := "/resolve?url=" + url.QueryEscape(pageURL)
	body, err := c.getJSONWithClientID(path)
	if err != nil {
		return nil, err
	}
	var track Track
	if err := decodeJSON(body, &track); err != nil {
		return nil, err
	}
	if track.ID == 0 {
		return nil, fmt.Errorf("soundcloud: resolve returned no track")
	}
	if track.Kind != "" && track.Kind != "track" {
		return nil, fmt.Errorf("soundcloud: %s is a %s, not a track", pageURL, track.Kind)
	}
	return &track, nil
}

func (c *Client) streamInfoURL(transcodingURL string) (string, error) {
	body, err := c.getJSONPublic(transcodingURL)
	if err != nil {
		return "", err
	}
	var out struct {
		URL string `json:"url"`
	}
	if err := decodeJSON(body, &out); err != nil {
		return "", err
	}
	if out.URL == "" {
		return "", fmt.Errorf("soundcloud: empty stream url")
	}
	return out.URL, nil
}

func orderedTranscodings(track *Track) []Transcoding {
	var progressiveHQ, progressive, hls []Transcoding
	for _, t := range track.Media.Transcodings {
		switch t.Format.Protocol {
		case "progressive":
			if t.Quality == "hq" {
				progressiveHQ = append(progressiveHQ, t)
			} else {
				progressive = append(progressive, t)
			}
		case "hls":
			hls = append(hls, t)
		}
	}
	out := make([]Transcoding, 0, len(track.Media.Transcodings))
	out = append(out, progressiveHQ...)
	out = append(out, progressive...)
	out = append(out, hls...)
	return out
}

// PageTracks lists the tracks behind a SoundCloud track, set, or artist URL.
func (c *Client) PageTracks(pageURL string, limit int) ([]Track, bool, error) {
	if limit <= 0 {
		limit = 80
	}
	pageURL = strings.TrimSpace(pageURL)
	if pageURL == "" {
		return nil, false, fmt.Errorf("soundcloud: empty url")
	}
	body, err := c.getJSONWithClientID("/resolve?url=" + url.QueryEscape(pageURL))
	if err != nil {
		return nil, false, err
	}
	var head struct {
		Kind       string `json:"kind"`
		ID         int64  `json:"id"`
		TrackCount int    `json:"track_count"`
	}
	if err := decodeJSON(body, &head); err != nil {
		return nil, false, err
	}
	switch head.Kind {
	case "user":
		if head.ID == 0 {
			return nil, false, fmt.Errorf("soundcloud: user has no id")
		}
		return c.collectTracks(fmt.Sprintf("/users/%d/tracks?limit=50&linked_partitioning=1", head.ID), limit)
	case "playlist", "system-playlist":
		found, _, err := decodeTrackPage(body)
		if err != nil {
			return nil, false, err
		}
		tracks := titledTracks(found)
		if len(tracks) == 0 {
			return nil, false, fmt.Errorf("soundcloud: playlist has no tracks")
		}
		trunc := head.TrackCount > len(found)
		if len(tracks) > limit {
			tracks = tracks[:limit]
			trunc = true
		}
		return tracks, trunc, nil
	default:
		var track Track
		if err := decodeJSON(body, &track); err != nil {
			return nil, false, err
		}
		if track.ID == 0 || strings.TrimSpace(track.Title) == "" || (track.Kind != "" && track.Kind != "track") {
			return nil, false, fmt.Errorf("soundcloud: nothing to list")
		}
		return []Track{track}, false, nil
	}
}

// LikesTracksLimit returns the signed-in user's likes, capped at limit.
func (c *Client) LikesTracksLimit(limit int) ([]Track, bool, error) {
	if limit <= 0 {
		limit = 80
	}
	if c.OAuthToken == "" {
		return nil, false, fmt.Errorf("soundcloud: oauth_token required (brave cookie or pass show %s)", secrets.SoundcloudPassPath())
	}
	userID, err := c.meID()
	if err != nil {
		return nil, false, err
	}
	return c.collectTracks(fmt.Sprintf("/users/%d/track_likes?limit=50&linked_partitioning=1", userID), limit)
}

func (c *Client) collectTracks(first string, limit int) ([]Track, bool, error) {
	var tracks []Track
	next := first
	trunc := false
	for pages := 0; next != "" && len(tracks) < limit && pages < 6; pages++ {
		body, err := c.getJSONWithClientID(strings.TrimPrefix(next, apiBase))
		if err != nil {
			if len(tracks) > 0 {
				return tracks, trunc, nil
			}
			return nil, false, err
		}
		found, href, err := decodeTrackPage(body)
		if err != nil {
			return nil, false, err
		}
		for _, track := range titledTracks(found) {
			if len(tracks) >= limit {
				trunc = true
				break
			}
			tracks = append(tracks, track)
		}
		next = strings.TrimSpace(href)
		if len(tracks) >= limit && next != "" {
			trunc = true
		}
	}
	if len(tracks) == 0 {
		return nil, false, fmt.Errorf("soundcloud: no tracks")
	}
	return tracks, trunc, nil
}

func decodeTrackPage(body []byte) ([]Track, string, error) {
	var page struct {
		Collection []json.RawMessage `json:"collection"`
		Tracks     []json.RawMessage `json:"tracks"`
		NextHref   string            `json:"next_href"`
	}
	if err := json.Unmarshal(body, &page); err != nil {
		return nil, "", fmt.Errorf("soundcloud: decode: %w", err)
	}
	raws := page.Collection
	if len(raws) == 0 {
		raws = page.Tracks
	}
	out := make([]Track, 0, len(raws))
	for _, raw := range raws {
		trimmed := bytes.TrimSpace(raw)
		if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
			continue
		}
		if track, ok := unwrapTrack(trimmed); ok {
			out = append(out, track)
		}
	}
	return out, strings.TrimSpace(page.NextHref), nil
}

func titledTracks(in []Track) []Track {
	out := make([]Track, 0, len(in))
	for _, track := range in {
		if track.ID == 0 || strings.TrimSpace(track.Title) == "" {
			continue
		}
		out = append(out, track)
	}
	return out
}
