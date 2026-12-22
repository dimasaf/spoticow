package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"spoticow/internal/lyrics"
	"spoticow/internal/player"
	"spoticow/internal/testutil"
)

func stage() *model {
	return &model{
		width: 60, height: 15,
		Sample: player.Sample{Playback: player.Playback{ID: "spotify:track:" + testutil.TrackID, Title: "Afternoon Rain", Artist: "Blue Room", Duration: 198 * time.Second, Position: 84 * time.Second, Playing: true}},
		Result: lyrics.Result{Lines: []lyrics.Line{{At: 0, Text: "Dusk falls on the old platform"}, {At: 10 * time.Second, Text: "Drizzle taps on the train glass"}, {At: 84 * time.Second, Text: "We walk home down the quiet lane"}, {At: 90 * time.Second, Text: "Shop lights begin to glow"}, {At: 95 * time.Second, Text: "The sky holds onto amber"}}},
	}
}

func TestWebPartialTrack(t *testing.T) {
	m := stage()
	for _, tc := range []struct{ response, want string }{
		{`{"title":"Dusk","durationMS":180000,"positionMS":42000}`, "00:42"},
		{`{"title":"Dusk","id":"spotify:track:` + testutil.TrackID + `"}`, "Playback time"},
	} {
		p, err := player.Decode([]byte(tc.response))
		m.Update(player.Sample{Playback: p, Err: err})
		screen := ansi.Strip(m.View().Content)
		if !strings.Contains(screen, "Dusk") || !strings.Contains(screen, tc.want) || len(m.Lines) != 0 || m.loading {
			t.Fatalf("partial playback kept old lyrics or lost metadata: %s", screen)
		}
	}
}

func TestViewResize(t *testing.T) {
	m := stage()
	m.noColor = true
	for _, size := range [][2]int{{100, 30}, {60, 15}, {44, 14}, {24, 8}, {6, 3}, {1, 1}} {
		m.width, m.height = size[0], size[1]
		m.Lines[2].Text = "We walk home down the quiet lane"
		screen := ansi.Strip(m.View().Content)
		rows := strings.Split(screen, "\n")
		if len(rows) != m.height {
			t.Fatal(size, len(rows))
		}
		if m.width >= 44 && m.height >= 14 {
			if !strings.Contains(screen, "> We walk home") || !strings.Contains(screen, "^__^") {
				t.Fatalf("size %v missing cowsay bubble:\n%s", size, screen)
			}
			if !strings.ContainsAny(screen, "▁▂▃▄▅▆▇█") {
				t.Fatalf("size %v missing bottom equalizer:\n%s", size, screen)
			}
		}
		m.Lines[2].Text = strings.Repeat("音e\u0301", 65)
		for _, row := range strings.Split(m.View().Content, "\n") {
			if ansi.StringWidth(row) > m.width {
				t.Fatal(size, row)
			}
		}
	}
}

func TestGraphics(t *testing.T) {
	m := stage()

	// Default mode: Classic cowsay + speech bubble + bottom equalizer.
	cowsayView := ansi.Strip(m.View().Content)
	if !strings.Contains(cowsayView, "╭") || !strings.Contains(cowsayView, "^__^") || !strings.Contains(cowsayView, "We walk home") || !strings.ContainsAny(cowsayView, "▁▂▃▄▅▆▇█") {
		t.Fatalf("expected cowsay + bubble + equalizer:\n%s", cowsayView)
	}

	// Instrumental gap shows moomoo~ in the speech bubble.
	m.Lines[2].Text = ""
	gapView := ansi.Strip(m.View().Content)
	if !strings.Contains(gapView, "moomoo~") {
		t.Fatalf("expected moomoo~ in instrumental gap:\n%s", gapView)
	}
	m.Lines[2].Text = "We walk home down the quiet lane"

	// Toggle 'a' -> Chibi standing cow + bottom equalizer.
	m.Update(tea.KeyPressMsg{Code: 'a'})
	if m.art != artChibi {
		t.Fatalf("expected artChibi, got %d", m.art)
	}
	chibiView := ansi.Strip(m.View().Content)
	if strings.Contains(chibiView, "^__^") || !strings.Contains(chibiView, "▝▜▄  ▄▛▘") || !strings.Contains(chibiView, "We walk home") || !strings.ContainsAny(chibiView, "▁▂▃▄▅▆▇█") {
		t.Fatalf("expected chibi cow + equalizer:\n%s", chibiView)
	}

	// Toggle 'a' -> Off (lyrics only, bottom equalizer stays).
	m.Update(tea.KeyPressMsg{Code: 'a'})
	if m.art != artOff {
		t.Fatalf("expected artOff, got %d", m.art)
	}
	offView := ansi.Strip(m.View().Content)
	if strings.Contains(offView, "^__^") || strings.Contains(offView, "▝▜▄  ▄▛▘") || strings.Contains(offView, "╭") || !strings.Contains(offView, "We walk home") || !strings.ContainsAny(offView, "▁▂▃▄▅▆▇█") {
		t.Fatalf("expected lyrics + bottom equalizer:\n%s", offView)
	}

	// Wrap back to Cowsay and check paused state (zZz + flat equalizer, no animation tick).
	m.Update(tea.KeyPressMsg{Code: 'a'})
	if m.art != artCowsay {
		t.Fatalf("expected wrap back to artCowsay, got %d", m.art)
	}
	m.Playing = false
	m.Update(pulse(time.Now()))
	if m.frame != 0 || m.ticking {
		t.Fatal("animation while paused")
	}
	pausedView := ansi.Strip(m.View().Content)
	if !strings.Contains(pausedView, "zZz") || !strings.Contains(pausedView, "▁▁▁▁▁") {
		t.Fatalf("expected sleepy cow + flat equalizer when paused:\n%s", pausedView)
	}

	// Help screen hides cow and equalizer cleanly.
	m.Playing = true
	m.help = true
	helpView := ansi.Strip(m.View().Content)
	if strings.Contains(helpView, "^__^") || !strings.Contains(helpView, "Cowsay / chibi / off") {
		t.Fatalf("unexpected help screen:\n%s", helpView)
	}

	// Very short terminal collapses cow while preserving lyrics & equalizer.
	m.help = false
	m.height = 10
	shortView := ansi.Strip(m.View().Content)
	if strings.Contains(shortView, "^__^") || !strings.Contains(shortView, "We walk home") {
		t.Fatalf("short terminal did not collapse cleanly:\n%s", shortView)
	}
}
