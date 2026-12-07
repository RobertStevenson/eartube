package ui

import (
	"io"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/lipgloss"
)

// rowDelegate is the list's usual row, except that the video being listened to
// is marked and coloured wherever it appears, apart from the cursor.
type rowDelegate struct {
	list.DefaultDelegate
	id    string // the video playing, or "" for none
	queue int    // in the queue view, its row; otherwise -1
}

// A terminal palette colour, so it follows the terminal's theme.
var playingColor = lipgloss.Color("2")

func (d rowDelegate) Render(w io.Writer, l list.Model, index int, item list.Item) {
	base := d.DefaultDelegate
	if e, ok := item.(entry); ok && !e.isPlaylist && d.id != "" && e.it.ID == d.id &&
		(d.queue < 0 || d.queue == index) {
		e.playing = true
		item = e
		s := &base.Styles
		s.NormalTitle = s.NormalTitle.Foreground(playingColor).Bold(true)
		s.NormalDesc = s.NormalDesc.Foreground(playingColor)
		s.SelectedTitle = s.SelectedTitle.Foreground(playingColor).Bold(true)
		s.SelectedDesc = s.SelectedDesc.Foreground(playingColor)
	}
	base.Render(w, l, index, item)
}

// markPlaying tells the list which row is being listened to.
func (m *Model) markPlaying() {
	d := rowDelegate{DefaultDelegate: list.NewDefaultDelegate(), queue: -1}
	if it, st := m.current(), m.pl.Status(); it != nil && (!st.Idle || st.Loading) {
		d.id = it.ID
		if m.showQueue {
			d.queue = m.qpos
		}
	}
	m.list.SetDelegate(d)
}
