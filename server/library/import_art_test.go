package library

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAdoptImportedArtMovesIncomingCache(t *testing.T) {
	root := t.TempDir()
	env := Env{
		MusicRoot:   root,
		ArtDir:      t.TempDir(),
		WaveformDir: t.TempDir(),
		CacheDir:    t.TempDir(),
	}
	from := filepath.Join(root, ".evoplayer", "incoming", "John B - Mix.mp3")
	to := filepath.Join(root, "Drum & Bass", "Mixes", "2026", "john_b-mix.mp3")
	srcArt := artPathTrack(env, from)
	if err := os.MkdirAll(filepath.Dir(srcArt), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(srcArt, []byte("jpeg"), 0o644); err != nil {
		t.Fatal(err)
	}
	srcWave := filepath.Join(env.WaveformDir, CacheKey(root, from)+".json")
	if err := os.WriteFile(srcWave, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	art, wave := adoptImportedArt(env, from, to)
	wantArt := artPathTrack(env, to)
	wantWave := filepath.Join(env.WaveformDir, CacheKey(root, to)+".json")
	if art != wantArt {
		t.Fatalf("art = %q, want %q", art, wantArt)
	}
	if wave != wantWave {
		t.Fatalf("wave = %q, want %q", wave, wantWave)
	}
	if _, err := os.Stat(srcArt); !os.IsNotExist(err) {
		t.Fatalf("incoming art still present: %v", err)
	}
	body, err := os.ReadFile(wantArt)
	if err != nil || string(body) != "jpeg" {
		t.Fatalf("library art = %q, %v", body, err)
	}
}
