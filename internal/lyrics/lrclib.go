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

const (
	lookupFailed    = "Could not reach LRCLIB. Press r to retry."
	maxRetryAfter   = 15 * time.Minute
	missCacheTTL    = 10 * time.Minute
	maxMissEntries  = 256
	maxCacheEntries = 1000
	maxDrainBytes   = 16 << 10
)

type lyricRecord struct {
	TrackName    string  `json:"trackName"`
	ArtistName   string  `json:"artistName"`
	Duration     float64 `json:"duration"`
	Instrumental bool    `json:"instrumental"`
	SyncedLyrics string  `json:"syncedLyrics"`
	PlainLyrics  string  `json:"plainLyrics"`
}

func (r lyricRecord) match(p player.Playback) Result {
	title := strings.TrimSpace(p.Title)
	artist := strings.TrimSpace(p.Artist)
	if !strings.EqualFold(strings.TrimSpace(r.TrackName), title) || !strings.EqualFold(strings.TrimSpace(r.ArtistName), artist) || r.Duration <= 0 || math.Abs(r.Duration-p.Duration.Seconds()) > 2 {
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
	misses  map[string]time.Time
	HTTP    http.Client
}

func (c *Client) httpClient() http.Client {
	hc := c.HTTP
	if hc.CheckRedirect == nil {
		hc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 || req.URL.Scheme != "https" || !strings.EqualFold(req.URL.Host, "lrclib.net") {
				return http.ErrUseLastResponse
			}
			return nil
		}
	}
	return hc
}

func (c *Client) recordMiss(key string, now time.Time) {
	if c.misses == nil {
		c.misses = make(map[string]time.Time)
	}
	if len(c.misses) >= maxMissEntries {
		for k, exp := range c.misses {
			if !now.Before(exp) {
				delete(c.misses, k)
			}
		}
		if len(c.misses) >= maxMissEntries {
			clear(c.misses)
		}
	}
	c.misses[key] = now.Add(missCacheTTL)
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
	now := time.Now()
	if refresh {
		delete(c.misses, query)
	} else if exp, ok := c.misses[query]; ok {
		if now.Before(exp) {
			return Result{}
		}
		delete(c.misses, query)
	}
	if now.Before(c.retryAt) {
		return Result{Notice: "LRCLIB is rate-limiting requests. Press r to try again later."}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://lrclib.net/api/get?"+query, nil)
	if err != nil {
		return Result{Notice: lookupFailed}
	}
	req.Header.Set("User-Agent", "Spoticow/1.0 (personal CLI)")
	req.Header.Set("Accept", "application/json")
	hc := c.httpClient()
	resp, err := hc.Do(req)
	if err != nil {
		return Result{Notice: lookupFailed}
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxDrainBytes))
		resp.Body.Close()
	}()
	switch resp.StatusCode {
	case http.StatusNotFound:
		c.recordMiss(query, time.Now())
		return Result{}
	case http.StatusTooManyRequests, http.StatusServiceUnavailable:
		seconds, err := strconv.ParseUint(resp.Header.Get("Retry-After"), 10, 32)
		if err != nil {
			seconds = 60
		}
		delay := min(max(time.Duration(seconds)*time.Second, time.Second), maxRetryAfter)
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
	if result.Lines == nil && result.Plain == nil && result.Notice == "" {
		c.recordMiss(query, time.Now())
		return result
	}
	if path != "" {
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
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return
	}
	f, err := os.CreateTemp(dir, "lyrics-*")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if f.Close() == nil && err == nil {
		if os.Rename(f.Name(), path) == nil {
			pruneCache(dir, maxCacheEntries)
		}
	}
}

func pruneCache(dir string, limit int) {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) <= limit {
		return
	}
	type item struct {
		name string
		mod  time.Time
	}
	files := make([]item, 0, len(entries))
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") || !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, item{name: e.Name(), mod: info.ModTime()})
	}
	if len(files) <= limit {
		return
	}
	// Remove oldest excess entries in oldest-first order.
	for excess := len(files) - limit; excess > 0; excess-- {
		oldest := 0
		for i := 1; i < len(files); i++ {
			if files[i].mod.Before(files[oldest].mod) {
				oldest = i
			}
		}
		_ = os.Remove(filepath.Join(dir, files[oldest].name))
		files[oldest] = files[len(files)-1]
		files = files[:len(files)-1]
	}
}
