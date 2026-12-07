package ui

import (
	"testing"

	"github.com/RobertStevenson/eartube/internal/player"
)

// queueOf reads the queue and the current position.
func queueOf(a *app) (ids []string, pos int) {
	a.inspect(func(m *Model) {
		for _, it := range m.queue {
			ids = append(ids, it.ID)
		}
		pos = m.qpos
	})
	return ids, pos
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestPreviousGoesBackWhenNearStart(t *testing.T) {
	a := start(t, defaultSource(), nil)
	playFirst(a)
	a.press("n")
	a.waitFor("playing: Episode B")
	a.press("b") // B has barely started, so go back to A
	a.waitFor("playing: Episode A")

	urls := []string{}
	for _, l := range a.pl.loaded() {
		urls = append(urls, l.url)
	}
	if !equal(urls, []string{"https://yt/a", "https://yt/b", "https://yt/a"}) {
		t.Fatalf("loads = %v", urls)
	}
	a.quit()
}

func TestPreviousRestartsWhenPastThreshold(t *testing.T) {
	a := start(t, defaultSource(), nil)
	playFirst(a)
	a.press("n")
	a.waitFor("playing: Episode B")
	a.pl.setStatus(player.Status{Pos: 30, Duration: 600, Speed: 1})
	a.press("b") // 30s in: restart B, don't leave it
	a.waitFor("restarted: Episode B")

	ld := a.pl.loaded()
	if len(ld) != 3 || ld[2].url != "https://yt/b" || ld[2].start != 0 {
		t.Fatalf("loads = %+v, want B restarted from 0", ld)
	}
	a.quit()
}

func TestPreviousAtQueueHeadRestarts(t *testing.T) {
	a := start(t, defaultSource(), nil)
	playFirst(a)
	a.press("b")
	a.waitFor("restarted: Episode A")
	if ld := a.pl.loaded(); len(ld) != 2 || ld[1].url != "https://yt/a" {
		t.Fatalf("loads = %+v", ld)
	}
	a.quit()
}

func TestPreviousWithNothingPlaying(t *testing.T) {
	a := start(t, defaultSource(), nil)
	a.waitFor("Podcasts")
	a.press("b")
	a.waitFor("nothing to go back to")
	if len(a.pl.loaded()) != 0 {
		t.Fatal("nothing should have loaded")
	}
	a.quit()
}

// openQueue plays A (queueing B, C) and switches to the queue view.
func openQueue(a *app) {
	playFirst(a)
	a.press("tab")
	a.waitFor("Queue")
}

func TestReorderCurrentItemKeepsPlaying(t *testing.T) {
	a := start(t, defaultSource(), nil)
	openQueue(a)
	a.press("J") // move A (current) down: B, A, C
	a.press("J") // and again:            B, C, A
	a.quit()
	ids, pos := queueOf(a)
	if !equal(ids, []string{"b", "c", "a"}) || pos != 2 {
		t.Fatalf("queue = %v pos = %d, want [b c a] pos 2 (still pointing at A)", ids, pos)
	}
	if n := len(a.pl.loaded()); n != 1 {
		t.Fatalf("reordering must not restart playback; loads = %d", n)
	}
}

func TestReorderOtherItemAdjustsCurrentMarker(t *testing.T) {
	a := start(t, defaultSource(), nil)
	openQueue(a)
	a.press("down", "down") // cursor on C
	a.press("K")            // A, C, B
	a.press("K")            // swaps with current A: C, A, B
	a.quit()
	ids, pos := queueOf(a)
	if !equal(ids, []string{"c", "a", "b"}) || pos != 1 {
		t.Fatalf("queue = %v pos = %d, want [c a b] pos 1 (A still current)", ids, pos)
	}
}

func TestReorderChangesWhatPlaysNext(t *testing.T) {
	a := start(t, defaultSource(), nil)
	openQueue(a)
	a.press("down", "down", "K") // A, C, B
	a.press("n")
	a.waitFor("playing: Episode C")
	if ld := a.pl.loaded(); ld[len(ld)-1].url != "https://yt/c" {
		t.Fatalf("loads = %+v, want C next", ld)
	}
	a.quit()
}

func TestReorderStopsAtEnds(t *testing.T) {
	a := start(t, defaultSource(), nil)
	openQueue(a)
	a.press("K")                      // first item can't go up
	a.press("down", "down", "J", "J") // last item can't go down
	a.quit()
	ids, pos := queueOf(a)
	if !equal(ids, []string{"a", "b", "c"}) || pos != 0 {
		t.Fatalf("queue = %v pos = %d, want unchanged", ids, pos)
	}
}

func TestReorderIgnoredOutsideQueueView(t *testing.T) {
	a := start(t, defaultSource(), nil)
	playFirst(a)
	a.press("J", "K") // browsing the playlist: must not touch the queue
	a.quit()
	ids, _ := queueOf(a)
	if !equal(ids, []string{"a", "b", "c"}) {
		t.Fatalf("queue = %v", ids)
	}
}
