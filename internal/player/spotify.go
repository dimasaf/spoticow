package player

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"time"
)

type Playback struct {
	ID, Title, Artist  string
	Position, Duration time.Duration
	Playing            bool
}

type Sample struct {
	Playback
	At  time.Time
	Err error
}

var (
	ErrClosed   = errors.New("Open Spotify and play a track.")
	errIdle     = errors.New("Waiting for a track. Play something in Spotify.")
	errMetadata = errors.New("Could not read track title. Reload the Spotify Web tab.")
	ErrDenied   = errors.New("Allow your terminal to control Spotify in System Settings -> Privacy & Security -> Automation.")
	errSpotify  = errors.New("Spoticow could not read playback state. Check Spotify.")
)

type Event int

const (
	PlaybackChanged Event = iota
	Sleep
	Wake
)

func (p Playback) SameTrack(q Playback) bool {
	return p.ID == q.ID && p.Title == q.Title && p.Artist == q.Artist && p.Duration == q.Duration
}

func NoPlayback(err error) bool {
	return errors.Is(err, ErrWeb) || errors.Is(err, ErrClosed) || errors.Is(err, ErrDenied) || errors.Is(err, errIdle) || errors.Is(err, errMetadata)
}

func PollDelay(s Sample, desktopEvents bool) time.Duration {
	switch {
	case errors.Is(s.Err, ErrDenied):
		return time.Minute
	case desktopEvents && (errors.Is(s.Err, ErrClosed) || errors.Is(s.Err, errIdle) || s.Err == nil && !s.Playing):
		return 30 * time.Second
	case errors.Is(s.Err, ErrClosed):
		return 5 * time.Second
	default:
		return time.Second
	}
}

func Desktop(ctx context.Context, action string) (Playback, error) {
	switch action {
	case "", "toggle", "next", "previous", "back", "forward", "restart":
	default:
		return Playback{}, errors.New("Unknown command. Press ? for help.")
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", spotifyScript, action)
	out, err := cmd.Output()
	if err != nil {
		switch ctx.Err() {
		case context.Canceled:
			return Playback{}, context.Canceled
		case context.DeadlineExceeded:
			return Playback{}, errors.New("Spotify did not respond. Check Spotify and Automation permissions on macOS.")
		}
		return Playback{}, errSpotify
	}
	return Decode(out)
}

func Decode(out []byte) (Playback, error) {
	var r struct {
		Error, ID, Title, Artist string
		PositionMS, DurationMS   int64
		Playing                  bool
	}
	if json.Unmarshal(out, &r) != nil {
		return Playback{}, errSpotify
	}
	switch r.Error {
	case "closed":
		return Playback{}, ErrClosed
	case "idle":
		return Playback{}, errIdle
	case "metadata":
		return Playback{}, errMetadata
	case "unavailable":
		return Playback{}, errors.New("This control is unavailable in the Spotify Web player.")
	case "denied":
		return Playback{}, ErrDenied
	case "":
	default:
		return Playback{}, errSpotify
	}
	if (r.Title == "" && (r.ID == "" || r.DurationMS == 0)) || r.DurationMS < 0 || r.DurationMS > (1<<63-1)/int64(time.Millisecond) {
		return Playback{}, errSpotify
	}
	return Playback{
		ID: r.ID, Title: r.Title, Artist: r.Artist, Playing: r.Playing,
		Position: time.Duration(min(max(0, r.PositionMS), r.DurationMS)) * time.Millisecond,
		Duration: time.Duration(r.DurationMS) * time.Millisecond,
	}, nil
}

// Address only an existing PID so a concurrent quit cannot relaunch Spotify.
const spotifyScript = spotifyControl + `
function run(argv) {
    ObjC.import('AppKit')
    const apps = $.NSRunningApplication.runningApplicationsWithBundleIdentifier('com.spotify.client')
    // JXA can bridge NSUInteger zero as the truthy string "0".
    if (Number(apps.count) === 0) return JSON.stringify({error: 'closed'})
    try {
        return JSON.stringify(control(Application(apps.firstObject.processIdentifier), argv[0]))
    } catch (e) {
        switch (e.errorNumber) {
        case -1743: return JSON.stringify({error: 'denied'})
        case -600: return JSON.stringify({error: 'closed'})
        case -1728: return JSON.stringify({error: 'idle'})
        default: throw e
        }
    }
}
`

const spotifyControl = `
function control(app, action) {
    switch (action) {
    case 'toggle': app.playpause(); break
    case 'next': app.nextTrack(); break
    case 'previous': app.previousTrack(); break
    case 'restart':
    case 'back':
    case 'forward': {
        const track = app.currentTrack()
        if (!track) return {error: 'idle'}
        const end = track.duration() / 1000
        const target = action === 'restart' ? 0 : app.playerPosition() + (action === 'back' ? -5 : 5)
        if (!(end > 0) || !Number.isFinite(target)) return {error: 'invalid'}
        app.playerPosition = Math.min(end, Math.max(0, target))
        break
    }
    }
    const state = app.playerState()
    if (state === 'stopped') return {error: 'idle'}
    const track = app.currentTrack()
    if (!track) return {error: 'idle'}
    const id = track.id()
    if (!id) return {error: 'idle'}
    const sample = {
        id: /^[A-Za-z0-9]{22}$/.test(id) ? 'spotify:track:' + id : id,
        title: track.name(), artist: track.artist(), durationMS: track.duration(),
        playing: state === 'playing', positionMS: Math.round(app.playerPosition() * 1000)
    }
    if (!Number.isFinite(sample.positionMS) || app.currentTrack().id() !== id) return {error: 'invalid'}
    return sample
}
`
