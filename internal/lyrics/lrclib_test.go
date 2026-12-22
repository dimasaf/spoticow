package lyrics

import (
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"spoticow/internal/player"
	"spoticow/internal/testutil"
)

func TestUnsafeLyricsCache(t *testing.T) {
	dir := t.TempDir()
	p := player.Playback{Title: "Sore", Artist: "Senja", Duration: time.Minute}
	data := []byte(`{"trackName":"Sore","artistName":"Senja","duration":60,"plainLyrics":"wrong"}`)
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, data, 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if got := cachedLyrics(link, p); got.Plain != nil {
		t.Fatal("followed cache symlink")
	}
	if err := os.Truncate(target, maxLyricsBytes+1); err != nil {
		t.Fatal(err)
	}
	if got := cachedLyrics(target, p); got.Plain != nil {
		t.Fatal("accepted oversized entry with valid JSON prefix")
	}
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	done := make(chan Result, 1)
	go func() { done <- cachedLyrics(fifo, p) }()
	select {
	case got := <-done:
		if got.Plain != nil {
			t.Fatal("read cache FIFO")
		}
	case <-time.After(time.Second):
		t.Fatal("blocked opening cache FIFO")
	}
}

func TestLyricsMatch(t *testing.T) {
	p := player.Playback{Title: "Sore", Artist: "Senja", Duration: time.Minute}
	for _, r := range []lyricRecord{{TrackName: "Sore", ArtistName: "Senja", Duration: 63}, {TrackName: "Sore Live", ArtistName: "Senja", Duration: 60}, {TrackName: "Sore", ArtistName: "Kopi", Duration: 60}} {
		r.PlainLyrics = "wrong"
		if got := r.match(p); len(got.Plain) > 0 {
			t.Fatal("wrong recording")
		}
	}
	r := lyricRecord{TrackName: "Sore", ArtistName: "Senja", Duration: 60, Instrumental: true}
	if r.match(p).Notice != "Instrumental" {
		t.Fatal("instrumental")
	}
}

func TestLyricsCooldown(t *testing.T) {
	var c Client
	calls := 0
	c.HTTP.Transport = testutil.TransportFunc(func(*http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": {"120"}}, Body: http.NoBody}, nil
	})
	for range 2 {
		if c.Lookup(t.Context(), player.Playback{Title: "A", Artist: "B", Duration: time.Minute}, true).Notice == "" {
			t.Fatal("missing rate limit message")
		}
	}
	if calls != 1 || time.Until(c.retryAt) < 119*time.Second {
		t.Fatal("ignored Retry-After")
	}
}
