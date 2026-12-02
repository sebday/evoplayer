package download

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/sebday/evoplayer/server/library"
	"github.com/sebday/evoplayer/server/paths"
	"github.com/sebday/evoplayer/server/soundcloud"
	"github.com/sebday/evoplayer/server/youtube"
)

// LinkLimit is how many tracks a pasted link shows in search.
const LinkLimit = 80

// LinkTrack is one YouTube or SoundCloud row before it is in the library.
type LinkTrack struct {
	Source   string  `json:"source"`
	ID       string  `json:"id"`
	URL      string  `json:"url,omitempty"`
	Title    string  `json:"title"`
	Artist   string  `json:"artist"`
	Duration float64 `json:"duration,omitempty"`
	Art      string  `json:"art,omitempty"`
	Year     string  `json:"year,omitempty"`
	Path     string  `json:"path,omitempty"`
	Liked    bool    `json:"liked,omitempty"`
}

// LinkPage is the search result for one pasted link.
type LinkPage struct {
	Tracks    []LinkTrack `json:"tracks"`
	Source    string      `json:"source"`
	Truncated bool        `json:"truncated"`
}

// ResolveLink lists the tracks behind a YouTube or SoundCloud URL.
func ResolveLink(ctx context.Context, env paths.Env, rawURL string) (LinkPage, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return LinkPage{}, fmt.Errorf("evoplayer: empty url")
	}
	kind := ClassifyURL(rawURL)
	if kind == KindSCShort {
		long, err := expandShortLink(ctx, rawURL)
		if err != nil {
			return LinkPage{}, err
		}
		rawURL = long
		kind = ClassifyURL(rawURL)
	}
	var page LinkPage
	var err error
	switch kind {
	case KindYouTube:
		clip, derr := youtube.Describe(ctx, rawURL)
		if derr != nil {
			return LinkPage{}, derr
		}
		page = LinkPage{Tracks: []LinkTrack{linkFromClip(clip)}, Source: "youtube"}
	case KindYouTubePlaylist:
		clips, trunc, derr := youtube.List(ctx, rawURL, LinkLimit)
		if derr != nil {
			return LinkPage{}, derr
		}
		page = LinkPage{Tracks: linkFromClips(clips), Source: "youtube", Truncated: trunc}
	case KindSCTrack:
		page, err = resolveSoundCloudTrack(env, rawURL)
	case KindSCLikes:
		page, err = resolveSoundCloudLikes(ctx, env, rawURL)
	case KindSCPlaylist, KindSCArtist:
		page, err = resolveSoundCloudList(ctx, env, rawURL)
	default:
		return LinkPage{}, fmt.Errorf("evoplayer: unsupported download url (youtube or soundcloud only)")
	}
	if err != nil {
		return LinkPage{}, err
	}
	if page.Tracks == nil {
		page.Tracks = []LinkTrack{}
	}
	annotateLibrary(env, page.Tracks)
	return page, nil
}

func resolveSoundCloudTrack(env paths.Env, pageURL string) (LinkPage, error) {
	opts, err := soundcloud.LoadOptions(env)
	if err != nil {
		return LinkPage{}, err
	}
	client := soundcloud.NewClient(opts.ClientID, opts.OAuthToken)
	client.HTTP.Timeout = 20 * time.Second
	track, err := client.ResolveURL(pageURL)
	if err != nil {
		return LinkPage{}, err
	}
	return LinkPage{Tracks: []LinkTrack{linkFromTrack(*track)}, Source: "soundcloud"}, nil
}

func resolveSoundCloudLikes(ctx context.Context, env paths.Env, pageURL string) (LinkPage, error) {
	opts, err := soundcloud.LoadOptions(env)
	if err != nil {
		return LinkPage{}, err
	}
	client := soundcloud.NewClient(opts.ClientID, opts.OAuthToken)
	client.HTTP.Timeout = 20 * time.Second
	tracks, trunc, err := client.LikesTracksLimit(LinkLimit)
	if err == nil && len(tracks) > 0 {
		return linkPageFromTracks(tracks, trunc), nil
	}
	return soundCloudFlat(ctx, opts, pageURL, err)
}

