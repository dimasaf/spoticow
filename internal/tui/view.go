package tui

import (
	"errors"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"spoticow/internal/lyrics"
	"spoticow/internal/player"
)

func (m *model) showBottomEq() bool {
	return m.Duration > 0 && m.Err == nil && !m.help && m.height >= 7 && m.width >= 20
}

func (m *model) showCow() bool {
	if m.Duration == 0 || m.Err != nil || m.help || m.width < 30 {
		return false
	}
	switch m.art {
	case artCowsay:
		return m.height >= 14
	case artChibi:
		return m.height >= 13
	default:
		return false
	}
}

func (m *model) showArt() bool {
	return m.showCow() || m.showBottomEq()
}

func clock(d time.Duration) string {
	return fmt.Sprintf("%02d:%02d", int(d/time.Minute), int(d/time.Second)%60)
}

func (m *model) status() string {
	switch {
	case errors.Is(m.Err, player.ErrDenied):
		return player.ErrDenied.Error() + " Press r to retry."
	case m.Err != nil:
		return lyrics.Clean(m.Err.Error())
	case m.ID == "" && m.Title == "":
		return "Connecting to Spotify…"
	case m.Duration == 0:
		return "Playback time is not available yet."
	case m.loading:
		return "Loading lyrics…"
	case m.Notice != "":
		return m.Notice
	case m.Title == "" || m.Artist == "":
		return "Waiting for track title and artist to look up lyrics."
	default:
		return "Lyrics not found on LRCLIB. Press r to search again."
	}
}

var (
	viewPlainStyle      = lipgloss.NewStyle()
	viewMutedStyle      = lipgloss.NewStyle().Faint(true)
	viewFocusColorStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.ANSIColor(6))
	viewFocusPlainStyle = lipgloss.NewStyle().Bold(true)
)

