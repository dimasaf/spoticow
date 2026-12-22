//go:build darwin && cgo

#import <AppKit/AppKit.h>
#import "_cgo_export.h"

void runEventLoop(void) {
    @autoreleasepool {
        CFRunLoopRun();
    }
}

void stopEventLoop(void) {
    // Queue the stop even when the CLI exits before the loop starts.
    dispatch_async(dispatch_get_main_queue(), ^{ CFRunLoopStop(CFRunLoopGetMain()); });
}

void *startEvents(uintptr_t handle, bool desktop, int playback, int sleep, int wake) {
    __block id player = nil, sleeping = nil, waking = nil;
    __block uintptr_t sink = handle;
    dispatch_async(dispatch_get_main_queue(), ^{
        @autoreleasepool {
            NSOperationQueue *queue = NSOperationQueue.mainQueue;
            NSNotificationCenter *workspace = NSWorkspace.sharedWorkspace.notificationCenter;
            sleeping = [workspace addObserverForName:NSWorkspaceWillSleepNotification object:nil queue:queue
                usingBlock:^(NSNotification *note) { if (sink) deliverEvent(sink, sleep); }];
            waking = [workspace addObserverForName:NSWorkspaceDidWakeNotification object:nil queue:queue
                usingBlock:^(NSNotification *note) { if (sink) deliverEvent(sink, wake); }];
            if (desktop) {
                player = [NSDistributedNotificationCenter.defaultCenter
                    addObserverForName:@"com.spotify.client.PlaybackStateChanged" object:nil queue:queue
                    usingBlock:^(NSNotification *note) { if (sink) deliverEvent(sink, playback); }];
            }
        }
    });
    return Block_copy(^{
        @autoreleasepool {
            NSNotificationCenter *workspace = NSWorkspace.sharedWorkspace.notificationCenter;
            [workspace removeObserver:sleeping];
            [workspace removeObserver:waking];
            if (player) [NSDistributedNotificationCenter.defaultCenter removeObserver:player];
            sink = 0; // Ignore any callbacks queued before removal.
            finishEvents(handle);
        }
    });
}

void stopEvents(void *subscription) {
    dispatch_async(dispatch_get_main_queue(), subscription);
    Block_release(subscription);
}
