package soundcloud

import (
	"errors"
	"fmt"
	"testing"

	"github.com/sebday/evoplayer/server/ytdlp"
)

func TestPreferYtDlpErrKeepsGeoOverMissingCookies(t *testing.T) {
	geo := fmt.Errorf("yt-dlp: ERROR: This video is not available from your location due to geo restriction")
	cookies := fmt.Errorf("yt-dlp: ERROR: could not find chromium cookies database in \"/home/seb/.config/chromium\"")

	got, stop := preferYtDlpErr(nil, geo)
	if !stop || !isGeoError(got) {
		t.Fatalf("geo = %v stop=%v", got, stop)
	}
	got, stop = preferYtDlpErr(geo, cookies)
	if stop || !isGeoError(got) {
		t.Fatalf("cookies hid geo: %v stop=%v", got, stop)
	}
	got, stop = preferYtDlpErr(cookies, geo)
	if !stop || !isGeoError(got) {
		t.Fatalf("geo after cookies = %v stop=%v", got, stop)
	}
}

func TestPreferYtDlpErrStopsOnDRM(t *testing.T) {
	got, stop := preferYtDlpErr(nil, ytdlp.ErrDRM)
	if !stop || !errors.Is(got, ytdlp.ErrDRM) {
		t.Fatalf("drm = %v stop=%v", got, stop)
	}
}
