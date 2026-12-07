package ui

import (
	"strings"
	"testing"

	"github.com/RobertStevenson/eartube/internal/ytdlp"
)

func TestHomeOpensItsRows(t *testing.T) {
	src := defaultSource()
	src.byURL["https://www.youtube.com/playlist?list=WL"] = []ytdlp.Item{vid("w", "Later Video")}
	src.byURL["https://www.youtube.com/playlist?list=YS"] = []ytdlp.Item{{ID: "s", Title: "A Short", URL: "https://yt/s"}}
	a := start(t, src, nil)
	a.waitFor("Saved Shorts")
	a.press("enter")
	a.waitFor("New Video One")
	a.press("esc")
	a.waitFor("Watch Later")
	a.press("down", "enter")
	a.waitFor("Later Video")
	a.press("backspace")
	a.waitFor("Saved Shorts")
	a.press("down", "enter") // the cursor came back to Watch Later
	a.waitFor("A Short")
	a.press("esc")
	a.waitFor("Watch Later")
	a.quit()
}

func TestBackFromAnOtherPlaylist(t *testing.T) {
	a := start(t, defaultSource(), nil)
	a.openPlaylist()
	a.press("esc")
	a.waitFor("1 playlists")
	a.press("esc")
	a.waitFor("Saved Shorts")
	a.press("enter") // the cursor is back on Other playlists
	a.waitFor("Podcasts")
	a.quit()
}

func TestOtherPlaylistsOrder(t *testing.T) {
	var got []string
	for _, it := range otherPlaylists([]ytdlp.Item{{ID: "WL"}, {ID: "YS"}, {ID: "LL"}, {ID: "PL1"}, {ID: "PL2"}}) {
		got = append(got, it.ID)
	}
	if strings.Join(got, " ") != "PL1 PL2 LL" {
		t.Fatalf("got %v, want the two home playlists gone and Liked last", got)
	}
}

// A slow list must not take over the screen after you have gone back.
func TestLateResultIsDropped(t *testing.T) {
	m := New(newFakePlayer(), newDB(t), defaultSource(), Options{})
	cmd := m.openSubscriptions()
	m.goHome(0)
	next, _ := m.Update(cmd())
	if title := next.(Model).list.Title; title != homeTitle {
		t.Fatalf("title = %q, want the home screen to stay", title)
	}
}
