package download

import "testing"

func TestClassifyMediaURL(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ", KindYouTube},
		{"https://youtu.be/dQw4w9WgXcQ", KindYouTube},
		{"https://www.youtube.com/shorts/dQw4w9WgXcQ", KindYouTube},
		{"https://music.youtube.com/watch?v=dQw4w9WgXcQ", KindYouTube},
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ&list=PLxxxx", KindYouTube},
		{"https://www.youtube.com/playlist?list=PLxxxx", KindYouTubePlaylist},
		{"https://soundcloud.com/artist/track", KindSCTrack},
		{"https://soundcloud.com/artist/sets/name", KindSCPlaylist},
		{"https://soundcloud.com/you/likes", KindSCLikes},
		{"https://on.soundcloud.com/abc", KindSCShort},
		{"https://open.spotify.com/track/abc", ""},
	}
	for _, tc := range cases {
		if got := ClassifyURL(tc.raw); got != tc.want {
			t.Fatalf("ClassifyURL(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}
