package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// The now-playing panel is a fixed height, so the list above never jumps. A
// short terminal gets only its title and progress lines, without a border.
const (
	panelRows     = 6 // four lines and the border
	compactRows   = 2
	compactBelowH = 18
)

var panelBox = lipgloss.NewStyle().Border(lipgloss.ASCIIBorder()).Padding(0, 1)

func (m Model) compact() bool { return m.h > 0 && m.h < compactBelowH }

func (m Model) panelHeight() int {
	if m.compact() {
		return compactRows
	}
	return panelRows
}

// textBar draws how much of something is done, in plain characters.
func textBar(done float64, width int) string {
	n := min(max(int(done*float64(width)), 0), width)
	return "[" + strings.Repeat("#", n) + strings.Repeat("-", width-n) + "]"
}

func (m Model) panel() string {
	w := m.w
	if w <= 0 {
		w = 80
	}
	inner := max(w-4, 10)
	lines := m.panelLines(inner)
	if m.compact() {
		return clipWidth(lines[0]+"\n"+lines[2], w)
	}
	for i := range lines {
		lines[i] = clipWidth(lines[i], inner)
	}
	return panelBox.Width(inner + 2).Render(strings.Join(lines, "\n"))
}

// panelLines is title, channel, progress (or what loading is doing) and state.
func (m Model) panelLines(width int) []string {
	st := m.pl.Status()
	it := m.current()
	if it == nil || (st.Idle && !st.Loading) {
		return []string{"Nothing playing", "", "", ""}
	}
	barW := min(max(width-24, 10), 60)

	var progress string
	waited := int(time.Since(m.playStarted).Seconds())
	switch {
	case st.Buffering:
		progress = fmt.Sprintf("Buffering %s %d%%", textBar(float64(st.BufferPct)/100, barW), st.BufferPct)
	case st.Loading && st.SignIn:
		progress = fmt.Sprintf("Needs your sign-in: reading browser cookies... %ds", waited)
	case st.Loading:
		progress = fmt.Sprintf("Loading: finding the audio stream... %ds", waited)
	default:
		done := 0.0
		if st.Duration > 0 {
			done = st.Pos / st.Duration
		}
		progress = fmt.Sprintf("%s  %s / %s", textBar(done, barW), fmtDur(st.Pos), fmtDur(st.Duration))
	}

	state := "playing"
	switch {
	case st.Paused:
		state = "paused"
	case st.Loading || st.Buffering:
		state = "loading"
	}
	state += fmt.Sprintf("  %.2fx", st.Speed)
	if left := len(m.queue) - m.qpos - 1; left > 0 {
		state += fmt.Sprintf("  +%d queued, next: %s", left, plainTitle(m.queue[m.qpos+1].Title))
	}
	return []string{bold.Render(plainTitle(it.Title)), dim.Render(it.Channel), progress, state}
}
