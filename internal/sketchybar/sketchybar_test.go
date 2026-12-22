package sketchybar

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"spoticow/internal/lyrics"
	"spoticow/internal/player"
	"spoticow/internal/testutil"
)

func TestSyncSample(t *testing.T) {
	base := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	track := player.Playback{
		ID:       "spotify:track:" + testutil.TrackID,
		Title:    "Rain",
		Artist:   "Band",
		Position: 10 * time.Second,
		Duration: 3 * time.Minute,
		Playing:  true,
	}
	prev := player.Sample{Playback: track, At: base}

	t.Run("interpolates when background tab freezes DOM timer", func(t *testing.T) {
		polled := track
		polled.Position = 10 * time.Second
		now := base.Add(2 * time.Second)
		got := syncSample(prev, player.Sample{Playback: polled, At: now})
		l := lyrics.Result{Lines: []lyrics.Line{{At: 12 * time.Second, Text: "current"}, {At: 14 * time.Second, Text: "too far"}}}
		for _, at := range []time.Time{now, base.Add(time.Minute)} {
			state, _ := computeBarState(got.Playback, got.At, at, nil, l, -1, false, 0, 0, 72)
			if state.label != "current" {
				t.Fatal(state)
			}
		}
	})

	t.Run("re-anchors immediately on fresh Spotify position so lyrics never run ahead", func(t *testing.T) {
		polled := track
		polled.Position = 10*time.Second + 700*time.Millisecond
		got := syncSample(prev, player.Sample{Playback: polled, At: base.Add(time.Second)})
		if got.Position != 10*time.Second+700*time.Millisecond {
			t.Fatalf("expected re-anchor to 10.7s, got %v", got.Position)
		}
	})
}

