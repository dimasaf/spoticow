//go:build !darwin || !cgo

package player

import "context"

func WithEvents(runMain func()) { runMain() }

func WatchEvents(context.Context, bool) <-chan Event { return nil }

func spotifyRunning() bool { return true }
