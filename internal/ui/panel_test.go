package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/RobertStevenson/eartube/internal/player"
)

func TestPanelFollowsPlayback(t *testing.T) {
	a := start(t, defaultSource(), nil)
	a.waitFor("Nothing playing")
	playFirst(a)
	set := func(s player.Status) { s.Speed = 1; a.pl.setStatus(s) }

	set(player.Status{Idle: true, Loading: true}) // before mpv has opened anything
	a.waitFor("finding the audio stream... ")
	set(player.Status{Loading: true, SignIn: true})
	a.waitFor("reading browser cookies")
	set(player.Status{Buffering: true, BufferPct: 60})
	a.waitFor("60%")
	set(player.Status{Pos: 150, Duration: 600})
	a.waitFor("2:30 / 10:00")
	a.waitFor("playing  1.00x  +2 queued, next: Episode B")
	set(player.Status{Pos: 150, Duration: 600, Paused: true})
	a.waitFor("paused  1.00x")
	a.quit()
}

func TestSpaceDoesNotRestartATrackThatIsLoading(t *testing.T) {
	a := start(t, defaultSource(), nil)
	playFirst(a)
	a.pl.setStatus(player.Status{Idle: true, Loading: true, Speed: 1})
	a.press(" ", "m") // m's mark shows the space before it was handled
	a.waitFor("✓ Episode A")
	if n := len(a.pl.loaded()); n != 1 {
		t.Fatalf("loads = %d, want 1", n)
	}
	a.quit()
}

func TestAFailedTrackIsReported(t *testing.T) {
	a := start(t, defaultSource(), nil)
	playFirst(a)
	a.pl.ended <- false
	a.waitFor("could not play: Episode A")
	a.quit()
}

func TestScreenFitsTheTerminal(t *testing.T) {
	long := strings.Repeat("a very long title ", 20)
	for _, size := range [][2]int{{120, 40}, {80, 24}, {60, 18}, {80, 14}, {40, 20}} {
		src := defaultSource()
		pl := newFakePlayer()
		m := New(pl, newDB(t), src, Options{})
		m.queue = append(m.queue, vid("a", long), vid("b", long))
		m.qpos = 0
		pl.setStatus(player.Status{Pos: 10, Duration: 600, Speed: 1})
		next, _ := m.Update(windowSize(size[0], size[1]))
		view := next.(Model).View()
		if h := renderedHeight(view, size[0]); h > size[1] {
			t.Errorf("%dx%d: view is %d rows:\n%s", size[0], size[1], h, view)
		}
	}
}

func windowSize(w, h int) tea.WindowSizeMsg { return tea.WindowSizeMsg{Width: w, Height: h} }
