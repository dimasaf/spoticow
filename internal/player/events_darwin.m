//go:build darwin && cgo

#import <AppKit/AppKit.h>
#import <fcntl.h>
#import <unistd.h>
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

bool isSpotifyRunning(void) {
    @autoreleasepool {
        NSArray<NSRunningApplication *> *apps =
            [NSRunningApplication runningApplicationsWithBundleIdentifier:@"com.spotify.client"];
        return apps.count > 0;
    }
}

void *startEvents(uintptr_t handle, bool desktop, const char *socketDir, int playback, int sleep, int wake) {
    NSString *watchDir = socketDir ? [NSString stringWithUTF8String:socketDir] : nil;
    __block id playerObs = nil, launchObs = nil, termObs = nil;
    __block id sysSleepObs = nil, sysWakeObs = nil;
    __block id screenSleepObs = nil, screenWakeObs = nil;
    __block id lockObs = nil, unlockObs = nil;
    __block dispatch_source_t dirSource = nil;
    __block uintptr_t sink = handle;
    __block BOOL sysSleeping = NO, screenSleeping = NO, screenLocked = NO, wasSleeping = NO;

    void (^updatePower)(void) = ^{
        BOOL nowSleeping = sysSleeping || screenSleeping || screenLocked;
        if (nowSleeping != wasSleeping) {
            wasSleeping = nowSleeping;
            if (sink) deliverEvent(sink, nowSleeping ? sleep : wake);
        }
    };

    dispatch_async(dispatch_get_main_queue(), ^{
        @autoreleasepool {
            NSOperationQueue *queue = NSOperationQueue.mainQueue;
            NSNotificationCenter *workspace = NSWorkspace.sharedWorkspace.notificationCenter;
            NSDistributedNotificationCenter *distributed = NSDistributedNotificationCenter.defaultCenter;

            sysSleepObs = [workspace addObserverForName:NSWorkspaceWillSleepNotification object:nil queue:queue
                usingBlock:^(NSNotification *note) {
                    sysSleeping = YES;
                    updatePower();
                }];
            sysWakeObs = [workspace addObserverForName:NSWorkspaceDidWakeNotification object:nil queue:queue
                usingBlock:^(NSNotification *note) {
                    sysSleeping = NO;
                    screenSleeping = NO;
                    updatePower();
                }];
            screenSleepObs = [workspace addObserverForName:NSWorkspaceScreensDidSleepNotification object:nil queue:queue
                usingBlock:^(NSNotification *note) {
                    screenSleeping = YES;
                    updatePower();
                }];
            screenWakeObs = [workspace addObserverForName:NSWorkspaceScreensDidWakeNotification object:nil queue:queue
                usingBlock:^(NSNotification *note) {
                    screenSleeping = NO;
                    updatePower();
                }];
            lockObs = [distributed addObserverForName:@"com.apple.screenIsLocked" object:nil queue:queue
                usingBlock:^(NSNotification *note) {
                    screenLocked = YES;
                    updatePower();
                }];
            unlockObs = [distributed addObserverForName:@"com.apple.screenIsUnlocked" object:nil queue:queue
                usingBlock:^(NSNotification *note) {
                    sysSleeping = NO;
                    screenSleeping = NO;
                    screenLocked = NO;
                    updatePower();
                }];

            if (desktop) {
                playerObs = [distributed addObserverForName:@"com.spotify.client.PlaybackStateChanged" object:nil queue:queue
                    usingBlock:^(NSNotification *note) {
                        if (sink) deliverEvent(sink, playback);
                    }];
                void (^onSpotifyLifecycle)(NSNotification *) = ^(NSNotification *note) {
                    NSRunningApplication *app = note.userInfo[NSWorkspaceApplicationKey];
                    if ([app.bundleIdentifier isEqualToString:@"com.spotify.client"] && sink) {
                        deliverEvent(sink, playback);
                    }
                };
                launchObs = [workspace addObserverForName:NSWorkspaceDidLaunchApplicationNotification object:nil queue:queue
                    usingBlock:onSpotifyLifecycle];
                termObs = [workspace addObserverForName:NSWorkspaceDidTerminateApplicationNotification object:nil queue:queue
                    usingBlock:onSpotifyLifecycle];
            } else if (watchDir.length > 0) {
                int fd = open(watchDir.fileSystemRepresentation, O_EVTONLY | O_DIRECTORY);
                if (fd >= 0) {
                    dirSource = dispatch_source_create(DISPATCH_SOURCE_TYPE_VNODE, (uintptr_t)fd,
                        DISPATCH_VNODE_WRITE | DISPATCH_VNODE_RENAME, dispatch_get_main_queue());
                    if (dirSource) {
                        dispatch_source_set_event_handler(dirSource, ^{
                            if (sink) deliverEvent(sink, playback);
                        });
                        dispatch_source_set_cancel_handler(dirSource, ^{
                            close(fd);
                        });
                        dispatch_resume(dirSource);
                    } else {
                        close(fd);
                    }
                }
            }
        }
    });

    dispatch_block_t cleanup = ^{
        @autoreleasepool {
            NSNotificationCenter *workspace = NSWorkspace.sharedWorkspace.notificationCenter;
            NSDistributedNotificationCenter *distributed = NSDistributedNotificationCenter.defaultCenter;
            if (sysSleepObs) { [workspace removeObserver:sysSleepObs]; sysSleepObs = nil; }
            if (sysWakeObs) { [workspace removeObserver:sysWakeObs]; sysWakeObs = nil; }
            if (screenSleepObs) { [workspace removeObserver:screenSleepObs]; screenSleepObs = nil; }
            if (screenWakeObs) { [workspace removeObserver:screenWakeObs]; screenWakeObs = nil; }
            if (launchObs) { [workspace removeObserver:launchObs]; launchObs = nil; }
            if (termObs) { [workspace removeObserver:termObs]; termObs = nil; }
            if (lockObs) { [distributed removeObserver:lockObs]; lockObs = nil; }
            if (unlockObs) { [distributed removeObserver:unlockObs]; unlockObs = nil; }
            if (playerObs) { [distributed removeObserver:playerObs]; playerObs = nil; }
            if (dirSource) { dispatch_source_cancel(dirSource); dirSource = nil; }
            sink = 0; // Ignore any callbacks queued before removal.
            finishEvents(handle);
        }
    };
    return (__bridge_retained void *)[cleanup copy];
}

void stopEvents(void *subscription) {
    dispatch_block_t block = (__bridge_transfer dispatch_block_t)subscription;
    dispatch_async(dispatch_get_main_queue(), block);
}
