package daemon

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sebday/evoplayer/server/ipc"
	"github.com/sebday/evoplayer/server/library"
	"github.com/sebday/evoplayer/server/paths"
	"github.com/sebday/evoplayer/server/playlist"
	"github.com/sebday/evoplayer/server/soundcloud"
	"github.com/sebday/evoplayer/server/status"
	"github.com/sebday/evoplayer/server/tags"
)

func (d *Daemon) likeSoundCloud(id int64, artist, title, genre string, like bool) (any, error) {
	env := playlist.EnvFrom(d.env())
	path, err := importedSoundCloudPath(env, artist, title)
	if err != nil {
		return nil, err
	}
	if path != "" {
		return d.finishSoundCloudLike(env, id, path, like, false)
	}
	if !like {
		return map[string]any{"id": id, "liked": false, "imported": false}, nil
	}
	if id == 0 {
		return nil, ipc.ErrInvalidParams("id required")
	}
	opts, err := soundcloud.LoadOptions(d.env())
	if err != nil {
		return nil, err
	}
	track, err := soundcloud.NewClient(opts.ClientID, opts.OAuthToken).Track(id)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(artist) == "" {
		artist = track.User.Username
	}
	if strings.TrimSpace(title) == "" {
		title = track.Title
	}
	path, err = importedSoundCloudPath(env, artist, title)
	if err != nil {
		return nil, err
	}
	if path != "" {
		return d.finishSoundCloudLike(env, id, path, true, false)
	}
	pageURL := strings.TrimSpace(track.PermalinkURL)
	if pageURL == "" {
		return nil, fmt.Errorf("soundcloud: track %d has no permalink", id)
	}
	artist, title = strings.TrimSpace(artist), strings.TrimSpace(title)
	st, err := d.jobs.Start("download-url", func(ctx context.Context) error {
		path, imported, err := d.stageLikedDownload(ctx, pageURL, artist, title, genre)
		if err != nil {
			return err
		}
		if path == "" {
			return fmt.Errorf("left in incoming")
		}
		row, err := d.finishSoundCloudLike(playlist.EnvFrom(d.env()), id, path, true, imported)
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

// stageLikedDownload saves the like on the incoming file, then imports.
// Import moves that like onto the library path. The returned path is the
// library file when import filed it, otherwise the incoming file.
func (d *Daemon) stageLikedDownload(ctx context.Context, pageURL, artist, title, genre string) (string, bool, error) {
	if err := d.runDownloadURLJob(ctx, pageURL, false, genre); err != nil {
		return "", false, err
	}
	env := playlist.EnvFrom(d.env())
	incoming := incomingLikeFile(env.MusicRoot, artist, title)
	if incoming != "" {
		if _, err := playlist.SetFavorite(env, incoming, true); err != nil {
			return "", false, err
		}
		status.InvalidateMeta(incoming)
	}
	if err := d.runImportJob(ctx); err != nil {
		return "", false, err
	}
	env = playlist.EnvFrom(d.env())
	got, err := importedSoundCloudPath(env, artist, title)
	if err != nil {
		return "", false, err
	}
	if got != "" {
		return got, true, nil
	}
	if incoming != "" {
		if st, statErr := os.Stat(incoming); statErr == nil && !st.IsDir() && st.Size() > 0 {
			return incoming, false, nil
		}
	}
	return "", false, nil
}

func incomingLikeFile(musicRoot, artist, title string) string {
	name := tags.SanitizeFilenamePart(artist) + " - " + tags.SanitizeFilenamePart(title) + ".mp3"
	path := filepath.Join(paths.IncomingDir(musicRoot), name)
	st, err := os.Stat(path)
	if err != nil || st.IsDir() || st.Size() == 0 {
		return ""
	}
	return path
}

func importedSoundCloudPath(env playlist.Env, artist, title string) (string, error) {
	if strings.TrimSpace(artist) == "" && strings.TrimSpace(title) == "" {
		return "", nil
	}
	db, err := library.EnsureDB(env.Env)
	if err != nil || db == nil {
		return "", err
	}
	return library.FindImported(db, artist, title)
}

func (d *Daemon) finishSoundCloudLike(env playlist.Env, id int64, path string, like, imported bool) (map[string]any, error) {
	row, err := playlist.SetFavorite(env, path, like)
	if err != nil {
		return nil, err
	}
	status.InvalidateMeta(path)
	return map[string]any{
		"id":       id,
		"path":     row.Path,
		"liked":    row.Liked,
		"imported": imported,
	}, nil
}
