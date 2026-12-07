// Package ui is the Bubble Tea front end.
package ui

import (
	"context"
	"fmt"
	"time"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/RobertStevenson/eartube/internal/store"
	"github.com/RobertStevenson/eartube/internal/ytdlp"
)

type entry struct {
	it         ytdlp.Item
	isPlaylist bool
	menu       string      // a home screen row that is not a playlist
	tr         store.Track // listening state, copied in by Model.decorate
	dl         bool        // downloaded for offline playback
	playing    bool        // being listened to; set only while drawing the row
	saving     bool        // a playlist whose video details are saved (s)
	savedN     int         // a playlist's saved videos, copied in by Model.decorate
}

func (e entry) FilterValue() string { return plainTitle(e.it.Title) }
func (e entry) Title() string {
	title := plainTitle(e.it.Title)
	if e.it.Unavailable {
		return "⊘ " + title
	}
	if e.tr.Played {
		title = "✓ " + title
	}
	if e.playing {
		title = "> " + title
	}
	return title
}
func (e entry) Description() string {
	switch e.menu {
	case menuSubs:
		return "newest from your channels"
	case menuOthers:
		return "the rest, including Liked videos"
	}
	if e.isPlaylist {
		switch {
		case e.saving:
			return fmt.Sprintf("playlist · saving details (%d saved)", e.savedN)
		case e.savedN > 0:
			return fmt.Sprintf("playlist · not saving · %d saved earlier", e.savedN)
		}
		return "playlist"
	}
	if e.it.Unavailable {
		if e.it.Channel == "" {
			return "unavailable · nothing was saved before it went · i for details"
		}
		return fmt.Sprintf("unavailable · %s · %s · i for saved details", e.it.Channel, fmtDur(e.it.Duration))
	}
	d := fmt.Sprintf("%s · %s", e.it.Channel, fmtDur(e.it.Duration))
	if e.it.Channel == "" && e.it.Duration == 0 {
		d = "" // Saved Shorts are listed with a title only
	}
	if e.dl {
		d += " · ↓ downloaded"
	}
	return d
}

// restartThreshold is how far into a track (seconds) "previous" restarts it
// rather than going back to the prior queue item.
const restartThreshold = 3

// lookaheadAfter is how far into a track (seconds) we wait before resolving the
// next queued track's stream, so the lookup doesn't compete with starting up.
const lookaheadAfter = 2

// hoverDelay is how long the cursor must rest on a video before we resolve its
// stream speculatively. It keeps scrolling through a list from triggering a
// yt-dlp run per row.
const hoverDelay = 300 * time.Millisecond

// resolvedTTL is how long a pre-resolved stream URL is trusted. YouTube's
// expire after hours; this is deliberately well inside that.
const resolvedTTL = time.Hour

// finishedWithin marks a track played when this close to the end (seconds).
const finishedWithin = 15

type loadedMsg struct {
	items      []ytdlp.Item
	playlist   *ytdlp.Item // set when items are one playlist's videos
	isPlaylist bool
	title      string
	subs       bool // set when items are the subscriptions feed
	err        error
	seq        int // which request this answers; see Model.loading
}
type tickMsg time.Time
type endedMsg struct{ eof bool }

// hoverMsg fires hoverDelay after the selection moved onto video id.
type hoverMsg struct{ id string }

// resolvedMsg carries the result of a background lookahead resolve.
type resolvedMsg struct {
	id, stream string
	err        error
}

// resolvedURL is one entry of the lookahead cache.
type resolvedURL struct {
	stream  string
	at      time.Time
	pending bool // lookup in flight
	failed  bool // lookup failed; don't retry, just load normally
}

// usable reports whether the cached stream can be handed to the player.
func (r resolvedURL) usable(now time.Time) bool {
	return !r.pending && !r.failed && r.stream != "" && now.Sub(r.at) < resolvedTTL
}

func waitEnded(p Player) tea.Cmd {
	return func() tea.Msg { return endedMsg{eof: <-p.Done()} }
}

