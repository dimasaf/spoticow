package sketchybar

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/charmbracelet/x/ansi"

	"spoticow/internal/lyrics"
	"spoticow/internal/player"
)

const (
	DefaultItem             = "spoticow"
	defaultBarWidth         = 72
	DefaultOffset           = -750 * time.Millisecond
	barMusicIcon            = "󰎈"
	barTrackIcon            = "󰝚"
	barGapText              = "⋯"
	lineBackTolerance       = 1500 * time.Millisecond
	eqTickInterval          = 450 * time.Millisecond
	reconcileInterval       = 60 * time.Second
	maxExtrapolation        = 3 * time.Second
	desktopMaxExtrapolation = 6 * time.Second
)

// ValidateItem rejects SketchyBar item names that could be parsed as flags or
// property assignments.
func ValidateItem(item string) error {
	if item == "" || len(item) > 64 || item[0] == '-' {
		return fmt.Errorf("invalid SketchyBar item name %q", item)
	}
	for _, r := range item {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-') {
			return fmt.Errorf("invalid SketchyBar item name %q", item)
		}
	}
	return nil
}

var barEqFrames = [4]string{
	"▂▆▃▅",
	"▅▂▇▃",
	"▃█▄▆",
	"▆▄▂▇",
}

type barState struct {
	drawing bool
	icon    string
	label   string
}

// Repeated DOM samples must not extend the lifetime of the original clock.
func syncSample(prev, next player.Sample) player.Sample {
	return player.SyncSample(prev, next)
}

func computeBarState(p player.Playback, sampleAt, now time.Time, err error, l lyrics.Result, prevLineIdx int, showArtist bool, eqFrame int, offset time.Duration, maxWidth int) (barState, int) {
	return computeBarStateWithMax(p, sampleAt, now, err, l, prevLineIdx, showArtist, eqFrame, offset, maxWidth, maxExtrapolation)
}

func computeBarStateWithMax(p player.Playback, sampleAt, now time.Time, err error, l lyrics.Result, prevLineIdx int, showArtist bool, eqFrame int, offset time.Duration, maxWidth int, maxExtrap time.Duration) (barState, int) {
	if err != nil || !p.Playing || (p.Title == "" && p.ID == "") {
		return barState{}, -1
	}
	pos := p.Position
	if now.After(sampleAt) {
		pos += min(now.Sub(sampleAt), maxExtrap)
	}
	pos = min(max(pos+offset, 0), p.Duration)

	icon := barMusicIcon
	nextLineIdx := prevLineIdx
	var text, suffix string
	if !showArtist && len(l.Lines) > 0 {
		idx := lyrics.ActiveLine(l.Lines, pos)
		if prevLineIdx >= 0 && prevLineIdx < len(l.Lines) && idx < prevLineIdx &&
			l.Lines[prevLineIdx].At-pos <= lineBackTolerance {
			idx = prevLineIdx
		}
		nextLineIdx = idx
		if idx >= 0 && l.Lines[idx].Text != "" {
			text = l.Lines[idx].Text
		} else {
			text = barGapText
		}
	} else {
		icon = barTrackIcon
		text = trackLabel(p)
		if showArtist {
			suffix = "  " + barEqFrames[eqFrame%len(barEqFrames)]
		}
	}

	text = lyrics.Clean(text)
	if text == "" {
		return barState{}, nextLineIdx
	}
	if maxWidth > 0 {
		limit := maxWidth - ansi.StringWidth(suffix)
		if limit > 0 {
			text = ansi.Truncate(text, limit, "..")
		}
	}
	return barState{
		drawing: true,
		icon:    icon,
		label:   text + suffix,
	}, nextLineIdx
}

func trackLabel(p player.Playback) string {
	title, artist := lyrics.Clean(p.Title), lyrics.Clean(p.Artist)
	switch {
	case title != "" && artist != "":
		return title + " · " + artist
	case title != "":
		return title
	default:
		return artist
	}
}

func sketchybarArgs(item string, s barState) []string {
	if !s.drawing {
		return []string{"--set", item, "drawing=off"}
	}
	return []string{"--set", item, "drawing=on", "icon=" + s.icon, "label=" + s.label}
}

