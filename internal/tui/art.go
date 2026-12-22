package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	artCowsay = iota
	artChibi
	artOff
	artModes
)

var blockLevels = []rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

// renderBottomEqualizer renders a 1-row full-width block-graph equalizer that
// matches the width of the playback timeline bar.
func renderBottomEqualizer(width, frame int, playing, noColor bool) string {
	if width <= 0 {
		return ""
	}
	if !playing {
		s := strings.Repeat("▁", width)
		if noColor {
			return s
		}
		return lipgloss.NewStyle().Faint(true).Render(s)
	}

	lowStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#1DB954"))
	highStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#2DD4BF"))

	var out strings.Builder
	for i := range width {
		// Combine two phase-shifted patterns so adjacent bars move organically.
		v := (i*3 + frame*2) % 8
		if (i+frame)%3 == 0 {
			v = 7 - v
		}
		// Gently taper the outer edges so the spectrum peaks near the middle.
		if i == 0 || i == width-1 {
			v = min(v, 3)
		}
		ch := string(blockLevels[v])
		if noColor {
			out.WriteString(ch)
		} else if v >= 5 {
			out.WriteString(highStyle.Render(ch))
		} else {
			out.WriteString(lowStyle.Render(ch))
		}
	}
	return out.String()
}

// renderCowsay returns the classic 5-line animated cowsay mascot.
func renderCowsay(frame int, playing, noColor bool) []string {
	f := frame % 4
	body := lipgloss.NewStyle()
	snout := lipgloss.NewStyle()
	note := lipgloss.NewStyle()
	muted := lipgloss.NewStyle().Faint(true)
	if !noColor {
		body = body.Foreground(lipgloss.Color("#F5F5F0"))
		snout = snout.Foreground(lipgloss.Color("#F5A9B8"))
		note = note.Foreground(lipgloss.Color("#1DB954")).Bold(true)
	}
	r := func(st lipgloss.Style, s string) string {
		if noColor {
			return s
		}
		return st.Render(s)
	}

	var eyes, tail, badge string
	if !playing {
		eyes = "--"
		tail = `)\/\`
		badge = r(muted, " zZz")
	} else {
		switch f {
		case 0:
			eyes = "oo"
			tail = `)\/\`
			badge = r(note, "  ♪ ")
		case 1:
			eyes = "^^"
			tail = `)/\/`
			badge = r(note, "  ♫ ")
		case 2:
			eyes = "oo"
			tail = `)\/\`
			badge = r(note, "  ♫ ")
		default:
			eyes = "oO"
			tail = `)/\/`
			badge = r(note, "  ♪ ")
		}
	}

	return []string{
		r(muted, ` \`) + "   " + r(body, `^__^`) + badge + "        ",
		"  " + r(muted, `\`) + "  " + r(body, "("+eyes+`)`+`\_______`) + "    ",
		"     " + r(snout, `(__)`) + r(body, `\       `+tail) + " ",
		"         " + r(body, `||----w |`) + "    ",
		"         " + r(body, `||     ||`) + "    ",
	}
}

// renderChibiCow returns a compact 4-line standing block-art cow mascot.
func renderChibiCow(frame int, playing, noColor bool) []string {
	f := frame % 4
	body := lipgloss.NewStyle()
	spot := lipgloss.NewStyle()
	snout := lipgloss.NewStyle()
	note := lipgloss.NewStyle()
	muted := lipgloss.NewStyle().Faint(true)
	if !noColor {
		body = body.Foreground(lipgloss.Color("#F5F5F0"))
		spot = spot.Foreground(lipgloss.Color("#4C566A"))
		snout = snout.Foreground(lipgloss.Color("#F5A9B8"))
		note = note.Foreground(lipgloss.Color("#1DB954")).Bold(true)
	}
	r := func(st lipgloss.Style, s string) string {
		if noColor {
			return s
		}
		return st.Render(s)
	}

	var eyes, nose, tail, legs, badge string
	if !playing {
		eyes = "─  ─"
		nose = "(oo)"
		tail = "╰╮"
		legs = "▀   ▀"
		badge = r(muted, "   zZz")
	} else {
		switch f {
		case 0:
			eyes = "•  •"
			nose = "(oo)"
			tail = "╰╮"
			legs = "▀   ▀"
			badge = r(note, "    ♪ ")
		case 1:
			eyes = "◠  ◠"
			nose = "(oO)"
			tail = "╭╯"
			legs = " ▀ ▀ "
			badge = r(note, "    ♫ ")
		case 2:
			eyes = "•  •"
			nose = "(oo)"
			tail = "╰╮"
			legs = "▀   ▀"
			badge = r(note, "    ♫ ")
		default:
			eyes = "◠  ◠"
			nose = "(oo)"
			tail = "╭╯"
			legs = " ▀ ▀ "
			badge = r(note, "    ♪ ")
		}
	}

	return []string{
		r(spot, "▝▜") + r(body, "▄  ▄") + r(spot, "▛▘") + badge + "  ",
		" " + r(body, "▐"+eyes+"▌▄▄▄▄▄▖") + "  ",
		" " + r(body, "▐") + r(snout, nose) + r(body, "▌") + r(spot, "░") + r(body, "██") + r(spot, "░") + r(body, "█"+tail),
		"  " + r(body, "▀▀▀▀ "+legs) + "   ",
	}
}

// renderSpeechBubble wraps lines in a rounded speech bubble pointing down.
func renderSpeechBubble(lines []string, maxWidth int, includeStem, noColor bool) []string {
	if len(lines) == 0 {
		lines = []string{"~ moomoo~  ♪"}
	}
	inner := 0
	for i, l := range lines {
		w := ansi.StringWidth(l)
		if noColor && i == 0 {
			w += 2
		}
		inner = max(inner, w)
	}
	inner = max(inner, 14)
	if maxWidth > 6 {
		inner = min(inner, maxWidth-6)
	}

	border := lipgloss.NewStyle()
	textStyle := lipgloss.NewStyle().Bold(true)
	if !noColor {
		border = border.Foreground(lipgloss.Color("#1DB954"))
		textStyle = textStyle.Foreground(lipgloss.ANSIColor(6))
	}
	b := func(s string) string {
		if noColor {
			return s
		}
		return border.Render(s)
	}

	barWidth := inner + 2
	leftBar := barWidth / 2
	rightBar := barWidth - leftBar - 1

	out := make([]string, 0, len(lines)+3)
	out = append(out, b("╭"+strings.Repeat("─", barWidth)+"╮"))
	for i, l := range lines {
		display := ansi.Truncate(l, inner, "…")
		if noColor && i == 0 && inner >= 4 && ansi.StringWidth(display)+2 <= inner {
			display = "> " + display
		}
		pad := max(0, inner-ansi.StringWidth(display))
		leftPad := pad / 2
		rightPad := pad - leftPad
		content := strings.Repeat(" ", leftPad) + textStyle.Render(display) + strings.Repeat(" ", rightPad)
		out = append(out, b("│")+" "+content+" "+b("│"))
	}
	out = append(out, b("╰"+strings.Repeat("─", leftBar)+"┬"+strings.Repeat("─", rightBar)+"╯"))
	if includeStem {
		out = append(out, b("╲"))
	}
	return out
}
