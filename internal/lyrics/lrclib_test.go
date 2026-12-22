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

func TestLyricsRetryAfterCapped(t *testing.T) {
	var c Client
	c.HTTP.Transport = testutil.TransportFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": {"4294967295"}}, Body: http.NoBody}, nil
	})
	_ = c.Lookup(t.Context(), player.Playback{Title: "A", Artist: "B", Duration: time.Minute}, true)
	wait := time.Until(c.retryAt)
	if wait > maxRetryAfter+maxRetryAfter/5+2*time.Second {
		t.Fatalf("uncapped Retry-After wait = %v", wait)
	}
}

func TestLyricsNegativeCacheAndRedirectRejection(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	var c Client
	calls := 0
	c.HTTP.Transport = testutil.TransportFunc(func(*http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody}, nil
	})
	p := player.Playback{Title: "Missing", Artist: "Artist", Duration: time.Minute}
	_ = c.Lookup(t.Context(), p, false)
	_ = c.Lookup(t.Context(), p, false)
	if calls != 1 {
		t.Fatalf("expected 404 negative cache hit, got %d calls", calls)
	}
	_ = c.Lookup(t.Context(), p, true)
	if calls != 2 {
		t.Fatalf("refresh should bypass 404 negative cache, got %d calls", calls)
	}

	// Cross-host and HTTP downgrade redirects must not be followed.
	hc := c.httpClient()
	req, _ := http.NewRequest(http.MethodGet, "https://evil.example/api", nil)
	if err := hc.CheckRedirect(req, nil); err != http.ErrUseLastResponse {
		t.Fatalf("allowed cross-host redirect: %v", err)
	}
	downgrade, _ := http.NewRequest(http.MethodGet, "http://lrclib.net/api", nil)
	if err := hc.CheckRedirect(downgrade, nil); err != http.ErrUseLastResponse {
		t.Fatalf("allowed HTTPS downgrade redirect: %v", err)
	}
}

func TestLyricsCacheRoundTripAndPrune(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "spoticow")
	p := player.Playback{Title: "Sore", Artist: "Senja", Duration: time.Minute}
	path := filepath.Join(dir, "entry.json")
	cacheLyrics(path, []byte(`{"trackName":"Sore","artistName":"Senja","duration":60,"plainLyrics":"Hello"}`))
	if got := cachedLyrics(path, p); len(got.Plain) != 1 || got.Plain[0] != "Hello" {
		t.Fatalf("cache round-trip failed: %+v", got)
	}
	// Populate extra entries and verify pruneCache keeps only the limit.
	for i := range 5 {
		name := filepath.Join(dir, string(rune('a'+i))+".json")
		if err := os.WriteFile(name, []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
		ts := time.Now().Add(time.Duration(i) * time.Second)
		_ = os.Chtimes(name, ts, ts)
	}
	pruneCache(dir, 3)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("expected 3 cached entries after prune, got %d", len(entries))
	}
}
