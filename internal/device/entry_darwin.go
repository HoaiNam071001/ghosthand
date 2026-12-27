package device

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework ApplicationServices -framework AppKit -framework Carbon
#include <ApplicationServices/ApplicationServices.h>
#include <Carbon/Carbon.h>
#import <AppKit/AppKit.h>
#include <stdlib.h>
#include <string.h>

typedef struct { int state; int pid; unsigned long win; double x, y, w, h; char *app; } entry_info;

static CFTypeRef entry_attr(AXUIElementRef el, CFStringRef name) {
	CFTypeRef v = NULL;
	return AXUIElementCopyAttributeValue(el, name, &v) == kAXErrorSuccess ? v : NULL;
}

static bool entry_is(CFTypeRef v, CFStringRef want) {
	return v && CFGetTypeID(v) == CFStringGetTypeID() && CFEqual(v, want);
}

// Secure Input là công tắc chung cả máy (Terminal "Secure Keyboard Entry", trình quản lý mật khẩu quên tắt cũng bật) – chỉ
// tính khi chính app đang ở trước bật nó.
static bool entry_secure_by(pid_t front) {
	if (!IsSecureEventInputEnabled()) return false;
	CFDictionaryRef d = CGSessionCopyCurrentDictionary();
	if (!d) return true;
	int owner = 0;
	CFNumberRef n = CFDictionaryGetValue(d, CFSTR("kCGSSessionSecureInputPID"));
	if (n && CFGetTypeID(n) == CFNumberGetTypeID()) CFNumberGetValue(n, kCFNumberIntType, &owner);
	CFRelease(d);
	return owner == 0 || owner == front;
}

// Vai trò chỉ là khung chứa: Chrome / Electron chưa dựng cây trả về cửa sổ / vùng web thay cho ô thật.
static bool entry_container(CFTypeRef role) {
	return !role || entry_is(role, kAXWindowRole) || entry_is(role, CFSTR("AXWebArea")) || entry_is(role, kAXGroupRole) ||
		entry_is(role, kAXScrollAreaRole) || entry_is(role, kAXApplicationRole) || entry_is(role, kAXUnknownRole);
}

// state: 0 không biết, 1 ô thường, 2 ô mật khẩu.
static entry_info entry_read(void) {
	entry_info out = {0};
	AXUIElementRef sys = AXUIElementCreateSystemWide();
	AXUIElementSetMessagingTimeout(sys, 0.15); // app treo không kéo cả lần chạy
	CFTypeRef el = entry_attr(sys, kAXFocusedUIElementAttribute);
	pid_t pid = 0;
	if (el) AXUIElementGetPid(el, &pid);
	if (!pid) pid = NSWorkspace.sharedWorkspace.frontmostApplication.processIdentifier;
	out.pid = pid;
	NSString *name = [NSRunningApplication runningApplicationWithProcessIdentifier:pid].localizedName;
	out.app = strdup(name ? name.UTF8String : "");
	CFTypeRef role = NULL, sub = NULL;
	if (el) {
		AXUIElementSetMessagingTimeout(el, 0.15);
		role = entry_attr(el, kAXRoleAttribute);
		sub = entry_attr(el, kAXSubroleAttribute);
		CFTypeRef win = entry_attr(el, kAXWindowAttribute);
		if (win) { out.win = CFHash(win); CFRelease(win); }
		CFTypeRef pos = entry_attr(el, kAXPositionAttribute), size = entry_attr(el, kAXSizeAttribute);
		CGPoint p; CGSize s;
		if (pos && size && AXValueGetValue(pos, kAXValueCGPointType, &p) && AXValueGetValue(size, kAXValueCGSizeType, &s)) {
			out.x = p.x; out.y = p.y; out.w = s.width; out.h = s.height;
		}
		if (pos) CFRelease(pos);
		if (size) CFRelease(size);
	}
	if (entry_is(sub, kAXSecureTextFieldSubrole)) out.state = 2;
	else if (el && !entry_container(role)) out.state = 1; // app nói rõ là ô khác: theo app, kệ Secure Input
	else {
		out.state = entry_secure_by(pid) ? 2 : 0;
		out.w = 0; // khung của vùng chứa, không phải của ô
	}
	if (role) CFRelease(role);
	if (sub) CFRelease(sub);
	if (el) CFRelease(el);
	CFRelease(sys);
	return out;
}
*/
import "C"

import (
	"unsafe"

	"ghosthand/internal/model"
)

func readEntry() Entry {
	i := C.entry_read()
	defer C.free(unsafe.Pointer(i.app))
	e := Entry{State: EntryState(i.state), App: C.GoString(i.app), PID: int(i.pid), WindowID: uint64(i.win)}
	if i.w > 0 {
		e.Box = model.Rect{X: int(i.x), Y: int(i.y), W: int(i.w), H: int(i.h)}
	}
	return e
}
