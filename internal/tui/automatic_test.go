package tui

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"spoticow/internal/player"
	"spoticow/internal/testutil"
)

func TestAutomaticLyrics(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	m := &model{ctx: t.Context(), width: 80, height: 20, noColor: true}
	calls := 0
	m.lyrics.HTTP.Transport = testutil.TransportFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		q := req.URL.Query()
		if q.Get("artist_name") != "A & B" || q.Get("duration") != "60" || len(q) != 3 {
			t.Fatalf("query: %v", q)
		}
		var body string
		switch q.Get("track_name") {
		case "Dusk":
			body = `{"trackName":"Dusk","artistName":"A & B","duration":60,"syncedLyrics":"[00:00]Start\n[00:03.50]Middle\n[00:05]End","plainLyrics":"ignore"}`
		case "Morning":
			body = `{"trackName":"Morning","artistName":"A & B","duration":60,"plainLyrics":"Line one\nLine two\u001b"}`
		default:
			t.Fatal("unexpected track")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	s := player.Sample{Playback: player.Playback{Title: "Dusk", Artist: "A & B", Duration: time.Minute, Playing: true}, At: time.Now()}
	load := func() {
		t.Helper()
		cmd := m.receive(s)
		if cmd == nil {
			t.Fatal("no lookup")
		}
		m.Update(cmd())
	}
	load()
	m.Update(pulse(s.At.Add(3500 * time.Millisecond)))
	if !strings.Contains(m.View().Content, "> Middle") {
		t.Fatal(m.View().Content)
	}
	s.Playing = false
	s.Position = 6 * time.Second
	m.Update(s)
	m.Update(pulse(s.At.Add(10 * time.Second)))
	if m.position() != s.Position || !strings.Contains(m.View().Content, "> End") {
		t.Fatal("pause or forward")
	}
	s.Position = time.Second
	m.Update(s)
	if !strings.Contains(m.View().Content, "> Start") {
		t.Fatal("rewind")
	}
	s.Title = "Morning"
	load()
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	screen := m.View().Content
	if strings.Contains(screen, "Line one") || !strings.Contains(screen, "Line two") || !strings.Contains(screen, "unsynced") {
		t.Fatal(screen)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if !strings.Contains(m.View().Content, "Line one") {
		t.Fatal("scroll up")
	}
	s.Title = "Dusk"
	load()
	if calls != 2 || len(m.Lines) != 3 {
		t.Fatal("cache miss", calls)
	}
	m.Update(m.reload(true)())
	if calls != 3 {
		t.Fatal("refresh skipped")
	}
}
