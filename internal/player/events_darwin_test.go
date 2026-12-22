//go:build darwin && cgo

package player

import "testing"

func TestEventBurstPreservesLatestPowerState(t *testing.T) {
	events := make(eventQueue, 1)
	for _, want := range []Event{Sleep, Wake} {
		events.send(PlaybackChanged)
		events.send(PlaybackChanged)
		events.send(Wake)
		events.send(Sleep)
		events.send(want)
		events.send(PlaybackChanged)
		select {
		case got := <-events:
			if got != want {
				t.Fatalf("got %v, want %v", got, want)
			}
		default:
			t.Fatalf("lost power event %v", want)
		}
	}
}