type Model struct {
	yt    Source
	pl    Player
	db    *store.Store
	state map[string]store.Track // in-memory mirror of the tracks table
	dl    dlState
	opts  Options
	set   settingsState
	help  helpState
	arch  archState
	info  infoState
	// resolved caches stream URLs found ahead of time, by video ID.
	resolved map[string]resolvedURL
	hoverID  string // the video the cursor was last seen on, for debouncing
	list     list.Model
	input    textinput.Model
	typing   bool
	status   string
	w, h     int

	queue []ytdlp.Item // upcoming and current items
	qpos  int          // index of the current item in queue; -1 when nothing is playing

	showQueue     bool
	showDownloads bool        // the list is the Downloaded view, rebuilt as downloads change
	browseItems   []list.Item // list contents saved while the queue view is open
	browseTitle   string
	inSubs        bool // the list is the subscriptions feed (f)

	inOthers   bool         // the list is the other playlists
	others     []ytdlp.Item // the other playlists, as last fetched
	fromOthers string       // id of the other playlist being viewed
	openedID   string       // id of the playlist last opened
	loadSeq    int
	loadWhat   string // what is being fetched; empty when nothing is
	loadSince  time.Time

	playStarted time.Time // when the current track was asked for
}

func New(p Player, db *store.Store, src Source, opts Options) Model {
	l := list.New(nil, list.NewDefaultDelegate(), 0, 0)
	l.Title = homeTitle
	l.SetShowHelp(false)
	l.SetShowStatusBar(false)
	in := textinput.New()
	in.Prompt = "search: "
	m := Model{yt: src, pl: p, db: db, list: l, input: in, qpos: -1,
		state:    map[string]store.Track{},
		resolved: map[string]resolvedURL{},
		dl:       newDLState(opts, db),
		arch:     newArchState(),
		opts:     opts,
		status:   "enter opens · / search · esc goes back"}
	if st, err := db.All(); err == nil {
		m.state = st
	}
	m.refreshOffer()
	m.set.hint = len(m.set.offer) > 0
	if m.set.hint {
		m.status = fmt.Sprintf("%d newer setting(s) missing from your config file: press c", len(m.set.offer))
	}
	m.list.SetItems(m.decorate(homeItems()))
	return m
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(tick(), waitEnded(m.pl))
}

func tick() tea.Cmd {
	return tea.Tick(500*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m Model) fetchPlaylists() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		items, err := m.yt.Playlists(ctx)
		return loadedMsg{items: items, isPlaylist: true, title: othersTitle, err: err}
	}
}

func (m Model) fetchSearch(q string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		items, err := m.yt.Search(ctx, q, 25)
		return loadedMsg{items: items, title: "Search: " + q, err: err}
	}
}

func (m Model) fetchPlaylist(e entry) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		items, err := m.yt.Playlist(ctx, e.it.URL)
		pl := e.it
		return loadedMsg{items: items, playlist: &pl, title: plainTitle(e.it.Title), err: err}
	}
}