func TestComputeBarState(t *testing.T) {
	base := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	track := player.Playback{
		ID:       "spotify:track:" + testutil.TrackID,
		Title:    "Afternoon Rain",
		Artist:   "Sample Band",
		Position: 10 * time.Second,
		Duration: 3 * time.Minute,
		Playing:  true,
	}
	song := lyrics.Result{
		Lines: []lyrics.Line{
			{At: 5 * time.Second, Text: "First line"},
			{At: 12 * time.Second, Text: "Second active line"},
			{At: 20 * time.Second, Text: ""},
		},
	}

	t.Run("hides on error or paused", func(t *testing.T) {
		if got, _ := computeBarState(track, base, base, player.ErrWeb, song, -1, false, 0, 0, 72); got.drawing {
			t.Fatalf("expected hidden on error, got %+v", got)
		}
		paused := track
		paused.Playing = false
		if got, _ := computeBarState(paused, base, base, nil, song, -1, false, 0, 0, 72); got.drawing {
			t.Fatalf("expected hidden when paused, got %+v", got)
		}
	})

	t.Run("interpolates position and selects active lyric", func(t *testing.T) {
		got, idx := computeBarState(track, base, base.Add(3*time.Second), nil, song, -1, false, 0, 0, 72)
		if !got.drawing || idx != 1 || got.icon != barMusicIcon || got.label != "Second active line" {
			t.Fatalf("unexpected state: %+v idx=%d", got, idx)
		}
	})

	t.Run("delays lyric with negative offset", func(t *testing.T) {
		got, idx := computeBarState(track, base, base.Add(2500*time.Millisecond), nil, song, -1, false, 0, -750*time.Millisecond, 72)
		if idx != 0 || got.label != "First line" {
			t.Fatalf("expected delayed line at idx 0, got idx=%d state=%+v", idx, got)
		}
	})

	t.Run("prevents backward flicker on small clock pullback", func(t *testing.T) {
		pulledBack := track
		pulledBack.Position = 11*time.Second + 400*time.Millisecond
		got, idx := computeBarState(pulledBack, base, base, nil, song, 1, false, 0, 0, 72)
		if idx != 1 || got.label != "Second active line" {
			t.Fatalf("expected line to hold at idx 1, got idx=%d state=%+v", idx, got)
		}
	})

	t.Run("allows backward jump on real seek", func(t *testing.T) {
		seeked := track
		seeked.Position = 7 * time.Second
		got, idx := computeBarState(seeked, base, base, nil, song, 1, false, 0, 0, 72)
		if idx != 0 || got.label != "First line" {
			t.Fatalf("expected jump back to idx 0, got idx=%d state=%+v", idx, got)
		}
	})

	t.Run("stays in lyric mode during instrumental gap", func(t *testing.T) {
		gap := track
		gap.Position = 21 * time.Second
		got, _ := computeBarState(gap, base, base, nil, song, 1, false, 0, 0, 72)
		if !got.drawing || got.icon != barMusicIcon || got.label != barGapText {
			t.Fatalf("expected gap placeholder, got %+v", got)
		}
	})

	t.Run("falls back to title and artist when no synced lyrics exist", func(t *testing.T) {
		got, _ := computeBarState(track, base, base, nil, lyrics.Result{}, -1, false, 0, 0, 72)
		if !got.drawing || got.icon != barTrackIcon || got.label != "Afternoon Rain · Sample Band" {
			t.Fatalf("expected fallback track label, got %+v", got)
		}
	})

	t.Run("switches to title and artist with trailing equalizer when toggled", func(t *testing.T) {
		got0, _ := computeBarState(track, base, base.Add(3*time.Second), nil, song, 1, true, 0, 0, 72)
		got1, _ := computeBarState(track, base, base.Add(3*time.Second), nil, song, 1, true, 1, 0, 72)
		if !got0.drawing || got0.icon != barTrackIcon || got0.label != "Afternoon Rain · Sample Band  "+barEqFrames[0] {
			t.Fatalf("expected track label + equalizer frame 0, got %+v", got0)
		}
		if got1.label != "Afternoon Rain · Sample Band  "+barEqFrames[1] || got1.label == got0.label {
			t.Fatalf("expected animated trailing equalizer on frame 1, got %+v", got1)
		}
	})

	t.Run("truncates overly long lyric line with double dot", func(t *testing.T) {
		longLyrics := lyrics.Result{
			Lines: []lyrics.Line{{At: 0, Text: strings.Repeat("word ", 20)}},
		}
		got, _ := computeBarState(track, base, base, nil, longLyrics, -1, false, 0, 0, 15)
		if !got.drawing || !strings.HasSuffix(got.label, "..") {
			t.Fatalf("expected truncated label with .., got %+v", got)
		}
	})
}

func TestSketchybarArgs(t *testing.T) {
	off := sketchybarArgs("spoticow", barState{})
	if !slices.Equal(off, []string{"--set", "spoticow", "drawing=off"}) {
		t.Fatalf("unexpected off args: %v", off)
	}
	on := sketchybarArgs("spoticow", barState{drawing: true, icon: barMusicIcon, label: "Hello"})
	if !slices.Equal(on, []string{"--set", "spoticow", "drawing=on", "icon=" + barMusicIcon, "label=Hello"}) {
		t.Fatalf("unexpected on args: %v", on)
	}
}

