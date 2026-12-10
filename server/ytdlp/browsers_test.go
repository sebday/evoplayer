package ytdlp

import (
	"reflect"
	"testing"
)

func TestSelectBrowsersSkipsMissingCookieDB(t *testing.T) {
	got := selectBrowsers([]string{"", "brave", "chromium", "brave"}, func(name string) bool {
		return name == "brave"
	})
	want := []string{"", "brave"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("selectBrowsers() = %#v, want %#v", got, want)
	}
}

func TestSelectBrowsersKeepsNoCookiesWhenNoneInstalled(t *testing.T) {
	got := selectBrowsers([]string{"chromium", "", "brave"}, func(string) bool { return false })
	if len(got) != 1 || got[0] != "" {
		t.Fatalf("selectBrowsers() = %#v, want [\"\"]", got)
	}
}