// Update handles a message, then starts a lookahead resolve if one is due.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	nm, cmd := m.update(msg)
	mm := nm.(Model)
	// A count of the four home rows is only noise.
	mm.list.SetShowStatusBar(mm.list.Title != homeTitle)
	mm.markPlaying()
	if la := mm.lookahead(); la != nil {
		cmd = tea.Batch(cmd, la)
	}
	if w := mm.watchSelection(); w != nil {
		cmd = tea.Batch(cmd, w)
	}
	return mm, cmd
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case resolvedMsg:
		m.resolved[msg.id] = resolvedURL{stream: msg.stream, at: time.Now(), failed: msg.err != nil}
		return m, nil

	case dlDoneMsg:
		return m, m.onDownloadDone(msg)

	case archDoneMsg:
		return m, m.onDetailsDone(msg)

	case sweepPlaylistMsg:
		return m, m.onSweepPlaylist(msg)

	case EditorDoneMsg:
		m.editorClosed(msg)
		return m, nil

	case hoverMsg:
		// Only resolve if the cursor is still resting on that video.
		if e, ok := m.list.SelectedItem().(entry); ok && !e.isPlaylist && e.it.ID == msg.id {
			return m, m.resolveCmd(e.it)
		}
		return m, nil

	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.list.SetSize(m.w, m.bodyHeight()) // status, now-playing, and the wrapped help footer
		return m, nil

	case tickMsg:
		return m, tick()

	case endedMsg:
		if msg.eof && m.current() != nil {
			m.setPlayed(m.current().ID, true)
		}
		var failed string
		if !msg.eof && m.current() != nil {
			failed = "could not play: " + plainTitle(m.current().Title)
		}
		cmd := tea.Batch(m.advance(), m.refreshList(), waitEnded(m.pl))
		if failed != "" {
			m.status = failed
		}
		return m, cmd

	case loadedMsg:
		if msg.seq != m.loadSeq {
			return m, nil // you have gone elsewhere since asking
		}
		m.loadWhat = ""
		if msg.err != nil {
			m.status = "error: " + msg.err.Error()
			if len(m.dl.files) > 0 {
				m.status = "offline? press o for your downloaded videos · " + m.status
			}
			return m, nil
		}
		if msg.isPlaylist {
			m.others, m.fromOthers = otherPlaylists(msg.items), ""
			return m, m.showOthers(0)
		}
		m.showDownloads, m.inOthers = false, false
		m.inSubs = msg.subs
		m.openedID = ""
		if msg.playlist != nil {
			m.openedID = msg.playlist.ID
		}
		var archCmd tea.Cmd
		if msg.playlist != nil {
			msg.items, archCmd = m.recordPlaylist(*msg.playlist, msg.items)
		}
		m.learnMetadata(msg.items)
		es := make([]list.Item, len(msg.items))
		for i, it := range msg.items {
			es[i] = entry{it: it, tr: m.state[it.ID], dl: m.hasDownload(it.ID)}
		}
		m.showQueue = false
		m.list.Title = msg.title
		m.status = fmt.Sprintf("%d items", len(es))
		if msg.subs {
			m.status += " · r refresh"
		}
		if m.set.hint {
			m.status += fmt.Sprintf(" · %d newer setting(s) missing from your config file: press c", len(m.set.offer))
		}
		cmd := m.list.SetItems(m.decorate(es))
		m.list.Select(0) // a refreshed feed starts again at its newest
		return m, tea.Batch(cmd, archCmd)

	case tea.KeyMsg:
		if m.typing {
			switch msg.String() {
			case "enter":
				m.typing = false
				m.input.Blur()
				q := m.input.Value()
				m.fromOthers = ""
				return m, m.loading("search results", m.fetchSearch(q))
			case "esc":
				m.typing = false
				m.input.Blur()
				return m, nil
			}
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			return m, cmd
		}
		if handled, cmd := m.settingsKey(msg.String()); handled {
			return m, cmd
		}
		if handled, cmd := m.helpKey(msg.String()); handled {
			return m, cmd
		}
		if handled, cmd := m.infoKey(msg.String()); handled {
			return m, cmd
		}
		if handled, cmd := m.forgetKey(msg.String()); handled {
			return m, cmd
		}
		switch msg.String() {
		case "ctrl+c", "q":
			m.cancelDownloads()
			m.arch.cancel()
			m.markIfFinished()
			return m, tea.Quit
		case "/":
			m.typing = true
			m.input.SetValue("")
			return m, m.input.Focus()
		case "p":
			return m, m.loading("your playlists", m.fetchPlaylists())
		case "esc", "backspace":
			return m, m.back()
		case "f":
			return m, m.openSubscriptions()
		case "r":
			return m, m.refreshSubscriptions()
		case "enter":
			e, ok := m.list.SelectedItem().(entry)
			if !ok {
				return m, nil
			}
			switch {
			case e.menu == menuSubs:
				return m, m.openSubscriptions()
			case e.menu == menuOthers && m.others != nil:
				return m, m.showOthers(0)
			case e.menu == menuOthers:
				return m, m.loading("your playlists", m.fetchPlaylists())
			}
			if e.isPlaylist {
				m.fromOthers = ""
				if m.inOthers {
					m.fromOthers = e.it.ID
				}
				return m, m.loading(plainTitle(e.it.Title), m.fetchPlaylist(e))
			}
			if e.it.Unavailable {
				return m, m.openInfo() // it cannot play; say what it was
			}
			m.markIfFinished() // before the queue changes under qpos
			if m.showQueue {
				m.playAt(m.list.Index())
				return m, m.refreshList()
			}
			// Play from here and queue the rest of the list after it.
			m.queue = m.queue[:0]
			for _, li := range m.list.Items()[m.list.Index():] {
				if it := li.(entry).it; !it.Unavailable {
					m.queue = append(m.queue, it)
				}
			}
			m.playAt(0)
			return m, m.refreshList()
		case "a":
			if e, ok := m.list.SelectedItem().(entry); ok && !e.isPlaylist && !m.showQueue {
				if e.it.Unavailable {
					m.status = "no longer on YouTube, so it cannot be queued: i shows what it was"
					return m, nil
				}
				m.queue = append(m.queue, e.it)
				m.status = fmt.Sprintf("queued (%d in queue)", len(m.queue))
				m.startIfIdle()
			}
			return m, nil
		case "A":
			if !m.showQueue {
				for _, li := range m.list.Items() {
					if e := li.(entry); !e.isPlaylist && !e.it.Unavailable {
						m.queue = append(m.queue, e.it)
					}
				}
				m.status = fmt.Sprintf("queued all (%d in queue)", len(m.queue))
				m.startIfIdle()
			}
			return m, nil
		case "n":
			m.markIfFinished()
			return m, tea.Batch(m.advance(), m.refreshList())
		case "b":
			return m, m.previous()
		case "K", "J":
			if m.showQueue {
				d := -1
				if msg.String() == "J" {
					d = 1
				}
				m.moveQueueItem(d)
			}
			return m, nil
		case "o":
			return m, m.openDownloads()
		case "d":
			e, ok := m.list.SelectedItem().(entry)
			switch {
			case !ok:
			case e.isPlaylist:
				m.status = "open the playlist first: d downloads one video, D the whole list"
			case e.it.Unavailable:
				m.status = "no longer on YouTube, so it cannot be downloaded: i shows what it was"
			default:
				return m, m.requestDownload([]ytdlp.Item{e.it})
			}
			return m, nil
		case "D":
			var items []ytdlp.Item
			for _, li := range m.list.Items() {
				if e := li.(entry); !e.isPlaylist && !e.it.Unavailable {
					items = append(items, e.it)
				}
			}
			return m, m.requestDownload(items)
		case "X":
			if e, ok := m.list.SelectedItem().(entry); ok && !e.isPlaylist {
				if m.hasDownload(e.it.ID) {
					m.removeDownload(e.it.ID)
					m.status = "removed download: " + plainTitle(e.it.Title)
					return m, m.refreshList()
				}
				m.status = "not downloaded: " + plainTitle(e.it.Title)
			}
			return m, nil
		case "m":
			if e, ok := m.list.SelectedItem().(entry); ok && !e.isPlaylist {
				m.setPlayed(e.it.ID, !e.tr.Played)
				return m, m.refreshList()
			}
			return m, nil
		case "x":
			if m.showQueue && m.list.Index() != m.qpos {
				i := m.list.Index()
				m.queue = append(m.queue[:i], m.queue[i+1:]...)
				if i < m.qpos {
					m.qpos--
				}
				return m, m.refreshQueueView()
			}
			return m, nil
		case "i":
			return m, m.openInfo()
		case "I":
			return m, m.startSweep()
		case "s":
			return m, m.toggleSaving()
		case "tab":
			return m, m.toggleQueue()
		case " ":
			if st := m.pl.Status(); st.Idle && !st.Loading && m.qpos >= 0 && m.qpos < len(m.queue) {
				m.playAt(m.qpos) // the queue has ended: play its last item again
				return m, m.refreshList()
			}
			m.pl.TogglePause()
			return m, nil
		case "left":
			m.pl.Seek(-10)
			return m, nil
		case "right":
			m.pl.Seek(10)
			return m, nil
		case "[":
			m.pl.AddSpeed(-0.25)
			return m, nil
		case "]":
			m.pl.AddSpeed(0.25)
			return m, nil
		}
	}
	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