func TestServeSketchybarLyricsAndToggle(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	request := func(context.Context, string) (player.Playback, error) {
		return player.Playback{
			ID:       "spotify:track:" + testutil.TrackID,
			Title:    "Song",
			Artist:   "Artist",
			Position: 0,
			Duration: 3 * time.Minute,
			Playing:  true,
		}, nil
	}
	lookup := func(context.Context, player.Playback) []lyrics.Line {
		return []lyrics.Line{
			{At: 0, Text: "Opening line"},
			{At: 200 * time.Millisecond, Text: "Next line"},
		}
	}

	toggleCh := make(chan os.Signal, 1)
	var (
		mu     sync.Mutex
		states []barState
	)
	apply := func(_ context.Context, s barState) error {
		mu.Lock()
		states = append(states, s)
		if s.label == "Next line" {
			toggleCh <- syscall.SIGUSR1
		}
		if strings.HasPrefix(s.label, "Song · Artist  ") && len(states) >= 3 {
			cancel()
		}
		mu.Unlock()
		return nil
	}

	go func() {
		time.Sleep(1500 * time.Millisecond)
		cancel()
	}()

	serveSketchybar(ctx, request, lookup, 0, toggleCh, nil, false, apply)

	mu.Lock()
	defer mu.Unlock()
	var seenOpening, seenNext, seenToggled bool
	for _, s := range states {
		switch s.label {
		case "Opening line":
			seenOpening = true
		case "Next line":
			seenNext = true
		default:
			if strings.HasPrefix(s.label, "Song · Artist  ") && seenNext {
				seenToggled = true
			}
		}
	}
	if !seenOpening || !seenNext || !seenToggled {
		t.Fatalf("unexpected state transitions: %+v", states)
	}
}

func TestDaemonIdleAndWake(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		events := make(chan player.Event)
		var polls, writes int
		request := func(context.Context, string) (player.Playback, error) {
			polls++
			return player.Playback{}, player.ErrClosed
		}
		go serveSketchybar(ctx, request, nil, 0, nil, events, true, func(context.Context, barState) error {
			writes++
			if writes == 1 {
				return errors.New("unavailable")
			}
			return nil
		})
		time.Sleep(59 * time.Second)
		synctest.Wait()
		if polls != 2 || writes != 2 {
			t.Fatalf("idle: polls=%d writes=%d", polls, writes)
		}
		events <- player.Sleep
		time.Sleep(time.Hour)
		synctest.Wait()
		if polls != 2 {
			t.Fatal("polled while sleeping", polls)
		}
		events <- player.Wake
		synctest.Wait()
		if polls != 3 || writes != 3 {
			t.Fatalf("wake: polls=%d writes=%d", polls, writes)
		}
		events <- player.PlaybackChanged
		synctest.Wait()
		if polls != 4 {
			t.Fatal("missed playback notification")
		}
	})
}

func TestDaemonLyricDeadlineDuringSlowPoll(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	blocked := make(chan struct{})
	first := true
	request := func(ctx context.Context, _ string) (player.Playback, error) {
		if first {
			first = false
			return player.Playback{
				ID:       "spotify:track:" + testutil.TrackID,
				Title:    "Song",
				Artist:   "Artist",
				Duration: time.Minute,
				Playing:  true,
			}, nil
		}
		close(blocked)
		<-ctx.Done()
		return player.Playback{}, ctx.Err()
	}
	lookup := func(context.Context, player.Playback) []lyrics.Line {
		return []lyrics.Line{
			{At: 0, Text: "First"},
			{At: 1100 * time.Millisecond, Text: "Second"},
		}
	}
	var updated bool
	serveSketchybar(ctx, request, lookup, -100*time.Millisecond, nil, nil, false, func(_ context.Context, state barState) error {
		if state.label == "Second" {
			select {
			case <-blocked:
				updated = true
			default:
			}
			cancel()
		}
		return nil
	})
	if !updated {
		t.Fatal("lyric deadline missed during pending player request")
	}
}

func TestDaemonSlowWriter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var labels []string
		var calls int
		request := func(context.Context, string) (player.Playback, error) {
			calls++
			return player.Playback{Title: string(rune('A' + calls - 1)), Playing: true}, nil
		}
		go serveSketchybar(ctx, request, nil, 0, nil, nil, false, func(_ context.Context, state barState) error {
			labels = append(labels, state.label)
			if len(labels) == 1 {
				time.Sleep(2500 * time.Millisecond)
			}
			return nil
		})
		time.Sleep(2700 * time.Millisecond)
		synctest.Wait()
		if !slices.Equal(labels, []string{"A", "C"}) {
			t.Fatalf("slow writer: %v", labels)
		}
	})
}

