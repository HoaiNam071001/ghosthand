package device

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework CoreGraphics -framework AppKit -framework Foundation
#include <CoreGraphics/CoreGraphics.h>
#import <AppKit/AppKit.h>
#include <libproc.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

typedef struct { int found; unsigned int id; int pid; long long start; char *app, *bundle, *title; double x, y, w, h; int layer; } target_info;

static long long target_start(pid_t pid) {
	struct proc_bsdinfo i;
	return proc_pidinfo(pid, PROC_PIDTBSDINFO, 0, &i, sizeof(i)) == sizeof(i) ? (long long)i.pbi_start_tvsec : 0;
}

static void target_app(target_info *o, NSString *fallback) {
	NSRunningApplication *r = [NSRunningApplication runningApplicationWithProcessIdentifier:o->pid];
	NSString *n = r.localizedName, *b = r.bundleIdentifier;
	if (!n) n = fallback;
	o->app = strdup(n ? n.UTF8String : "");
	o->bundle = strdup(b ? b.UTF8String : "");
	o->start = target_start(o->pid);
}

// Cửa sổ của Dock phủ kín cả màn nhưng click xuyên qua ngoài thanh Dock: chỉ tính khi điểm nằm ở dải Dock (phần màn hình
// ngoài vùng làm việc, không phải thanh menu).
static bool target_in_dock(CGPoint p) {
	NSArray<NSScreen *> *screens = NSScreen.screens;
	if (screens.count == 0) return true;
	double top = screens[0].frame.size.height; // NSScreen: gốc dưới trái màn chính
	NSPoint q = NSMakePoint(p.x, top - p.y);
	for (NSScreen *s in screens) {
		if (!NSPointInRect(q, s.frame)) continue;
		NSRect v = s.visibleFrame;
		return q.x < NSMinX(v) || q.x >= NSMaxX(v) || q.y < NSMinY(v);
	}
	return false;
}

// Cửa sổ trên cùng tại điểm (point, gốc trên trái màn chính), mọi layer. found: 1 có, 0 không có cửa sổ nào, -1 không đọc
// được danh sách. Bỏ cửa sổ trong suốt hẳn, các lớp phủ của app (OverlayPrefix, click xuyên qua) và lớp phủ của hệ thống từ mức trợ năng trở lên
// (con trỏ chuột cũng là một cửa sổ ở đó).
static target_info target_at(double x, double y) {
	target_info o = {0};
	CFArrayRef all = CGWindowListCopyWindowInfo(kCGWindowListOptionOnScreenOnly | kCGWindowListExcludeDesktopElements, kCGNullWindowID);
	if (!all) { o.found = -1; return o; }
	NSArray *list = (__bridge_transfer NSArray *)all;
	CGPoint p = CGPointMake(x, y);
	int top = CGWindowLevelForKey(kCGAssistiveTechHighWindowLevelKey), dock = CGWindowLevelForKey(kCGDockWindowLevelKey);
	for (NSDictionary *d in list) {
		int layer = [d[(id)kCGWindowLayer] intValue];
		if (layer >= top || [d[(id)kCGWindowAlpha] doubleValue] < 0.01) continue;
		pid_t pid = [d[(id)kCGWindowOwnerPID] intValue];
		if (pid == getpid() && [d[(id)kCGWindowName] hasPrefix:@"ghosthand-"]) continue;
		CGRect b;
		if (!CGRectMakeWithDictionaryRepresentation((__bridge CFDictionaryRef)d[(id)kCGWindowBounds], &b)) continue;
		if (!CGRectContainsPoint(b, p)) continue;
		if (layer == dock && !target_in_dock(p)) continue;
		NSString *title = d[(id)kCGWindowName];
		o.found = 1;
		o.id = [d[(id)kCGWindowNumber] unsignedIntValue];
		o.pid = pid;
		o.layer = layer;
		o.title = strdup(title ? title.UTF8String : "");
		o.x = b.origin.x; o.y = b.origin.y; o.w = b.size.width; o.h = b.size.height;
		target_app(&o, d[(id)kCGWindowOwnerName]);
		return o;
	}
	return o;
}

static target_info target_front(void) {
	target_info o = {0};
	NSRunningApplication *a = NSWorkspace.sharedWorkspace.frontmostApplication;
	if (!a) return o;
	o.found = 1;
	o.pid = a.processIdentifier;
	target_app(&o, nil);
	return o;
}

static int target_dock_layer(void) { return CGWindowLevelForKey(kCGDockWindowLevelKey); }
static int target_menu_layer(void) { return CGWindowLevelForKey(kCGMainMenuWindowLevelKey); }
static int target_status_layer(void) { return CGWindowLevelForKey(kCGStatusWindowLevelKey); }
*/
import "C"

import (
	"errors"
	"os"
	"unsafe"

	"ghosthand/internal/model"
)

var errNoWindowList = errors.New("không đọc được danh sách cửa sổ")

func hitTarget(x, y int) (Target, error) {
	i := C.target_at(C.double(x), C.double(y))
	switch i.found {
	case -1:
		return Target{}, errNoWindowList
	case 0:
		return Target{App: "Finder", System: SystemDesktop}, nil
	}
	defer C.free(unsafe.Pointer(i.app))
	defer C.free(unsafe.Pointer(i.bundle))
	defer C.free(unsafe.Pointer(i.title))
	t := Target{WindowID: uint64(i.id), PID: int(i.pid), Start: int64(i.start), App: C.GoString(i.app), AppID: C.GoString(i.bundle), Title: C.GoString(i.title),
		Box:   model.Rect{X: int(i.x), Y: int(i.y), W: int(i.w), H: int(i.h)},
		Popup: i.layer > 0}
	switch i.layer {
	case C.target_dock_layer():
		t.System = SystemDock
	case C.target_menu_layer(), C.target_status_layer():
		if t.Box.H < 60 { // app cũng đặt cửa sổ nổi ở mức này
			t.System = SystemMenuBar
		}
	}
	return t, nil
}

func frontTarget() (Target, error) {
	i := C.target_front()
	if i.found == 0 {
		return Target{}, errors.New("không đọc được app đang ở trước")
	}
	defer C.free(unsafe.Pointer(i.app))
	defer C.free(unsafe.Pointer(i.bundle))
	return Target{PID: int(i.pid), Start: int64(i.start), App: C.GoString(i.app), AppID: C.GoString(i.bundle)}, nil
}

// OwnWindowAt – cửa sổ trên cùng tại (x, y) thuộc app này (SelfGuardInput).
func OwnWindowAt(x, y int) (bool, error) {
	t, err := hitTarget(x, y)
	return err == nil && t.PID == os.Getpid(), err
}

// OwnFront – app này đang ở trước (nhận phím).
func OwnFront() (bool, error) {
	t, err := frontTarget()
	return err == nil && t.PID == os.Getpid(), nil
}