// current is the queue item being played, or nil.
func (m *Model) current() *ytdlp.Item {
	if m.qpos < 0 || m.qpos >= len(m.queue) {
		return nil
	}
	return &m.queue[m.qpos]
}

// playAt starts queue[i] from the beginning.
func (m *Model) playAt(i int) {
	if i < 0 || i >= len(m.queue) {
		return
	}
	m.qpos = i
	it := m.queue[i]
	m.loadTrack(it)
	m.status = "playing: " + plainTitle(it.Title)
}

// loadTrack starts it, preferring a downloaded file, then a pre-resolved
// stream, then the normal lookup.
func (m *Model) loadTrack(it ytdlp.Item) {
	m.playStarted = time.Now()
	if path, ok := m.localFile(it.ID); ok {
		m.touchDownload(it.ID)
		m.pl.LoadFile(it.URL, path, 0)
		return
	}
	if r := m.resolved[it.ID]; r.usable(time.Now()) {
		delete(m.resolved, it.ID) // single use; a later replay resolves afresh
		m.pl.LoadResolved(it.URL, r.stream, 0)
		return
	}
	m.pl.Load(it.URL, 0)
}

// lookahead resolves the next queued track's stream in the background once the
// current one is well underway, so auto-advance and "next" start instantly.
func (m *Model) lookahead() tea.Cmd {
	if m.qpos < 0 || m.qpos+1 >= len(m.queue) {
		return nil
	}
	if st := m.pl.Status(); st.Idle || st.Pos < lookaheadAfter {
		return nil
	}
	return m.resolveCmd(m.queue[m.qpos+1])
}

