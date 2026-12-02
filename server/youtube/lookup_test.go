package youtube

import "testing"

func TestVideoID(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ", "dQw4w9WgXcQ"},
		{"https://youtu.be/dQw4w9WgXcQ?si=abc", "dQw4w9WgXcQ"},
		{"https://www.youtube.com/shorts/dQw4w9WgXcQ", "dQw4w9WgXcQ"},
		{"https://music.youtube.com/watch?v=dQw4w9WgXcQ&list=PLxxxx", "dQw4w9WgXcQ"},
		{"https://www.youtube.com/playlist?list=PLxxxx", ""},
		{"https://soundcloud.com/artist/track", ""},
	}
	for _, tc := range cases {
		if got := VideoID(tc.raw); got != tc.want {
			t.Fatalf("VideoID(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestPlaylistID(t *testing.T) {
	if got := PlaylistID("https://www.youtube.com/playlist?list=PLxxxx"); got != "PLxxxx" {
		t.Fatalf("playlist id = %q", got)
	}
	if got := PlaylistID("https://www.youtube.com/watch?v=dQw4w9WgXcQ&list=PLxxxx"); got != "" {
		t.Fatalf("video link should not be a playlist, got %q", got)
	}
}

func TestParseYouTubeFlat(t *testing.T) {
	raw := []byte(`{
		"entries": [
			{"id":"abcdefghijk","title":"Heat","uploader":"Alias","duration":90},
			null,
			{"id":"PLxxxx","title":"not a video"},
			{"id":"zzzzzzzzzzz","title":"[Deleted video]"}
		]
	}`)
	clips, trunc, err := parseYouTubeFlat(raw, 10)
	if err != nil {
		t.Fatal(err)
	}
	if trunc {
		t.Fatal("unexpected truncation")
	}
	if len(clips) != 1 {
		t.Fatalf("clips = %#v", clips)
	}
	if clips[0].ID != "abcdefghijk" || clips[0].Artist != "Alias" || clips[0].Title != "Heat" {
		t.Fatalf("clip = %#v", clips[0])
	}
	if clips[0].URL != "https://www.youtube.com/watch?v=abcdefghijk" {
		t.Fatalf("url = %q", clips[0].URL)
	}
	if clips[0].Art == "" {
		t.Fatal("missing art")
	}

	clips, trunc, err = parseYouTubeFlat(raw, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(clips) != 1 || trunc {
		t.Fatalf("limit kept %d trunc=%v", len(clips), trunc)
	}

	raw = []byte(`{"entries":[
		{"id":"abcdefghijk","title":"One","channel":"Alias"},
		{"id":"bcdefghijkl","title":"Two","uploader":"Alias"}
	]}`)
	clips, trunc, err = parseYouTubeFlat(raw, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(clips) != 1 || !trunc || clips[0].Title != "One" || clips[0].Artist != "Alias" {
		t.Fatalf("truncated clips = %#v trunc=%v", clips, trunc)
	}
}

func TestPreviewPath(t *testing.T) {
	if !SafeID("dQw4w9WgXcQ") {
		t.Fatal("expected a normal video id")
	}
	if SafeID("../etc/passwd") || SafeID("abc") || SafeID("has space") {
		t.Fatal("unsafe id accepted")
	}
	got := PreviewPath("/cache", "dQw4w9WgXcQ")
	if got != "/cache/play/dQw4w9WgXcQ.mp3" {
		t.Fatalf("path = %q", got)
	}
}

func TestTaggedNames(t *testing.T) {
	artist, title := taggedNames(ytdlpInfo{ID: "abc", Title: " Heat ", Uploader: "Alias"})
	if artist != "Alias" || title != "Heat" {
		t.Fatalf("names = %q %q", artist, title)
	}
	artist, title = taggedNames(ytdlpInfo{ID: "abc"})
	if artist != "YouTube" || title != "abc" {
		t.Fatalf("fallback names = %q %q", artist, title)
	}
}
