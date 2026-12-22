package lyrics

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"spoticow/internal/player"
)

const lookupFailed = "Could not reach LRCLIB. Press r to retry."

type lyricRecord struct {
	TrackName, ArtistName     string
	Duration                  float64
	Instrumental              bool
	SyncedLyrics, PlainLyrics string
}

func (r lyricRecord) match(p player.Playback) Result {
	if !strings.EqualFold(strings.TrimSpace(r.TrackName), p.Title) || !strings.EqualFold(strings.TrimSpace(r.ArtistName), p.Artist) || r.Duration <= 0 || math.Abs(r.Duration-p.Duration.Seconds()) > 2 {
		return Result{}
	}
	if r.Instrumental {
		return Result{Notice: "Instrumental"}
	}
	if r.SyncedLyrics != "" {
		lines := parseLyrics(strings.NewReader(r.SyncedLyrics), p.Duration)
		if len(lines) > 0 {
			return Result{Lines: lines}
		}
	}
	var plain []string
	for row := range strings.SplitSeq(r.PlainLyrics, "\n") {
		if text := strings.TrimSpace(Clean(row)); text != "" {
			plain = append(plain, text)
		}
	}
	return Result{Plain: plain}
}

// A single client per process serializes lookups and observes LRCLIB's cooldown.
type Client struct {
	mu      sync.Mutex
	retryAt time.Time
	HTTP    http.Client
}

func (c *Client) Lookup(ctx context.Context, p player.Playback, refresh bool) Result {
	query := url.Values{"track_name": {p.Title}, "artist_name": {p.Artist}, "duration": {strconv.Itoa(int(math.Round(p.Duration.Seconds())))}}.Encode()
	var path string
	if root, err := os.UserCacheDir(); err == nil {
		path = filepath.Join(root, "spoticow", fmt.Sprintf("%x.json", sha256.Sum256([]byte(query))))
		if !refresh {
			if hit := cachedLyrics(path, p); hit.Lines != nil || hit.Plain != nil || hit.Notice != "" {
				return hit
			}
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if ctx.Err() != nil {
		return Result{}
	}
	if time.Now().Before(c.retryAt) {
		return Result{Notice: "LRCLIB is rate-limiting requests. Press r to try again later."}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://lrclib.net/api/get?"+query, nil)
	if err != nil {
		return Result{Notice: lookupFailed}
	}
	req.Header.Set("User-Agent", "Spoticow/1.0 (personal CLI)")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Result{Notice: lookupFailed}
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotFound:
		return Result{}
	case http.StatusTooManyRequests, http.StatusServiceUnavailable:
		seconds, err := strconv.ParseUint(resp.Header.Get("Retry-After"), 10, 32)
		if err != nil {
			seconds = 60
		}
		delay := time.Duration(seconds) * time.Second
		c.retryAt = time.Now().Add(delay + rand.N(delay/5+time.Second))
		return Result{Notice: "LRCLIB is busy. Press r to try again later."}
	case http.StatusOK:
	default:
		return Result{Notice: lookupFailed}
	}
	var r lyricRecord
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") || json.NewDecoder(io.LimitReader(resp.Body, 4*maxLyricsBytes)).Decode(&r) != nil {
		return Result{Notice: lookupFailed}
	}
	result := r.match(p)
	if path != "" && (result.Lines != nil || result.Plain != nil || result.Notice != "") {
		if data, err := json.Marshal(r); err == nil && len(data) <= maxLyricsBytes {
			cacheLyrics(path, data)
		}
	}
	return result
}

func cachedLyrics(path string, p player.Playback) Result {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return Result{}
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxLyricsBytes {
		return Result{}
	}
	var r lyricRecord
	if json.NewDecoder(io.LimitReader(f, maxLyricsBytes)).Decode(&r) != nil {
		return Result{}
	}
	return r.match(p)
}

func cacheLyrics(path string, data []byte) {
	dir := filepath.Dir(path)
	if os.MkdirAll(dir, 0700) != nil {
		return
	}
	f, err := os.CreateTemp(dir, "lyrics-*")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if f.Close() == nil && err == nil {
		os.Rename(f.Name(), path)
	}
}