// watchSelection notices the cursor landing on a new video and, after it has
// rested there for hoverDelay, asks for that video to be resolved (hoverMsg).
func (m *Model) watchSelection() tea.Cmd {
	e, ok := m.list.SelectedItem().(entry)
	if !ok || e.isPlaylist || e.it.Unavailable {
		m.hoverID = ""
		return nil
	}
	if e.it.ID == m.hoverID {
		return nil
	}
	m.hoverID = e.it.ID
	id := e.it.ID
	return tea.Tick(hoverDelay, func(time.Time) tea.Msg { return hoverMsg{id: id} })
}

// resolveCmd starts a background stream lookup for it, unless one is already
// cached, in flight, or has already failed. Videos that need a sign-in fail
// here, which just means they load the normal way.
func (m *Model) resolveCmd(it ytdlp.Item) tea.Cmd {
	if m.hasDownload(it.ID) {
		return nil // plays from disk; nothing to look up
	}
	now := time.Now()
	if r, ok := m.resolved[it.ID]; ok && (r.pending || r.failed || now.Sub(r.at) < resolvedTTL) {
		return nil
	}
	for id, r := range m.resolved { // drop expired entries so the cache stays small
		if !r.pending && now.Sub(r.at) >= resolvedTTL {
			delete(m.resolved, id)
		}
	}
	m.resolved[it.ID] = resolvedURL{pending: true, at: now}
	src := m.yt
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		stream, err := src.Resolve(ctx, it.URL)
		return resolvedMsg{id: it.ID, stream: stream, err: err}
	}
}

// markIfFinished marks the current track played if it is left near its end. It
// must run before the queue or qpos change.
func (m *Model) markIfFinished() {
	it, st := m.current(), m.pl.Status()
	if it == nil || st.Idle || st.Pos <= 0 || st.Duration <= 0 {
		return
	}
	if st.Duration-st.Pos < finishedWithin {
		m.setPlayed(it.ID, true)
	}
}

func (m *Model) setPlayed(id string, played bool) {
	if err := m.db.SetPlayed(id, played); err != nil {
		m.status = "save failed: " + err.Error()
		return
	}
	m.state[id] = store.Track{Played: played}
	if played && m.dl.opts.DeletePlayed && m.hasDownload(id) {
		m.removeDownload(id)
	}
}

// decorate refreshes each entry's listening state from m.state.
func (m *Model) decorate(items []list.Item) []list.Item {
	out := make([]list.Item, len(items))
	var saving map[string]bool
	var counts map[string]int
	for i, li := range items {
		e := li.(entry)
		e.tr = m.state[e.it.ID]
		e.dl = m.hasDownload(e.it.ID)
		if e.isPlaylist && e.menu == "" {
			if saving == nil {
				saving, counts = m.playlistMarks()
			}
			e.saving, e.savedN = saving[e.it.ID], counts[e.it.ID]
		}
		out[i] = e
	}
	return out
}

// refreshList redraws the visible list after state changes, keeping the cursor.
func (m *Model) refreshList() tea.Cmd {
	idx := m.list.Index()
	if m.showDownloads && !m.showQueue {
		return m.rebuildDownloads(idx) // deleted downloads must disappear from the view
	}
	cmd := m.list.SetItems(m.decorate(m.list.Items()))
	m.list.Select(idx)
	return cmd
}

