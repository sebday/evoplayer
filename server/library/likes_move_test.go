package library

import (
	"path/filepath"
	"testing"
)

func TestMoveLikeRewritesIncomingPath(t *testing.T) {
	root := t.TempDir()
	likes := filepath.Join(root, "likes.json")
	env := Env{MusicRoot: root, LikesFile: likes}
	from := filepath.Join(root, ".evoplayer", "incoming", "Artist - Title.mp3")
	to := filepath.Join(root, "Drum & Bass", "Soundcloud", "artist-title.mp3")
	if err := writeJSONAtomic(likes, map[string]any{
		from: map[string]string{"title": "Title", "artist": "Artist"},
	}); err != nil {
		t.Fatal(err)
	}

	ok, err := MoveLike(env, from, to)
	if err != nil || !ok {
		t.Fatalf("MoveLike() = %v, %v", ok, err)
	}
	if isLiked(env, from) || !isLiked(env, to) {
		t.Fatalf("liked from=%v to=%v", isLiked(env, from), isLiked(env, to))
	}

	ok, err = MoveLike(env, from, to)
	if err != nil || !ok {
		t.Fatalf("second MoveLike() = %v, %v", ok, err)
	}
	if !isLiked(env, to) {
		t.Fatal("library path lost its like")
	}
}