func resolveSoundCloudList(ctx context.Context, env paths.Env, pageURL string) (LinkPage, error) {
	opts, err := soundcloud.LoadOptions(env)
	if err != nil {
		return LinkPage{}, err
	}
	client := soundcloud.NewClient(opts.ClientID, opts.OAuthToken)
	client.HTTP.Timeout = 20 * time.Second
	tracks, trunc, err := client.PageTracks(pageURL, LinkLimit)
	if err == nil && len(tracks) > 0 {
		return linkPageFromTracks(tracks, trunc), nil
	}
	flatURL := NormalizeCollectionURL(pageURL)
	return soundCloudFlat(ctx, opts, flatURL, err)
}

func soundCloudFlat(ctx context.Context, opts soundcloud.DownloadOptions, pageURL string, apiErr error) (LinkPage, error) {
	rows, trunc, err := soundcloud.ListFlat(ctx, opts.OAuthToken, opts.ClientID, pageURL, LinkLimit)
	if err != nil || len(rows) == 0 {
		if apiErr != nil {
			return LinkPage{}, apiErr
		}
		if err != nil {
			return LinkPage{}, err
		}
		return LinkPage{Tracks: []LinkTrack{}, Source: "soundcloud"}, nil
	}
	out := make([]LinkTrack, 0, len(rows))
	for _, row := range rows {
		out = append(out, linkFromSimilar(row))
	}
	return LinkPage{Tracks: out, Source: "soundcloud", Truncated: trunc}, nil
}

func linkPageFromTracks(tracks []soundcloud.Track, trunc bool) LinkPage {
	out := make([]LinkTrack, 0, len(tracks))
	for _, track := range tracks {
		out = append(out, linkFromTrack(track))
	}
	return LinkPage{Tracks: out, Source: "soundcloud", Truncated: trunc}
}

func linkFromClips(clips []youtube.Clip) []LinkTrack {
	out := make([]LinkTrack, 0, len(clips))
	for _, clip := range clips {
		out = append(out, linkFromClip(clip))
	}
	return out
}

func linkFromClip(clip youtube.Clip) LinkTrack {
	return LinkTrack{
		Source:   "youtube",
		ID:       clip.ID,
		URL:      clip.URL,
		Title:    clip.Title,
		Artist:   clip.Artist,
		Duration: clip.Duration,
		Art:      clip.Art,
		Year:     clip.Year,
	}
}

func linkFromTrack(track soundcloud.Track) LinkTrack {
	dur := 0.0
	if track.Duration > 0 {
		dur = float64(track.Duration) / 1000
	}
	return LinkTrack{
		Source:   "soundcloud",
		ID:       strconv.FormatInt(track.ID, 10),
		URL:      strings.TrimSpace(track.PermalinkURL),
		Title:    strings.TrimSpace(track.Title),
		Artist:   strings.TrimSpace(track.User.Username),
		Duration: dur,
		Art:      soundcloud.TrackArtwork(track),
		Year:     yearText(track.CreatedAt),
	}
}

func linkFromSimilar(row soundcloud.SimilarTrack) LinkTrack {
	year := ""
	if row.Year > 0 {
		year = strconv.Itoa(row.Year)
	}
	return LinkTrack{
		Source:   "soundcloud",
		ID:       strconv.FormatInt(row.ID, 10),
		URL:      row.Permalink,
		Title:    row.Title,
		Artist:   row.Artist,
		Duration: row.Duration,
		Art:      row.Artwork,
		Year:     year,
	}
}

func yearText(created string) string {
	created = strings.TrimSpace(created)
	if len(created) < 4 {
		return ""
	}
	for _, c := range created[:4] {
		if c < '0' || c > '9' {
			return ""
		}
	}
	return created[:4]
}

func annotateLibrary(env paths.Env, rows []LinkTrack) {
	if len(rows) == 0 {
		return
	}
	db, err := library.EnsureDB(library.EnvFrom(env))
	if err != nil || db == nil {
		return
	}
	for i := range rows {
		path, err := library.FindImported(db, rows[i].Artist, rows[i].Title)
		if err != nil || path == "" {
			continue
		}
		rows[i].Path = path
		var liked int
		if err := db.QueryRow(`SELECT liked FROM tracks WHERE path = ?`, path).Scan(&liked); err == nil {
			rows[i].Liked = liked == 1
		}
	}
}
