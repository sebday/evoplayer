package playlist

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebday/evoplayer/server/library"
)

func TestSyncGenreListsRemovesEmptyAndRewritesCurrent(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "music")
	dbPath := filepath.Join(dir, "library.sqlite3")
	db, err := library.EnsureDB(library.Env{LibraryDB: dbPath, MusicRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	track := filepath.Join(root, "Drum & Bass", "Mixes", "questmix.mp3")
	env := Env{
		Env:         library.Env{MusicRoot: root, LibraryDB: dbPath},
		PlaylistDir: filepath.Join(dir, "playlists"),
	}
	_, err = db.Exec(`INSERT INTO tracks(path, genre, parent_dir, title, liked, mtime, size) VALUES(?, 'Drum & Bass', ?, 'Questmix', 1, 1, 1)`, track, filepath.Dir(track))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(env.PlaylistDir, 0o755); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(env.PlaylistDir, "Dance & EDM.m3u")
	if err := os.WriteFile(stale, []byte("#EXTM3U\n"+track+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	SyncGenreLists(env, "Dance & EDM", "Drum & Bass")

	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("stale playlist still present: %v", err)
	}
	body, err := os.ReadFile(filepath.Join(env.PlaylistDir, "Drum & Bass.m3u"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if !strings.Contains(text, "#EVOPLAYER:genre") || !strings.Contains(text, track) {
		t.Fatalf("genre playlist = %q", text)
	}
}
