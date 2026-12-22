package tui

import (
	"embed"
	"errors"
	"fmt"
	"image"
	"image/png"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"spoticow/internal/lyrics"
	"spoticow/internal/player"
)

//go:embed assets/*.png
var assets embed.FS

var sprites = sync.OnceValue(func() [2][4]image.Image {
	var frames [2][4]image.Image
	for i, name := range []string{"disc", "cat"} {
		for j := range frames[i] {
			f, err := assets.Open(fmt.Sprintf("assets/%s%d.png", name, j))
			if err != nil {
				continue
			}
			frames[i][j], _ = png.Decode(f)
			f.Close()
		}
	}
	return frames
})

func (m *model) showArt() bool {
	return m.Duration > 0 && m.Err == nil && !m.help && m.art < 2 && m.height >= 26 && m.width >= 36 && m.support.Protocol == tea.ImageProtocolKitty && sprites()[m.art][m.frame] != nil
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

func (m *model) View() tea.View {
	v := tea.View{AltScreen: true}
	w, h := m.width, m.height
	if w < 1 || h < 1 {
		return v
	}
	rows := make([]string, h)
	mid := h / 2
	muted := lipgloss.NewStyle().Faint(true)
	focus := lipgloss.NewStyle().Bold(true)
	if !m.noColor {
		focus = focus.Foreground(lipgloss.ANSIColor(6))
	}
	put := func(y int, s string, style lipgloss.Style) {
		if y < 0 || y >= h || s == "" {
			return
		}
		s = ansi.Truncate(s, w, "…")
		rows[y] = strings.Repeat(" ", max(0, (w-ansi.StringWidth(s))/2)) + style.Render(s)
	}
	finish := func() tea.View {
		if m.queueOverflow {
			put(h-1, "Queue full. New command dropped.", focus)
		}
		v.Content = strings.Join(rows, "\n")
		return v
	}
	if m.help {
		help := []string{"Spoticow  /  Controls", "", "Space    Play / pause", "←   →    Back / forward 5s", "p   n    Previous / next", "0        Restart track", "a        Disc / cat / off", "r        Refresh lyrics", "?        Close help", "q        Quit"}
		if m.ID != "" {
			help = append(help, "", strings.TrimPrefix(lyrics.Clean(m.ID), "spotify:track:")+"  ·  "+clock(m.Duration))
		}
		help = append(help, "LRCLIB  ·  ↑ ↓ scroll plain lyrics")
		if m.support.Protocol != tea.ImageProtocolKitty {
			help = append(help, "Graphics unavailable · text only")
		}
		for i, s := range help {
			style := lipgloss.NewStyle()
			if i == 0 {
				style = focus
			}
			put(max(0, (h-len(help))/2)+i, s, style)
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
		if m.Duration > 0 {
			n := min(26, max(0, w-27))
			done := int(float64(n) * float64(pos) / float64(m.Duration))
			footer = clock(pos) + "  " + strings.Repeat("━", done) + strings.Repeat("─", n-done) + "  " + clock(m.Duration) + "    ?"
			if !m.Playing {
				footer = "Paused  " + footer
			}
		}
		put(h-1-y, footer, muted)
		top, bottom = y+1, h-1-y
	}
	if m.showArt() {
		v.Images = []tea.Image{{Image: sprites()[m.art][m.frame], X: (w - 12) / 2, Y: 3, Width: 12, Height: 4}}
		top = 8
	}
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
				put(y, part, lipgloss.NewStyle())
				y++
				if y >= bottom {
					break
				}
			}
			if y >= bottom {
				break
			}
		}
	} else if m.Err != nil || len(m.Lines) == 0 {
		text := wrap(m.status())
		start := max(top, mid-len(text)/2)
		for i, t := range text {
			if start+i >= bottom {
				break
			}
			put(start+i, t, focus)
		}
	} else {
		idx := lyrics.ActiveLine(m.Lines, pos)
		active := []string{""}
		if idx >= 0 {
			active = wrap(m.Lines[idx].Text)
		}
		if len(active) > bottom-top {
			active = []string{ansi.Truncate(m.Lines[idx].Text, width, "…")}
		}
		start := max(top, min(mid-len(active)/2, bottom-len(active)))
		for i, s := range active {
			if m.noColor && i == 0 && s != "" && w >= 6 {
				s = "> " + s + "  "
			}
			put(start+i, s, focus)
		}
		gap := 0
		if h >= 15 {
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
	}
	return finish()
}