// startIfIdle begins playback when something is queued but nothing is playing.
func (m *Model) startIfIdle() {
	if m.qpos < 0 && len(m.queue) > 0 {
		m.playAt(0)
	}
}

// advance moves to the next queued item, or stops at the end of the queue.
func (m *Model) advance() tea.Cmd {
	if m.qpos+1 < len(m.queue) {
		m.playAt(m.qpos + 1)
	} else {
		m.status = "end of queue"
	}
	return m.refreshQueueView()
}

// previous restarts the current track if we are a few seconds in (or at the
// head of the queue); otherwise it goes back one item.
func (m *Model) previous() tea.Cmd {
	cur := m.current()
	if cur == nil {
		m.status = "nothing to go back to"
		return nil
	}
	if m.pl.Status().Pos > restartThreshold || m.qpos == 0 {
		m.loadTrack(*cur)
		m.status = "restarted: " + plainTitle(cur.Title)
	} else {
		m.markIfFinished()
		m.playAt(m.qpos - 1)
	}
	return tea.Batch(m.refreshQueueView(), m.refreshList())
}

// moveQueueItem swaps the selected queue item with its neighbour (d = -1 up,
// +1 down) and keeps the cursor and the "current track" marker on the right
// items.
func (m *Model) moveQueueItem(d int) {
	i, j := m.list.Index(), m.list.Index()+d
	if j < 0 || j >= len(m.queue) {
		return
	}
	m.queue[i], m.queue[j] = m.queue[j], m.queue[i]
	switch m.qpos {
	case i:
		m.qpos = j
	case j:
		m.qpos = i
	}
	m.list.SetItems(m.queueItems())
	m.list.Select(j)
}

func (m *Model) queueItems() []list.Item {
	items := make([]list.Item, len(m.queue))
	for i, it := range m.queue {
		items[i] = entry{it: it, tr: m.state[it.ID], dl: m.hasDownload(it.ID)}
	}
	return items
}

func (m *Model) refreshQueueView() tea.Cmd {
	if !m.showQueue {
		return nil
	}
	idx := m.list.Index()
	cmd := m.list.SetItems(m.queueItems())
	m.list.Select(idx)
	return cmd
}

func (m *Model) toggleQueue() tea.Cmd {
	if m.showQueue {
		m.showQueue = false
		if m.showDownloads {
			return m.rebuildDownloads(0)
		}
		m.list.Title = m.browseTitle
		return m.list.SetItems(m.decorate(m.browseItems))
	}
	m.showQueue = true
	m.browseItems, m.browseTitle = m.list.Items(), m.list.Title
	m.list.Title = "Queue"
	cmd := m.list.SetItems(m.queueItems())
	if m.qpos >= 0 {
		m.list.Select(m.qpos)
	}
	return cmd
}

var dim = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))

func (m Model) View() string {
	top := m.status
	if m.loadWhat != "" {
		top = m.loadingStatus()
	}
	if m.typing {
		top = m.input.View()
	}
	if m.arch.forget != nil {
		top = m.arch.forgetQ
	}
	if d := m.downloadStatus(); d != "" {
		top += "   " + d
	}
	if a := m.archiveStatus(); a != "" {
		top += "   " + a
	}
	top = clipWidth(top, m.w)
	body := m.list.View()
	switch {
	case m.set.open:
		body = m.settingsPanel(m.bodyHeight())
	case m.help.open:
		body = m.helpPanel()
	case m.info.open:
		body = m.infoPanel()
	}
	return top + "\n" + body + "\n" + m.panel() + "\n" + m.renderHelp()
}

func (m Model) helpText() string {
	help := "enter open · space pause · esc back · / search · c settings · ? keys · q quit"
	if m.opts.Downloads {
		help = "d download · " + help
	}
	return help
}

func (m Model) renderHelp() string { return dim.Width(max(m.w, 20)).Render(m.helpText()) }

// helpHeight is how many lines the help footer takes at the current width, so
// the list can be sized to leave exactly that much room.
func (m Model) helpHeight() int { return lipgloss.Height(m.renderHelp()) }

func fmtDur(s float64) string {
	if s <= 0 {
		return "--:--"
	}
	t := int(s)
	if t >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", t/3600, t/60%60, t%60)
	}
	return fmt.Sprintf("%d:%02d", t/60, t%60)
}
