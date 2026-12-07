package ui

import (
	"fmt"
	"time"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/RobertStevenson/eartube/internal/ytdlp"
)

// Menu rows on the home screen that are not playlists.
const (
	menuSubs   = "subscriptions"
	menuOthers = "others"
)

const (
	homeTitle   = "eartube"
	othersTitle = "Other playlists"
)

// YouTube's fixed playlist ids.
const (
	watchLaterID  = "WL"
	savedShortsID = "YS"
	likedID       = "LL"
)

func fixedPlaylist(id, title string) entry {
	return entry{isPlaylist: true, it: ytdlp.Item{ID: id, Title: title,
		URL: "https://www.youtube.com/playlist?list=" + id}}
}

func homeItems() []list.Item {
	return []list.Item{
		entry{isPlaylist: true, menu: menuSubs, it: ytdlp.Item{Title: "Subscriptions"}},
		fixedPlaylist(watchLaterID, "Watch Later"),
		fixedPlaylist(savedShortsID, "Saved Shorts"),
		entry{isPlaylist: true, menu: menuOthers, it: ytdlp.Item{Title: othersTitle}},
	}
}

// otherPlaylists drops the playlists already on the home screen and puts Liked
// videos last.
func otherPlaylists(items []ytdlp.Item) []ytdlp.Item {
	var out, liked []ytdlp.Item
	for _, it := range items {
		switch it.ID {
		case watchLaterID, savedShortsID:
		case likedID:
			liked = append(liked, it)
		default:
			out = append(out, it)
		}
	}
	return append(out, liked...)
}

// loading shows what is being fetched and starts it. A result that arrives
// after you have gone elsewhere is dropped (see loadSeq).
func (m *Model) loading(what string, fetch tea.Cmd) tea.Cmd {
	m.loadSeq++
	m.loadWhat, m.loadSince = what, time.Now()
	seq := m.loadSeq
	return func() tea.Msg {
		msg := fetch().(loadedMsg)
		msg.seq = seq
		return msg
	}
}

// stopLoading forgets any fetch in flight.
func (m *Model) stopLoading() {
	m.loadSeq++
	m.loadWhat = ""
}

func (m *Model) loadingStatus() string {
	return fmt.Sprintf("loading %s... %ds", m.loadWhat, int(time.Since(m.loadSince).Seconds()))
}

// goHome shows the home screen with the cursor on row.
func (m *Model) goHome(row int) tea.Cmd {
	m.stopLoading()
	m.showQueue, m.showDownloads, m.inSubs, m.inOthers = false, false, false, false
	m.list.Title = homeTitle
	m.status = ""
	cmd := m.list.SetItems(m.decorate(homeItems()))
	m.list.Select(row)
	return cmd
}

// showOthers lists the playlists last fetched, with the cursor on row.
func (m *Model) showOthers(row int) tea.Cmd {
	m.showQueue, m.showDownloads, m.inSubs = false, false, false
	m.inOthers = true
	es := make([]list.Item, len(m.others))
	for i, it := range m.others {
		es[i] = entry{it: it, isPlaylist: true}
	}
	m.list.Title = othersTitle
	m.status = fmt.Sprintf("%d playlists · esc back", len(es))
	cmd := m.list.SetItems(m.decorate(es))
	m.list.Select(row)
	return cmd
}

// back goes up one level: from the queue to the list, from one of the other
// playlists to their list, and from anything else to the home screen.
func (m *Model) back() tea.Cmd {
	if m.showQueue {
		return m.toggleQueue()
	}
	if m.list.Title == homeTitle {
		m.stopLoading()
		m.status = ""
		return nil
	}
	if m.fromOthers != "" && !m.inOthers {
		m.stopLoading()
		row := 0
		for i, it := range m.others {
			if it.ID == m.fromOthers {
				row = i
			}
		}
		m.fromOthers = ""
		return m.showOthers(row)
	}
	row := 0
	switch {
	case m.inOthers:
		row = 3
	case m.inSubs:
		row = 0
	case m.openedID == watchLaterID:
		row = 1
	case m.openedID == savedShortsID:
		row = 2
	}
	return m.goHome(row)
}
