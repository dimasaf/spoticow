package player

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestSpotifyResponse(t *testing.T) {
	p, err := Decode([]byte(`{"id":"spotify:track:abc","title":"A\n\"B\"","artist":"南","positionMS":1234,"durationMS":210999,"playing":true}`))
	want := Playback{ID: "spotify:track:abc", Title: "A\n\"B\"", Artist: "南", Position: 1234 * time.Millisecond, Duration: 210999 * time.Millisecond, Playing: true}
	if err != nil || p != want {
		t.Fatalf("got %+v, %v; want %+v", p, err, want)
	}
	for input, want := range map[string]error{
		`{"error":"denied"}`:                            ErrDenied,
		`{"error":"closed"}`:                            ErrClosed,
		`{"error":"idle"}`:                              errIdle,
		`{"error":"\u001b[2J"}`:                         errSpotify,
		`{"id":"abc","durationMS":9223372036854775807}`: errSpotify,
		`{"id":"abc"}`:                                  errSpotify,
		`not JSON`:                                      errSpotify,
	} {
		if p, err := Decode([]byte(input)); !errors.Is(err, want) || p != (Playback{}) {
			t.Errorf("%q: got %+v, %v; want no track and %v", input, p, err, want)
		}
	}
}

func TestSpotifyNotRunning(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("requires JavaScript for Automation")
	}
	script := strings.Replace(spotifyScript, "com.spotify.client", "invalid.spoticow.nonexistent", 1)
	out, err := exec.CommandContext(t.Context(), "/usr/bin/osascript", "-l", "JavaScript", "-e", script, "").CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if _, err := Decode(out); !errors.Is(err, ErrClosed) {
		t.Fatalf("missing application returned %s, %v", out, err)
	}
}

func TestSpotifyCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Desktop(ctx, "next"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestSeek(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("requires JavaScript for Automation")
	}
	// Only the control function runs; there is no Application or Spotify access.
	const script = spotifyControl + `
function run() {
    const track = {id: () => 'abc', name: () => 'A', artist: () => 'B', duration: () => 12500}
    const app = {
        currentTrack: () => track, playerState: () => 'paused',
        get playerPosition() { return () => this.position },
        set playerPosition(target) { this.target = target; this.position = 1.125 }
    }
    return JSON.stringify([['back', 2], ['forward', 11], ['restart', 9], ['back', 6.25], ['forward', 4]].map(([action, position]) => {
        app.position = position
        const sample = control(app, action)
        return [app.target, sample.positionMS]
    }))
}
`
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", script).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	var got [5][2]float64
	want := [5][2]float64{{0, 1125}, {12.5, 1125}, {0, 1125}, {1.25, 1125}, {9, 1125}}
	if err := json.Unmarshal(out, &got); err != nil || got != want {
		t.Fatalf("seek targets and observed positions: got %s, want %v", out, want)
	}
}