func (m *model) View() tea.View {
	v := tea.View{AltScreen: true}
	w, h := m.width, m.height
	if w < 1 || h < 1 {
		return v
	}
	rows := make([]string, h)
	muted := viewMutedStyle
	focus := viewFocusColorStyle
	if m.noColor {
		focus = viewFocusPlainStyle
	}
	put := func(y int, s string, style lipgloss.Style) {
		if y < 0 || y >= h || s == "" {
			return
		}
		s = ansi.Truncate(s, w, "…")
		rows[y] = strings.Repeat(" ", max(0, (w-ansi.StringWidth(s))/2)) + style.Render(s)
	}
	putRaw := func(y int, s string) {
		if y < 0 || y >= h || s == "" {
			return
		}
		s = ansi.Truncate(s, w, "…")
		rows[y] = strings.Repeat(" ", max(0, (w-ansi.StringWidth(s))/2)) + s
	}
	finish := func() tea.View {
		if m.queueOverflow {
			put(h-1, "Queue full. New command dropped.", focus)
		}
		v.Content = strings.Join(rows, "\n")
		return v
	}
	if m.help {
		boxW := min(36, max(20, w-4))
		justify := func(left, right string) string {
			gap := max(1, boxW-ansi.StringWidth(left)-ansi.StringWidth(right))
			return left + strings.Repeat(" ", gap) + right
		}
		help := []string{
			"Spoticow  /  Controls",
			"",
			justify("Space", "Play / pause"),
			justify("← / →", "Back / forward 5s"),
			justify("p / n", "Previous / next"),
			justify("0", "Restart track"),
			justify("a", "Cowsay / chibi / off"),
			justify("r", "Refresh lyrics"),
			justify("?", "Close help"),
			justify("q", "Quit"),
		}
		if m.ID != "" {
			help = append(help, "", justify(strings.TrimPrefix(lyrics.Clean(m.ID), "spotify:track:"), clock(m.Duration)))
		}
		help = append(help, justify("LRCLIB", "↑ ↓ scroll plain lyrics"))
		start := max(0, (h-len(help))/2)
		for i, s := range help {
			style := viewPlainStyle
			if i == 0 {
				style = focus
			} else if i >= 11 {
				style = muted
			}
			put(start+i, s, style)
		}
		return finish()
	}

	pos := m.position()
	top, bottom := 0, h
	if h >= 5 {
		title := "spoticow"
		if m.Title != "" {
			title = m.Title
			if m.Artist != "" {
				title += "  ·  " + m.Artist
			}
		}
		y := 0
		if h >= 18 {
			y = 1
		}
		put(y, title, muted)
		footer := "?  help    q  quit"
		eqWidth := 0
		if m.Duration > 0 {
			n := min(26, max(0, w-27))
			done := min(max(int(int64(n)*int64(pos)/int64(m.Duration)), 0), n)
			timeline := clock(pos) + "  " + strings.Repeat("━", done) + strings.Repeat("─", n-done) + "  " + clock(m.Duration)
			footer = timeline + "    ?"
			if !m.Playing {
				footer = "Paused  " + footer
			}
			eqWidth = min(w-2, ansi.StringWidth(footer))
		}
		put(h-1-y, footer, muted)
		top, bottom = y+1, h-1-y
		if m.showBottomEq() && eqWidth > 0 {
			eqY := bottom - 1
			if h >= 9 {
				eqY = bottom - 2
			}
			putRaw(eqY, renderBottomEqualizer(eqWidth, m.frame, m.Playing, m.noColor))
			bottom = eqY
			if h >= 12 {
				bottom = eqY - 1
			}
		}
	}

	mid := top + (bottom-top)/2
	width := min(68, max(1, w-6))
	wrap := func(s string) []string { return strings.Split(ansi.Wrap(s, width, ""), "\n") }

	if m.Err == nil && len(m.Plain) > 0 {
		if bottom-top >= 3 {
			put(top, "LRCLIB  ·  unsynced  ↑ ↓", muted)
			top++
		}
		y := top
		for _, text := range m.Plain[m.scroll:] {
			for _, part := range wrap(text) {
				put(y, part, viewPlainStyle)
				y++
				if y >= bottom {
					break
				}
			}
			if y >= bottom {
				break
			}
		}
		return finish()
	}

	cowSprite := func() ([]string, bool) {
		if m.art == artChibi {
			return renderChibiCow(m.frame, m.Playing, m.noColor), true
		}
		return renderCowsay(m.frame, m.Playing, m.noColor), false
	}

	if m.Err != nil || len(m.Lines) == 0 {
		if m.Err == nil && m.showCow() {
			msg := m.status()
			if m.Notice == "Instrumental" {
				msg = "~ moomoo~  ♪  (Instrumental)"
			}
			bubbleWidth := min(54, max(14, w-8))
			bubbleLines := strings.Split(ansi.Wrap(msg, bubbleWidth, ""), "\n")
			cow, stem := cowSprite()
			bubble := renderSpeechBubble(bubbleLines, w, stem, m.noColor)
			total := len(bubble) + len(cow)
			start := max(top, top+(bottom-top-total)/2)
			for i, line := range bubble {
				putRaw(start+i, line)
			}
			for i, line := range cow {
				putRaw(start+len(bubble)+i, line)
			}
			return finish()
		}
		text := wrap(m.status())
		start := max(top, mid-len(text)/2)
		for i, t := range text {
			if start+i >= bottom {
				break
			}
			put(start+i, t, focus)
		}
		return finish()
	}

	idx := lyrics.ActiveLine(m.Lines, pos)

	if m.showCow() {
		bubbleWidth := min(54, max(14, w-8))
		var active []string
		if idx >= 0 && m.Lines[idx].Text != "" {
			active = strings.Split(ansi.Wrap(m.Lines[idx].Text, bubbleWidth, ""), "\n")
			if len(active) > 2 {
				active = active[:2]
			}
		} else {
			active = []string{"~ moomoo~  ♪"}
		}
		cow, stem := cowSprite()
		bubble := renderSpeechBubble(active, w, stem, m.noColor)

		var prevLine, nextLine string
		if idx >= 1 {
			prevLine = m.Lines[idx-1].Text
		}
		if idx+1 < len(m.Lines) {
			nextLine = m.Lines[idx+1].Text
		}

		avail := bottom - top
		coreH := len(bubble) + len(cow)
		showPrev := prevLine != "" && avail >= coreH+2
		showNext := nextLine != "" && avail >= coreH+3
		total := coreH
		if showPrev {
			total += 2
		}
		if showNext {
			total += 2
		}

		y := max(top, top+(avail-total)/2)
		if showPrev {
			put(y, prevLine, muted)
			y += 2
		}
		for _, line := range bubble {
			if y < bottom {
				putRaw(y, line)
			}
			y++
		}
		for _, line := range cow {
			if y < bottom {
				putRaw(y, line)
			}
			y++
		}
		if showNext && y+1 < bottom {
			put(y+1, nextLine, muted)
		}
		return finish()
	}

	active := []string{"~ moomoo~  ♪"}
	if idx >= 0 && m.Lines[idx].Text != "" {
		active = wrap(m.Lines[idx].Text)
	}
	if len(active) > bottom-top {
		active = []string{ansi.Truncate(active[0], width, "…")}
	}
	start := max(top, min(mid-len(active)/2, bottom-len(active)))
	for i, s := range active {
		if m.noColor && i == 0 && s != "" && w >= 6 {
			s = "> " + s + "  "
		}
		put(start+i, s, focus)
	}
	gap := 0
	if bottom-top >= 12 {
		gap = 1
	}
	up, down := start-gap, start+len(active)+gap
	for d := 1; d <= 2; d++ {
		var before, after []string
		if idx >= d {
			before = wrap(m.Lines[idx-d].Text)
		}
		if idx+d < len(m.Lines) {
			after = wrap(m.Lines[idx+d].Text)
		}
		if up-len(before) < top || down+len(after) > bottom {
			break
		}
		up -= len(before)
		for i, s := range before {
			put(up+i, s, muted)
		}
		for i, s := range after {
			put(down+i, s, muted)
		}
		down += len(after)
	}
	return finish()
}
