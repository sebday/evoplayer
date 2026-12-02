package daemon

import (
	"context"
	"os"
	"strconv"
	"strings"

	"github.com/sebday/evoplayer/server/ipc"
	"github.com/sebday/evoplayer/server/jobs"
	"github.com/sebday/evoplayer/server/library"
	"github.com/sebday/evoplayer/server/soundcloud"
	"github.com/sebday/evoplayer/server/syncarchive"
)

const (
	relatedFetch = 50
	relatedShow  = 20
)

func (d *Daemon) handleDiscover(req ipc.Request) (interface{}, error) {
	switch req.Method {
	case "discover.similar":
		var p struct {
			Path  string   `json:"path"`
			Paths []string `json:"paths"`
			ID    int64    `json:"id"`
		}
		if err := ipc.DecodeParams(req.Params, &p); err != nil {
			return nil, err
		}
		if len(p.Paths) > 0 {
			return d.similarQueue(p.Paths)
		}
		p.Path = strings.TrimSpace(p.Path)
		if p.ID == 0 && p.Path == "" {
			p.Path = d.Actor.Snapshot().Path
		}
		if p.ID == 0 && p.Path == "" {
			return nil, ipc.ErrInvalidParams("path or id required")
		}
		if res, ok := d.discoverLookup(p.Path, p.ID); ok {
			return res, nil
		}
		res, err := soundcloud.Similar(d.env(), soundcloud.Seed{Path: p.Path, ID: p.ID})
		if err != nil {
			return nil, err
		}
		d.discoverStore(p.Path, res)
		return res, nil
	case "discover.preview":
		id, err := discoverID(req)
		if err != nil {
			return nil, err
		}
		return d.previewSoundCloud(id)
	case "discover.keep":
		id, err := discoverID(req)
		if err != nil {
			return nil, err
		}
		preview := soundcloud.PreviewPath(d.env().CacheDir, id)
		if st, err := os.Stat(preview); err == nil && !st.IsDir() && st.Size() > 0 {
			wasPlaying := d.Actor.Snapshot().Path == preview
			dest, err := soundcloud.Keep(context.Background(), d.env(), id, jobs.NopReporter)
			if err != nil {
				return nil, err
			}
			d.discoverDrop(id)
			if wasPlaying {
				if err := d.playPreview(dest); err != nil {
					return nil, err
				}
			}
			return map[string]any{"id": id, "path": dest}, nil
		}
		st, err := d.jobs.Start("discover-keep", func(ctx context.Context) error {
			if err := d.runDiscoverKeepJob(ctx, id); err != nil {
				return err
			}
			d.discoverDrop(id)
			d.jobs.SetResult(map[string]any{"id": id})
			return nil
		})
		if err := wrapJobErr(err); err != nil {
			return nil, err
		}
		return st, nil
	case "discover.dismiss":
		id, err := discoverID(req)
		if err != nil {
			return nil, err
		}
		if err := soundcloud.DismissID(d.env().StateDir, id); err != nil {
			return nil, err
		}
		d.discoverDrop(id)
		return map[string]any{"id": id}, nil
	default:
		return nil, ipc.ErrUnknownMethod(req.Method)
	}
}

func (d *Daemon) similarQueue(paths []string) (soundcloud.SimilarResult, error) {
	seeds := queueSeeds(paths, 8)
	if len(seeds) == 0 {
		return soundcloud.SimilarResult{}, ipc.ErrInvalidParams("path or id required")
	}
	var lists [][]soundcloud.SimilarTrack
	var firstErr error
	for _, path := range seeds {
		if res, ok := d.discoverLookup(path, 0); ok {
			lists = append(lists, res.Tracks)
			continue
		}
		res, err := soundcloud.Similar(d.env(), soundcloud.Seed{Path: path})
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		d.discoverStore(path, res)
		lists = append(lists, res.Tracks)
	}
	tracks := mergeSimilar(lists, relatedFetch)
	tracks = dropOwnedSimilar(tracks, d.archivedSoundCloud(), d.ownedTitleKeys())
	if len(tracks) > relatedShow {
		tracks = tracks[:relatedShow]
	}
	if len(tracks) == 0 && firstErr != nil {
		return soundcloud.SimilarResult{}, firstErr
	}
	return soundcloud.SimilarResult{Tracks: tracks}, nil
}

func (d *Daemon) archivedSoundCloud() func(int64) bool {
	archive, err := syncarchive.Load(syncarchive.Path(d.env().StateDir))
	if err != nil || archive == nil {
		return nil
	}
	return archive.HasSC
}

