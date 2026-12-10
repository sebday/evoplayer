package library

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sebday/evoplayer/server/paths"
	"github.com/sebday/evoplayer/server/tags"
)

func TestIncomingGenreChoosesFolder(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "Grime"), 0o755); err != nil {
		t.Fatal(err)
	}
	env := Env{MusicRoot: root}
	src := filepath.Join(paths.IncomingDir(root), "Cushy - Ridin Clean.mp3")
	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("not-an-mp3"), 0o644); err != nil {
		t.Fatal(err)
	}

	rows := ListIncoming(env)
	if len(rows) != 1 || rows[0]["needs_genre"] != true {
		t.Fatalf("before genre: %+v", rows)
	}
	if _, err := incomingDest(env, src, tags.ProbeResult{}); err == nil {
		t.Fatal("missing genre imported")
	}

	if _, err := SetIncomingGenre(env, src, "Grime"); err != nil {
		t.Fatal(err)
	}
	dest, err := incomingDest(env, src, tags.ProbeResult{})
	if err != nil {
		t.Fatal(err)
	}
	wantDir := filepath.Join(root, "Grime", "Soundcloud")
	if filepath.Dir(dest) != wantDir || filepath.Ext(dest) != ".mp3" {
		t.Fatalf("dest = %q, want a file in %s", dest, wantDir)
	}
	rows = ListIncoming(env)
	if len(rows) != 1 || rows[0]["needs_genre"] == true || rows[0]["folder"] != "Grime" {
		t.Fatalf("after genre: %+v", rows)
	}
}
