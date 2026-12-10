package daemon

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"os"

	"github.com/sebday/evoplayer/server/download"
	"github.com/sebday/evoplayer/server/ipc"
	"github.com/sebday/evoplayer/server/playlist"
	"github.com/sebday/evoplayer/server/youtube"
)

func (d *Daemon) playLink(source, id, pageURL string) (any, error) {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "soundcloud":
		n, err := strconv.ParseInt(strings.TrimSpace(id), 10, 64)
		if err != nil || n == 0 {
			return nil, ipc.ErrInvalidParams("id required")
		}
		return d.previewSoundCloud(n)
	case "youtube":
		return d.previewYouTube(id, pageURL)
	default:
		return nil, ipc.ErrInvalidParams("source required")
	}
}

func (d *Daemon) previewYouTube(id, pageURL string) (any, error) {
	id = strings.TrimSpace(id)
	pageURL = strings.TrimSpace(pageURL)
	if pageURL == "" && id != "" {
		pageURL = "https://www.youtube.com/watch?v=" + id
	}
	if id == "" {
		id = youtube.VideoID(pageURL)
	}
	if !youtube.SafeID(id) || download.ClassifyURL(pageURL) != download.KindYouTube {
		return nil, ipc.ErrInvalidParams("youtube url required")
	}
	path := youtube.PreviewPath(d.env().CacheDir, id)
	if st, err := os.Stat(path); err == nil && !st.IsDir() && st.Size() > 0 {
		if err := d.playPreview(path); err != nil {
			return nil, err
		}
		return map[string]any{"id": id, "path": path}, nil
	}
	pageURL = strings.TrimSpace(pageURL)
	st, err := d.jobs.Start("link-play", func(ctx context.Context) error {
		if err := d.runWorkerJob(ctx, "youtube-preview", pageURL); err != nil {
			return err
		}
		got := youtube.PreviewPath(d.env().CacheDir, id)
		if err := d.playPreview(got); err != nil {
			return err
		}
		d.jobs.SetResult(map[string]any{"id": id, "path": got})
		return nil
	})
	if err := wrapJobErr(err); err != nil {
		return nil, err
	}
	return st, nil
}

func linkFolder(folder, genre string) string {
	folder = strings.TrimSpace(folder)
	if folder != "" {
		return folder
	}
	return strings.TrimSpace(genre)
}

func (d *Daemon) likeLink(source, id, pageURL, artist, title, genre string, like bool) (any, error) {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "soundcloud":
		n, err := strconv.ParseInt(strings.TrimSpace(id), 10, 64)
		if err != nil || n == 0 {
			return nil, ipc.ErrInvalidParams("id required")
		}
		return d.likeSoundCloud(n, artist, title, genre, like)
	case "youtube":
		return d.likeYouTube(id, pageURL, artist, title, genre, like)
	default:
		return nil, ipc.ErrInvalidParams("source required")
	}
}

func (d *Daemon) likeYouTube(id, pageURL, artist, title, genre string, like bool) (any, error) {
	env := playlist.EnvFrom(d.env())
	id = strings.TrimSpace(id)
	pageURL = strings.TrimSpace(pageURL)
	if pageURL == "" && id != "" {
		pageURL = "https://www.youtube.com/watch?v=" + id
	}
	if id == "" {
		id = youtube.VideoID(pageURL)
	}
	if download.ClassifyURL(pageURL) != download.KindYouTube {
		return nil, ipc.ErrInvalidParams("youtube url required")
	}
	artist = strings.TrimSpace(artist)
	title = strings.TrimSpace(title)
	path, err := importedSoundCloudPath(env, artist, title)
	if err != nil {
		return nil, err
	}
	if path != "" {
		return d.finishYouTubeLike(env, id, path, like, false)
	}
	if !like {
		return map[string]any{"id": id, "source": "youtube", "liked": false, "imported": false}, nil
	}
	st, err := d.jobs.Start("download-url", func(ctx context.Context) error {
		path, imported, err := d.stageLikedDownload(ctx, pageURL, artist, title, genre)
		if err != nil {
			return err
		}
		if path == "" || !imported {
			got, err := d.youtubeLibraryPath(ctx, artist, title, pageURL)
			if err != nil {
				return err
			}
			if got != "" {
				path, imported = got, true
			}
		}
		if path == "" {
			return fmt.Errorf("left in incoming")
		}
		row, err := d.finishYouTubeLike(playlist.EnvFrom(d.env()), id, path, true, imported)
		if err != nil {
			return err
		}
		d.jobs.SetResult(row)
		d.scheduleArtMaintain()
		return nil
	})
	if err := wrapJobErr(err); err != nil {
		return nil, err
	}
	return st, nil
}

func (d *Daemon) youtubeLibraryPath(ctx context.Context, artist, title, pageURL string) (string, error) {
	env := playlist.EnvFrom(d.env())
	got, err := importedSoundCloudPath(env, artist, title)
	if err != nil || got != "" {
		return got, err
	}
	clip, err := youtube.Describe(ctx, pageURL)
	if err != nil {
		return "", nil
	}
	return importedSoundCloudPath(env, clip.Artist, clip.Title)
}

func (d *Daemon) finishYouTubeLike(env playlist.Env, id, path string, like, imported bool) (map[string]any, error) {
	row, err := d.finishSoundCloudLike(env, 0, path, like, imported)
	if err != nil {
		return nil, err
	}
	row["id"] = id
	row["source"] = "youtube"
	return row, nil
}
