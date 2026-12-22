//go:build darwin && cgo

package player

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework Foundation -framework CoreFoundation
#include <stdint.h>
#include <stdbool.h>
#include <stdlib.h>
void runEventLoop(void);
void stopEventLoop(void);
bool isSpotifyRunning(void);
void *startEvents(uintptr_t handle, bool desktop, const char *socketDir, int playback, int sleep, int wake);
void stopEvents(void *subscription);
*/
import "C"

import (
	"context"
	"runtime"
	"runtime/cgo"
	"unsafe"
)

// Distributed notifications require the main thread's run loop.
func init() { runtime.LockOSThread() }

func WithEvents(runMain func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer C.stopEventLoop()
		runMain()
	}()
	C.runEventLoop()
	<-done
}

func spotifyRunning() bool {
	return bool(C.isSpotifyRunning())
}

func WatchEvents(ctx context.Context, desktop bool) <-chan Event {
	events := make(eventQueue, 1)
	h := cgo.NewHandle(events)
	var cdir *C.char
	if !desktop {
		if dir, err := SocketDir(); err == nil {
			cdir = C.CString(dir)
			defer C.free(unsafe.Pointer(cdir))
		}
	}
	sub := C.startEvents(C.uintptr_t(h), C.bool(desktop), cdir, C.int(PlaybackChanged), C.int(Sleep), C.int(Wake))
	context.AfterFunc(ctx, func() { C.stopEvents(sub) })
	return events
}

//export deliverEvent
func deliverEvent(handle C.uintptr_t, event C.int) {
	cgo.Handle(handle).Value().(eventQueue).send(Event(event))
}

type eventQueue chan Event

// All producers run on the main queue. Wake refreshes playback too, so only
// the latest power transition matters, and playback must never displace it.
func (events eventQueue) send(event Event) {
	if event != PlaybackChanged {
		select {
		case <-events:
		default:
		}
	}
	select {
	case events <- event:
	default:
	}
}

//export finishEvents
func finishEvents(handle C.uintptr_t) {
	h := cgo.Handle(handle)
	close(h.Value().(eventQueue))
	h.Delete()
}
