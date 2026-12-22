package tui

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"spoticow/internal/lyrics"
	"spoticow/internal/player"
	"spoticow/internal/testutil"
)

func TestModelTimeline(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	m := &model{ctx: t.Context()}
	m.lyrics.HTTP.Transport = testutil.TransportFunc(func(*http.Request) (*http.Response, error) {
		body := `{"trackName":"Rain","artistName":"Band","duration":60,"syncedLyrics":"[00:00]First\n[00:01]Second\n[00:02]Third\n[00:03]Fourth\n[00:04]Fifth\n[00:05]Sixth"}`
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	start := time.Unix(1000, 0)
	s := player.Sample{Playback: player.Playback{ID: "spotify:track:" + testutil.TrackID, Title: "Rain", Artist: "Band", Duration: time.Minute, Playing: true}, At: start}
	_, load := m.Update(s)
	m.Update(load())
	for i := 1; i <= 5; i++ {
		m.Update(pulse(start.Add(time.Duration(i) * time.Second)))
		if got := lyrics.ActiveLine(m.Lines, m.position()); got != i {
			t.Fatalf("at %d: line %d", i, got)
		}
	}
	s.Playing = false
	s.Position = time.Second
	s.At = start.Add(6 * time.Second)
	m.Update(s)
	m.Update(pulse(start.Add(7 * time.Second)))
	if m.position() != time.Second || m.ticking {
		t.Fatal("paused clock advanced")
	}
	s.Playing = true
	s.Position = 4 * time.Second
	m.Update(s)
	if lyrics.ActiveLine(m.Lines, m.position()) != 4 {
		t.Fatal("seek not applied")
	}
	m.Update(player.Sample{Err: player.ErrClosed})
	if len(m.Lines) > 0 || m.ID != "" {
		t.Fatal("stale lyrics after disconnect")
	}
}

func TestModelLateResponse(t *testing.T) {
	m := &model{ctx: t.Context()}
	for _, id := range []string{"A", "B", "A"} {
		m.Update(player.Sample{Playback: player.Playback{ID: id, Title: id, Artist: "Artist", Duration: time.Minute}})
	}
	m.Update(lyrics.Result{Generation: 1, Lines: []lyrics.Line{{At: 0, Text: "stale"}}})
	if len(m.Lines) != 0 || !m.loading {
		t.Fatal("accepted outdated first A")
	}
	m.Update(lyrics.Result{Generation: 3, Lines: []lyrics.Line{{At: 0, Text: "current"}}})
	if m.loading || m.Lines[0].Text != "current" {
		t.Fatal("missing current A")
	}
}

func TestControlQueueOverflow(t *testing.T) {
	m := &model{ctx: t.Context(), busy: true, width: 64, height: 12}
	var got, want []string
	m.player = func(_ context.Context, action string) (player.Playback, error) {
		got = append(got, action)
		return player.Playback{}, nil
	}
	for i := range maxQueuedControls {
		action := []string{"next", "previous"}[i%2]
		want = append(want, action)
		m.request(action)
	}
	m.request("")
	if strings.Contains(m.View().Content, "Queue full") {
		t.Fatal("poll caused overflow")
	}
	for range 100 {
		m.request("toggle")
	}
	if !strings.Contains(m.View().Content, "Queue full") {
		t.Fatal("missing overflow notice")
	}
	for cmd := m.receive(player.Sample{}); cmd != nil; {
		cmd = m.receive(cmd().(player.Sample))
	}
	if !slices.Equal(got, want) || strings.Contains(m.View().Content, "Queue full") {
		t.Fatalf("after draining: %q, %s", got, m.View().Content)
	}
}

func TestModelControlQueue(t *testing.T) {
	m := &model{busy: true, ctx: t.Context()}
	for _, k := range []rune{' ', tea.KeyLeft, tea.KeyRight, '0', 'p', 'n'} {
		m.Update(tea.KeyPressMsg{Code: k})
	}
	m.Update(poll{})
	if !slices.Equal(m.queue, []string{"toggle", "back", "forward", "restart", "previous", "next"}) {
		t.Fatalf("unordered actions: %q", m.queue)
	}
	m.Update(player.Sample{Err: context.DeadlineExceeded})
	if m.busy || len(m.queue) != 0 {
		t.Fatal("retrying after uncertain outcome")
	}
	m.Update(player.Sample{Err: player.ErrDenied})
	m.Update(poll{})
	if m.busy {
		t.Fatal("repeated permission prompt")
	}
	m.Update(tea.KeyPressMsg{Code: 'r'})
	if !m.busy {
		t.Fatal("explicit retry ignored")
	}
}
