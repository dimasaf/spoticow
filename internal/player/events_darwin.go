//go:build darwin && cgo

package player

/*
#cgo LDFLAGS: -framework AppKit -framework Foundation -framework CoreFoundation
#include <stdint.h>
#include <stdbool.h>
void runEventLoop(void);
void stopEventLoop(void);
void *startEvents(uintptr_t handle, bool desktop, int playback, int sleep, int wake);
void stopEvents(void *subscription);
*/
import "C"

import (
	"context"
	"runtime"
	"runtime/cgo"
)

// Distributed notifications require the main thread's run loop.
func init() { runtime.LockOSThread() }

func WithEvents(runMain func()) {
	go func() {
		runMain()
		C.stopEventLoop()
	}()
	C.runEventLoop()
}

func WatchEvents(ctx context.Context, desktop bool) <-chan Event {
	events := make(eventQueue, 1)
	h := cgo.NewHandle(events)
	sub := C.startEvents(C.uintptr_t(h), C.bool(desktop), C.int(PlaybackChanged), C.int(Sleep), C.int(Wake))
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
