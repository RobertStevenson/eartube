package ui

import (
	"strings"
	"testing"

	"github.com/RobertStevenson/eartube/internal/ytdlp"
)

func TestPlainTitle(t *testing.T) {
	for in, want := range map[string]string{
		"":                       "",
		"Plain [4K] title #2":    "Plain [4K] title #2",
		"🔴 LIVE: news 🎉":         "LIVE: news",
		"Beyoncé – Déjà Vu":      "Beyonce - Deja Vu",
		"“Straße” isn’t…":        `"Strasse" isn't...`,
		"𝗕𝗢𝗟𝗗 ｗｉｄｅ":              "BOLD wide",
		"one\ttwo\n three\x1b[m": "one two three[m",
		"🔴🔴🔴":                    noASCII,
		"こんにちは":                  noASCII,
	} {
		if got := plainTitle(in); got != want {
			t.Errorf("plainTitle(%q) = %q, want %q", in, got, want)
		}
	}
}

// Every place a title reaches the screen must show it in ASCII, while what is
// played keeps the original item.
func TestTitlesAreShownAsASCII(t *testing.T) {
	src := defaultSource()
	src.playlists = []ytdlp.Item{{ID: "p", Title: "🎧 Pods", URL: "https://yt/p"}}
	src.byURL = map[string][]ytdlp.Item{"https://yt/p": {
		{ID: "a", Title: "🔴 Alpha", Channel: "c", URL: "https://yt/a"},
		{ID: "b", Title: "Béta 🎉", Channel: "c", URL: "https://yt/b"},
	}}
	a := start(t, src, nil)
	check := func(want string) {
		t.Helper()
		a.waitFor(want)
		a.inspect(func(m *Model) {
			if v := m.View(); strings.ContainsAny(v, "🎧🔴é🎉") {
				t.Errorf("non-ASCII title on screen:\n%s", v)
			}
		})
	}
	a.press("p")
	check("Pods")
	a.press("enter")
	check("Alpha")
	a.press("enter")
	check("playing: Alpha")
	check("1.00x  Alpha")
	a.press("tab")
	check("Queue")
	a.press("i")
	check("Link: ")
	a.quit()
}
