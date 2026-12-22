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
		width: 100, height: 30,
		support: tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty},
		Sample:  player.Sample{Playback: player.Playback{ID: "spotify:track:" + testutil.TrackID, Title: "Afternoon Rain", Artist: "Blue Room", Duration: 198 * time.Second, Position: 84 * time.Second, Playing: true}},
		Result:  lyrics.Result{Lines: []lyrics.Line{{At: 0, Text: "Dusk falls on the old platform"}, {At: 10 * time.Second, Text: "Drizzle taps on the train glass"}, {At: 84 * time.Second, Text: "We walk home down the quiet lane"}, {At: 90 * time.Second, Text: "Shop lights begin to glow"}, {At: 95 * time.Second, Text: "The sky holds onto amber"}}},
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
	for _, size := range [][2]int{{100, 30}, {60, 15}, {24, 8}, {6, 3}, {1, 1}} {
		m.width, m.height = size[0], size[1]
		m.Lines[2].Text = "We walk home down the quiet lane"
		rows := strings.Split(ansi.Strip(m.View().Content), "\n")
		if len(rows) != m.height {
			t.Fatal(size, len(rows))
		}
		if m.width >= 60 {
			for _, l := range m.Lines {
				if !strings.Contains(strings.Join(rows, "\n"), l.Text) {
					t.Fatal(size, l.Text)
				}
			}
			if !strings.Contains(rows[m.height/2], "> We walk home") {
				t.Fatal(rows)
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
	first := m.View()
	if len(first.Images) != 1 {
		t.Fatal("missing disc")
	}
	for _, art := range sprites() {
		for _, pic := range art {
			if pic == nil || pic.Bounds().Dx() != 48 || pic.Bounds().Dy() != 48 {
				t.Fatal("invalid PNG")
			}
		}
	}
	m.Update(tea.KeyPressMsg{Code: 'a'})
	cat := m.View()
	if len(cat.Images) != 1 || cat.Images[0].Image == first.Images[0].Image || cat.Content != first.Content {
		t.Fatal("sprite change moved text or failed")
	}
	m.Update(tea.KeyPressMsg{Code: 'a'})
	if len(m.View().Images) != 0 {
		t.Fatal("picture still visible")
	}
	m.art = 0
	m.Playing = false
	m.Update(pulse(time.Now()))
	if m.frame != 0 || m.ticking {
		t.Fatal("animation while paused")
	}
	m.help = true
	if len(m.View().Images) != 0 {
		t.Fatal("overlaid help")
	}
	m.help = false
	m.height = 15
	if len(m.View().Images) != 0 {
		t.Fatal("art displaced lyrics")
	}
	m.height = 30
	for _, p := range []tea.ImageProtocol{tea.ImageProtocolAuto, tea.ImageProtocolHalfBlocks, tea.ImageProtocolSixel} {
		m.Update(tea.ImageSupportMsg{Protocol: p})
		v := m.View()
		if len(v.Images) != 0 || !strings.Contains(v.Content, "We walk home") {
			t.Fatal("missing text fallback", p)
		}
	}
}
