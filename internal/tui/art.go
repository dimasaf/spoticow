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

var (
	blockStrs = [8]string{"▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"}

	eqFaintStyle      = lipgloss.NewStyle().Faint(true)
	eqLowStyle        = lipgloss.NewStyle().Foreground(lipgloss.Color("#1DB954"))
	eqHighStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("#2DD4BF"))
	cowBodyStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("#F5F5F0"))
	cowSpotStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("#4C566A"))
	cowSnoutStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("#F5A9B8"))
	cowNoteStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("#1DB954")).Bold(true)
	cowMutedStyle     = lipgloss.NewStyle().Faint(true)
	bubbleBorderStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#1DB954"))
	bubbleTextColor   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.ANSIColor(6))
	bubbleTextNoColor = lipgloss.NewStyle().Bold(true)
)

func eqLevel(i, width, frame int) int {
	// Combine two phase-shifted patterns so adjacent bars move organically.
	v := (i*3 + frame*2) % 8
	if (i+frame)%3 == 0 {
		v = 7 - v
	}
	// Gently taper the outer edges so the spectrum peaks near the middle.
	if i == 0 || i == width-1 {
		v = min(v, 3)
	}
	return v
}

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
		return eqFaintStyle.Render(s)
	}

	var out strings.Builder
	if noColor {
		out.Grow(width * 3)
		for i := range width {
			out.WriteString(blockStrs[eqLevel(i, width, frame)])
		}
		return out.String()
	}

	out.Grow(width * 6)
	var run strings.Builder
	run.Grow(width * 3)
	runHigh := false
	flush := func() {
		if run.Len() == 0 {
			return
		}
		if runHigh {
			out.WriteString(eqHighStyle.Render(run.String()))
		} else {
			out.WriteString(eqLowStyle.Render(run.String()))
		}
		run.Reset()
	}
	for i := range width {
		v := eqLevel(i, width, frame)
		high := v >= 5
		if run.Len() > 0 && high != runHigh {
			flush()
		}
		runHigh = high
		run.WriteString(blockStrs[v])
	}
	flush()
	return out.String()
}

func styleIf(noColor bool, st lipgloss.Style, s string) string {
	if noColor {
		return s
	}
	return st.Render(s)
}

// renderCowsay returns the classic 5-line animated cowsay mascot.
func renderCowsay(frame int, playing, noColor bool) []string {
	f := frame % 4
	var eyes, tail, badge string
	if !playing {
		eyes = "--"
		tail = `)\/\`
		badge = styleIf(noColor, cowMutedStyle, " zZz")
	} else {
		switch f {
		case 0:
			eyes = "oo"
			tail = `)\/\`
			badge = styleIf(noColor, cowNoteStyle, "  ♪ ")
		case 1:
			eyes = "^^"
			tail = `)/\/`
			badge = styleIf(noColor, cowNoteStyle, "  ♫ ")
		case 2:
			eyes = "oo"
			tail = `)\/\`
			badge = styleIf(noColor, cowNoteStyle, "  ♫ ")
		default:
			eyes = "oO"
			tail = `)/\/`
			badge = styleIf(noColor, cowNoteStyle, "  ♪ ")
		}
	}

	return []string{
		styleIf(noColor, cowMutedStyle, ` \`) + "   " + styleIf(noColor, cowBodyStyle, `^__^`) + badge + "        ",
		"  " + styleIf(noColor, cowMutedStyle, `\`) + "  " + styleIf(noColor, cowBodyStyle, "("+eyes+`)`+`\_______`) + "    ",
		"     " + styleIf(noColor, cowSnoutStyle, `(__)`) + styleIf(noColor, cowBodyStyle, `\       `+tail) + " ",
		"         " + styleIf(noColor, cowBodyStyle, `||----w |`) + "    ",
		"         " + styleIf(noColor, cowBodyStyle, `||     ||`) + "    ",
	}
}

// renderChibiCow returns a compact 4-line standing block-art cow mascot.
func renderChibiCow(frame int, playing, noColor bool) []string {
	f := frame % 4
	var eyes, nose, tail, legs, badge string
	if !playing {
		eyes = "─  ─"
		nose = "(oo)"
		tail = "╰╮"
		legs = "▀   ▀"
		badge = styleIf(noColor, cowMutedStyle, "   zZz")
	} else {
		switch f {
		case 0:
			eyes = "•  •"
			nose = "(oo)"
			tail = "╰╮"
			legs = "▀   ▀"
			badge = styleIf(noColor, cowNoteStyle, "    ♪ ")
		case 1:
			eyes = "◠  ◠"
			nose = "(oO)"
			tail = "╭╯"
			legs = " ▀ ▀ "
			badge = styleIf(noColor, cowNoteStyle, "    ♫ ")
		case 2:
			eyes = "•  •"
			nose = "(oo)"
			tail = "╰╮"
			legs = "▀   ▀"
			badge = styleIf(noColor, cowNoteStyle, "    ♫ ")
		default:
			eyes = "◠  ◠"
			nose = "(oo)"
			tail = "╭╯"
			legs = " ▀ ▀ "
			badge = styleIf(noColor, cowNoteStyle, "    ♪ ")
		}
	}

	return []string{
		styleIf(noColor, cowSpotStyle, "▝▜") + styleIf(noColor, cowBodyStyle, "▄  ▄") + styleIf(noColor, cowSpotStyle, "▛▘") + badge + "  ",
		" " + styleIf(noColor, cowBodyStyle, "▐"+eyes+"▌▄▄▄▄▄▖") + "  ",
		" " + styleIf(noColor, cowBodyStyle, "▐") + styleIf(noColor, cowSnoutStyle, nose) + styleIf(noColor, cowBodyStyle, "▌") + styleIf(noColor, cowSpotStyle, "░") + styleIf(noColor, cowBodyStyle, "██") + styleIf(noColor, cowSpotStyle, "░") + styleIf(noColor, cowBodyStyle, "█"+tail),
		"  " + styleIf(noColor, cowBodyStyle, "▀▀▀▀ "+legs) + "   ",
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

	textStyle := bubbleTextColor
	if noColor {
		textStyle = bubbleTextNoColor
	}

	barWidth := inner + 2
	leftBar := barWidth / 2
	rightBar := barWidth - leftBar - 1

	out := make([]string, 0, len(lines)+3)
	out = append(out, styleIf(noColor, bubbleBorderStyle, "╭"+strings.Repeat("─", barWidth)+"╮"))
	for i, l := range lines {
		display := ansi.Truncate(l, inner, "…")
		if noColor && i == 0 && inner >= 4 && ansi.StringWidth(display)+2 <= inner {
			display = "> " + display
		}
		pad := max(0, inner-ansi.StringWidth(display))
		leftPad := pad / 2
		rightPad := pad - leftPad
		content := strings.Repeat(" ", leftPad) + textStyle.Render(display) + strings.Repeat(" ", rightPad)
		out = append(out, styleIf(noColor, bubbleBorderStyle, "│")+" "+content+" "+styleIf(noColor, bubbleBorderStyle, "│"))
	}
	out = append(out, styleIf(noColor, bubbleBorderStyle, "╰"+strings.Repeat("─", leftBar)+"┬"+strings.Repeat("─", rightBar)+"╯"))
	if includeStem {
		out = append(out, styleIf(noColor, bubbleBorderStyle, "╲"))
	}
	return out
}