func findSketchybar() string {
	if p, err := exec.LookPath("sketchybar"); err == nil {
		return p
	}
	for _, candidate := range []string{
		"/run/current-system/sw/bin/sketchybar",
		"/opt/homebrew/bin/sketchybar",
		"/usr/local/bin/sketchybar",
	} {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return "sketchybar"
}

func Run(desktop bool, item string, offset time.Duration) error {
	if item == "" {
		item = DefaultItem
	}
	if err := ValidateItem(item); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	toggleCh := make(chan os.Signal, 1)
	signal.Notify(toggleCh, syscall.SIGUSR1)
	defer signal.Stop(toggleCh)

	request := player.Desktop
	if !desktop {
		web, err := player.NewWebClient()
		if err != nil {
			return err
		}
		defer web.Close()
		request = web.Request
	}

	bin := findSketchybar()
	if _, err := exec.LookPath(bin); err != nil {
		return err
	}
	apply := func(ctx context.Context, s barState) error {
		cmdCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return exec.CommandContext(cmdCtx, bin, sketchybarArgs(item, s)...).Run()
	}
	var client lyrics.Client
	lookup := func(ctx context.Context, p player.Playback) []lyrics.Line {
		return client.Lookup(ctx, p, false).Lines
	}
	events := player.WatchEvents(ctx, desktop)
	serveSketchybar(ctx, request, lookup, offset, toggleCh, events, desktop, apply)
	if err := apply(context.Background(), barState{}); err != nil {
		fmt.Fprintln(os.Stderr, "sketchybar:", err)
	}
	return nil
}

// Only the latest desired state matters while a previous write is in flight.
func serveSketchybar(
	ctx context.Context,
	request func(context.Context, string) (player.Playback, error),
	lookup func(context.Context, player.Playback) []lyrics.Line,
	offset time.Duration, toggles <-chan os.Signal,
	events <-chan player.Event, desktop bool,
	apply func(context.Context, barState) error,
) {
	var (
		cur                                player.Sample
		lines                              []lyrics.Line
		generation                         uint64
		cancelLyrics, cancelPoll, cancelWr context.CancelFunc
		sleeping, repoll, showArtist       bool
		desired, sent, writing             barState
		delivered, retryArmed              bool
		lastPush, eqDue                    time.Time
		backoff                            time.Duration
	)
	lastLine := -1
	eqFrame := 0
	polls := make(chan player.Sample, 1)
	results := make(chan lyrics.Result, 1)
	writes := make(chan error, 1)
	poll := time.NewTimer(0)
	defer poll.Stop()
	lineTimer := time.NewTimer(time.Hour)
	lineTimer.Stop()
	defer lineTimer.Stop()
	eqTimer := time.NewTimer(time.Hour)
	eqTimer.Stop()
	defer eqTimer.Stop()
	retryTimer := time.NewTimer(time.Hour)
	retryTimer.Stop()
	defer retryTimer.Stop()
	defer func() {
		if cancelLyrics != nil {
			cancelLyrics()
		}
		if cancelPoll != nil {
			cancelPoll()
			<-polls
		}
		if cancelWr != nil {
			cancelWr()
			<-writes
		}
	}()

	reload := func(p player.Playback) {
		if cancelLyrics != nil {
			cancelLyrics()
			cancelLyrics = nil
		}
		generation++
		gen := generation
		lines, lastLine = nil, -1
		if lookup == nil || p.Title == "" || p.Artist == "" || p.Duration < time.Second || p.Duration > time.Hour {
			return
		}
		lctx, cancel := context.WithCancel(ctx)
		cancelLyrics = cancel
		go func() {
			defer cancel()
			data := lookup(lctx, p)
			select {
			case results <- lyrics.Result{Generation: gen, Lines: data}:
			case <-lctx.Done():
			}
		}()
	}

	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-events:
			if !ok {
				events = nil
				event = player.Wake
			}
			switch event {
			case player.Sleep:
				sleeping = true
				poll.Stop()
				lineTimer.Stop()
				eqTimer.Stop()
				retryTimer.Stop()
				eqDue = time.Time{}
				retryArmed = false
				backoff = 0
				if cancelPoll != nil {
					cancelPoll()
				}
				if cancelWr != nil {
					cancelWr()
				}
				reload(player.Playback{})
				cur = player.Sample{}
				continue
			case player.Wake:
				sleeping = false
				cur.At = time.Time{}
				delivered = false
				retryTimer.Stop()
				retryArmed = false
				backoff = 0
				if cancelPoll != nil {
					cancelPoll()
				}
			}
			if !sleeping {
				if cancelPoll != nil {
					repoll = true
				} else {
					poll.Reset(0)
				}
			}
			continue
		case <-poll.C:
			if ctx.Err() != nil {
				return
			}
			pctx, cancel := context.WithTimeout(ctx, 4*time.Second)
			cancelPoll = cancel
			go func() {
				defer cancel()
				p, err := request(pctx, "")
				polls <- player.Sample{Playback: p, At: time.Now(), Err: err}
			}()
			continue
		case s := <-polls:
			cancelPoll()
			cancelPoll = nil
			if sleeping {
				repoll = false
				continue
			}
			if repoll {
				repoll = false
				poll.Reset(0)
				continue
			}
			poll.Reset(player.PollDelay(s, desktop, events != nil))
			if s.Err != nil {
				cur.Err = s.Err
				if player.NoPlayback(s.Err) && cur.Playback != (player.Playback{}) {
					cur.Playback = player.Playback{}
					reload(player.Playback{})
				}
			} else {
				s.Title, s.Artist = lyrics.Clean(s.Title), lyrics.Clean(s.Artist)
				if !cur.SameTrack(s.Playback) {
					reload(s.Playback)
				}
				cur = syncSample(cur, s)
			}
		case <-toggles:
			showArtist = !showArtist
			eqFrame = 0
			eqDue = time.Time{}
		case <-eqTimer.C:
			eqFrame = (eqFrame + 1) % len(barEqFrames)
			eqDue = time.Time{}
		case r := <-results:
			if r.Generation != generation {
				continue
			}
			lines, lastLine = r.Lines, -1
		case <-lineTimer.C:
		case err := <-writes:
			cancelWr()
			cancelWr = nil
			if err == nil {
				sent, delivered, lastPush = writing, true, time.Now()
				backoff = 0
			} else if !sleeping {
				if backoff == 0 {
					fmt.Fprintln(os.Stderr, "sketchybar:", err)
				}
				backoff = min(30*time.Second, max(time.Second, backoff*2))
				retryTimer.Reset(backoff)
				retryArmed = true
				delivered = false
			}
		case <-retryTimer.C:
			retryArmed = false
		}
		if sleeping || ctx.Err() != nil {
			continue
		}
		now := time.Now()
		lineTimer.Stop()
		maxExtrap := maxExtrapolation
		if desktop && events != nil {
			maxExtrap = desktopMaxExtrapolation
		}
		desired, lastLine = computeBarStateWithMax(cur.Playback, cur.At, now, cur.Err, lyrics.Result{Lines: lines}, lastLine, showArtist, eqFrame, offset, defaultBarWidth, maxExtrap)
		if desired.drawing && showArtist {
			if eqDue.IsZero() || !eqDue.After(now) {
				eqDue = now.Add(eqTickInterval)
				eqTimer.Reset(eqTickInterval)
			}
		} else {
			eqTimer.Stop()
			eqDue = time.Time{}
		}
		if desired.drawing && !showArtist && lastLine+1 < len(lines) {
			target := lines[lastLine+1].At - offset
			due := cur.At.Add(target - cur.Position)
			if !due.After(cur.At.Add(maxExtrap)) && due.After(now) {
				lineTimer.Reset(due.Sub(now))
			}
		}
		// Reconcile after an independent SketchyBar restart even without a reload hook.
		if cancelWr == nil && !retryArmed && (!delivered || desired != sent || desired.drawing && now.Sub(lastPush) >= reconcileInterval) {
			wctx, cancel := context.WithCancel(ctx)
			cancelWr = cancel
			writing = desired
			go func(state barState) { writes <- apply(wctx, state) }(writing)
		}
	}
}
