package ui

import (
	"testing"

	"github.com/RobertStevenson/eartube/internal/player"
)

func TestThePlayingVideoIsMarked(t *testing.T) {
	a := start(t, defaultSource(), nil)
	playFirst(a)
	a.pl.setStatus(player.Status{Pos: 1, Duration: 600, Speed: 1})
	a.waitFor("> Episode A")
	a.press("down") // the cursor moves; the mark stays with what is playing
	a.waitFor("> Episode A")
	a.press("n")
	a.waitFor("> Episode B")
	a.waitGone("> Episode A")
	a.press("tab")
	a.waitFor("Queue")
	a.waitFor("> Episode B")
	a.pl.setStatus(player.Status{Idle: true, Speed: 1})
	a.waitGone("> Episode B")
	a.quit()
}