func (d *Daemon) ownedTitleKeys() map[string]struct{} {
	db, err := library.EnsureDB(library.EnvFrom(d.env()))
	if err != nil || db == nil {
		return nil
	}
	rows, err := db.Query(`SELECT artist, title FROM tracks`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := map[string]struct{}{}
	for rows.Next() {
		var artist, title string
		if err := rows.Scan(&artist, &title); err != nil {
			return out
		}
		if key := ownedTitleKey(artist, title); key != "" {
			out[key] = struct{}{}
		}
	}
	return out
}

func ownedTitleKey(artist, title string) string {
	artist = strings.ToLower(strings.Join(strings.Fields(artist), " "))
	title = strings.ToLower(strings.Join(strings.Fields(title), " "))
	if artist == "" && title == "" {
		return ""
	}
	return artist + "\n" + title
}

func dropOwnedSimilar(tracks []soundcloud.SimilarTrack, hasSC func(int64) bool, titles map[string]struct{}) []soundcloud.SimilarTrack {
	if len(tracks) == 0 {
		return tracks
	}
	out := make([]soundcloud.SimilarTrack, 0, len(tracks))
	for _, track := range tracks {
		if hasSC != nil && hasSC(track.ID) {
			continue
		}
		if key := ownedTitleKey(track.Artist, track.Title); key != "" {
			if _, ok := titles[key]; ok {
				continue
			}
		}
		out = append(out, track)
	}
	return out
}

// queueSeeds picks tracks spread across the whole queue.
func queueSeeds(paths []string, limit int) []string {
	if limit < 1 {
		return nil
	}
	clean := make([]string, 0, len(paths))
	seen := map[string]struct{}{}
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path == "" || strings.Contains(path, "/discover/") {
			continue
		}
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		clean = append(clean, path)
	}
	if len(clean) <= limit {
		return clean
	}
	out := make([]string, 0, limit)
	used := map[int]struct{}{}
	for i := 0; i < limit; i++ {
		idx := i * len(clean) / limit
		if _, ok := used[idx]; ok {
			continue
		}
		used[idx] = struct{}{}
		out = append(out, clean[idx])
	}
	return out
}

func mergeSimilar(lists [][]soundcloud.SimilarTrack, limit int) []soundcloud.SimilarTrack {
	if limit < 1 {
		return nil
	}
	seen := map[int64]struct{}{}
	out := make([]soundcloud.SimilarTrack, 0, limit)
	for n := 0; len(out) < limit; n++ {
		added := false
		for _, rows := range lists {
			if n >= len(rows) {
				continue
			}
			track := rows[n]
			if track.ID == 0 {
				continue
			}
			if _, ok := seen[track.ID]; ok {
				continue
			}
			seen[track.ID] = struct{}{}
			out = append(out, track)
			added = true
			if len(out) >= limit {
				break
			}
		}
		if !added {
			break
		}
	}
	return out
}

func discoverID(req ipc.Request) (int64, error) {
	var p struct {
		ID int64 `json:"id"`
	}
	if err := ipc.DecodeParams(req.Params, &p); err != nil {
		return 0, err
	}
	if p.ID == 0 {
		return 0, ipc.ErrInvalidParams("id required")
	}
	return p.ID, nil
}

func (d *Daemon) previewSoundCloud(id int64) (any, error) {
	path := soundcloud.PreviewPath(d.env().CacheDir, id)
	if st, err := os.Stat(path); err == nil && !st.IsDir() && st.Size() > 0 {
		if err := d.playPreview(path); err != nil {
			return nil, err
		}
		return map[string]any{"id": id, "path": path}, nil
	}
	st, err := d.jobs.Start("discover-preview", func(ctx context.Context) error {
		if err := d.runDiscoverPreviewJob(ctx, id); err != nil {
			return err
		}
		path := soundcloud.PreviewPath(d.env().CacheDir, id)
		d.jobs.SetResult(map[string]any{"id": id, "path": path})
		return d.playPreview(path)
	})
	if err := wrapJobErr(err); err != nil {
		return nil, err
	}
	return st, nil
}

func (d *Daemon) playPreview(path string) error {
	if err := d.Actor.PlayDetached(path); err != nil {
		return err
	}
	d.broadcastStateFull()
	return nil
}

func (d *Daemon) runDiscoverPreviewJob(ctx context.Context, id int64) error {
	return d.runWorkerJob(ctx, "discover-preview", strconv.FormatInt(id, 10))
}

func (d *Daemon) runDiscoverKeepJob(ctx context.Context, id int64) error {
	return d.runWorkerJob(ctx, "discover-keep", strconv.FormatInt(id, 10))
}

func (d *Daemon) discoverLookup(path string, id int64) (soundcloud.SimilarResult, bool) {
	d.discoverMu.Lock()
	defer d.discoverMu.Unlock()
	if id == 0 && path != "" {
		id = d.discoverByPath[path]
	}
	if id == 0 {
		return soundcloud.SimilarResult{}, false
	}
	res, ok := d.discoverByID[id]
	return res, ok
}

func (d *Daemon) discoverStore(path string, res soundcloud.SimilarResult) {
	if res.SeedID == 0 {
		return
	}
	d.discoverMu.Lock()
	defer d.discoverMu.Unlock()
	if d.discoverByID == nil {
		d.discoverByID = map[int64]soundcloud.SimilarResult{}
		d.discoverByPath = map[string]int64{}
	}
	d.discoverByID[res.SeedID] = res
	if path != "" {
		d.discoverByPath[path] = res.SeedID
	}
}

func withoutDiscoverPreviews(cacheDir string, paths []string) []string {
	if len(paths) == 0 {
		return paths
	}
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if soundcloud.IsPreviewPath(cacheDir, p) {
			continue
		}
		out = append(out, p)
	}
	if len(out) == len(paths) {
		return paths
	}
	return out
}

func (d *Daemon) discoverDrop(id int64) {
	if id == 0 {
		return
	}
	d.discoverMu.Lock()
	defer d.discoverMu.Unlock()
	for seed, res := range d.discoverByID {
		next := make([]soundcloud.SimilarTrack, 0, len(res.Tracks))
		for _, track := range res.Tracks {
			if track.ID != id {
				next = append(next, track)
			}
		}
		res.Tracks = next
		d.discoverByID[seed] = res
	}
}
