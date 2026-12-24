package ui

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa
#include <stdlib.h>
#include <string.h>
#import <Cocoa/Cocoa.h>

static NSOpenPanel *folderPanel(NSString *title, NSString *start) {
	NSOpenPanel *p = [NSOpenPanel openPanel];
	p.canChooseDirectories = YES;
	p.canChooseFiles = NO;
	p.allowsMultipleSelection = NO;
	p.canCreateDirectories = YES;
	p.message = title;
	p.prompt = @"Choose";
	if (start.length > 0) {
		p.directoryURL = [NSURL fileURLWithPath:start isDirectory:YES];
	}
	return p;
}

static NSOpenPanel *openPanel; // the panel showing, if any (main thread only)

// raisePanel brings the panel that's showing to the front.
static void raisePanel(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		[NSApp activateIgnoringOtherApps:YES];
		[openPanel makeKeyAndOrderFront:nil];
	});
}

// chosen is the panel's folder as a malloc'd path, or NULL: NSURL's
// fileSystemRepresentation gives NULL rather than raising.
static char *chosen(NSOpenPanel *p) {
	const char *path = p.URL.fileSystemRepresentation;
	return path ? strdup(path) : NULL;
}

// chooseFolder shows the folder window in this app, on the main thread, and
// waits for it: the chosen folder (malloc'd), or NULL if cancelled.
static char *chooseFolder(const char *title, const char *start) {
	@autoreleasepool {
	NSString *t = [NSString stringWithUTF8String:title];
	NSString *s = [NSString stringWithUTF8String:start];
	__block char *out = NULL;
	if ([NSThread isMainThread]) {
		NSOpenPanel *p = folderPanel(t, s);
		if ([p runModal] == NSModalResponseOK) {
			out = chosen(p);
		}
		return out;
	}
	dispatch_semaphore_t done = dispatch_semaphore_create(0);
	dispatch_async(dispatch_get_main_queue(), ^{
		NSOpenPanel *p = folderPanel(t, s);
		openPanel = p;
		[NSApp activateIgnoringOtherApps:YES];
		[p beginWithCompletionHandler:^(NSModalResponse r) {
			if (r == NSModalResponseOK) {
				out = chosen(p);
			}
			openPanel = nil;
			dispatch_semaphore_signal(done);
		}];
	});
	dispatch_semaphore_wait(done, DISPATCH_TIME_FOREVER);
	return out;
	}
}
*/
import "C"

import (
	"sync"
	"unsafe"
)

// picking is held while a folder window is showing: there's one at a time.
var picking sync.Mutex

// pickFolder shows macOS's own folder window from within the app itself
// (D70), one at a time: asked again while it shows, it brings that one to
// the front, and the second ask counts as cancelled. It was shown by a helper program (zenity's osascript), which macOS
// didn't always let take focus: its sidebar was then greyed out and ignored
// clicks. "" means cancelled.
func pickFolder(title, start string) (string, error) {
	return onePanel(&picking, func() { C.raisePanel() }, func() (string, error) { return showPanel(title, start) })
}

// showPanel shows the folder window and waits for it.
func showPanel(title, start string) (string, error) {
	t, s := C.CString(title), C.CString(start)
	defer C.free(unsafe.Pointer(t))
	defer C.free(unsafe.Pointer(s))
	p := C.chooseFolder(t, s)
	if p == nil {
		return "", nil
	}
	defer C.free(unsafe.Pointer(p))
	return C.GoString(p), nil
}