func TestValidateItem(t *testing.T) {
	for _, ok := range []string{"spoticow", "media.spotify", "music_bar-1"} {
		if err := ValidateItem(ok); err != nil {
			t.Errorf("ValidateItem(%q) failed: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "-item", "--remove", "a=b", "a b", "foo\nbar", strings.Repeat("a", 65)} {
		if err := ValidateItem(bad); err == nil {
			t.Errorf("ValidateItem(%q) succeeded, want error", bad)
		}
	}
}

func TestDaemonEqTimerCadenceStable(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		toggleCh := make(chan os.Signal, 1)

		var mu sync.Mutex
		var times []time.Duration
		toggled := false
		start := time.Now()
		request := func(context.Context, string) (player.Playback, error) {
			return player.Playback{
				ID: "spotify:track:" + testutil.TrackID, Title: "Song", Artist: "Artist",
				Duration: 3 * time.Minute, Playing: true,
			}, nil
		}
		apply := func(_ context.Context, state barState) error {
			mu.Lock()
			if !toggled && state.drawing {
				toggled = true
				toggleCh <- syscall.SIGUSR1
			} else if toggled && strings.HasPrefix(state.label, "Song · Artist  ") {
				times = append(times, time.Since(start))
			}
			mu.Unlock()
			time.Sleep(50 * time.Millisecond)
			return nil
		}
		go serveSketchybar(ctx, request, nil, 0, toggleCh, nil, false, apply)
		time.Sleep(2400 * time.Millisecond)
		synctest.Wait()
		cancel()
		synctest.Wait()

		mu.Lock()
		defer mu.Unlock()
		if len(times) < 5 {
			t.Fatalf("expected at least 5 EQ frames, got %v", times)
		}
		// After the first toggled write (delayed 50ms by the prior write), every
		// subsequent EQ tick must stay anchored to exact 450ms intervals across
		// concurrent 1s polls and 50ms write latencies.
		for i := 2; i < len(times); i++ {
			delta := times[i] - times[i-1]
			if delta != eqTickInterval {
				t.Fatalf("EQ frame %d delta = %v, want %v (all: %v)", i, delta, eqTickInterval, times)
			}
		}
	})
}

func TestDaemonSleepCancelsRetryTimer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		events := make(chan player.Event)
		var writes int
		request := func(context.Context, string) (player.Playback, error) {
			return player.Playback{Title: "Song", Playing: true}, nil
		}
		go serveSketchybar(ctx, request, nil, 0, nil, events, true, func(context.Context, barState) error {
			writes++
			return errors.New("sketchybar down")
		})
		synctest.Wait()
		if writes != 1 {
			t.Fatalf("expected initial failed write, got %d", writes)
		}
		// Entering Sleep must disarm the 1s retry timer so no writes occur while sleeping.
		events <- player.Sleep
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if writes != 1 {
			t.Fatalf("retry timer fired during sleep: writes=%d", writes)
		}
	})
}

func TestDaemonWebIdleBackoffWithEvents(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		events := make(chan player.Event)
		var polls int
		request := func(context.Context, string) (player.Playback, error) {
			polls++
			return player.Playback{}, player.ErrWeb
		}
		go serveSketchybar(ctx, request, nil, 0, nil, events, false, func(context.Context, barState) error {
			return nil
		})
		time.Sleep(59 * time.Second)
		synctest.Wait()
		if polls != 2 {
			t.Fatalf("disconnected web mode with events polled %d times in 59s, want 2", polls)
		}
		// Socket appearance wakes immediately via vnode PlaybackChanged event.
		events <- player.PlaybackChanged
		synctest.Wait()
		if polls != 3 {
			t.Fatalf("expected immediate repoll on socket event, got %d", polls)
		}
	})
}
