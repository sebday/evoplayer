package soundcloud

import "testing"

func TestDecodeTrackPage(t *testing.T) {
	body := []byte(`{
		"kind": "playlist",
		"track_count": 2,
		"tracks": [
			{"id": 1, "title": "Heat", "permalink_url": "https://soundcloud.com/alias/heat", "duration": 180000, "user": {"username": "Alias"}},
			{"id": 2},
			null
		]
	}`)
	found, next, err := decodeTrackPage(body)
	if err != nil {
		t.Fatal(err)
	}
	if next != "" {
		t.Fatalf("next = %q", next)
	}
	if len(found) != 2 {
		t.Fatalf("found %d tracks", len(found))
	}
	titled := titledTracks(found)
	if len(titled) != 1 || titled[0].Title != "Heat" || titled[0].User.Username != "Alias" {
		t.Fatalf("titled = %#v", titled)
	}
}

func TestFlatSimilar(t *testing.T) {
	row, ok := flatSimilar(ytdlpFlatEntry{
		ID:         "42",
		Title:      "Heat",
		Uploader:   "Alias",
		Duration:   90,
		WebpageURL: "https://soundcloud.com/alias/heat",
		Thumbnail:  "https://i1.sndcdn.com/artworks-abc-t500x500.png",
	})
	if !ok {
		t.Fatal("expected a row")
	}
	if row.ID != 42 || row.Title != "Heat" || row.Artist != "Alias" || row.Permalink == "" {
		t.Fatalf("row = %#v", row)
	}
	if row.Artwork != "https://i1.sndcdn.com/artworks-abc-t300x300.jpg" {
		t.Fatalf("artwork = %q", row.Artwork)
	}
	if _, ok := flatSimilar(ytdlpFlatEntry{ID: "abc", Title: "nope"}); ok {
		t.Fatal("non numeric id should be skipped")
	}
}
