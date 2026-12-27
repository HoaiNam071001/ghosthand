//go:build darwin

package winfloat

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>
#import <objc/runtime.h>

extern void winfloatReopen(void);

// Bấm icon Dock / mở lại app từ Finder, Spotlight khi app đang chạy. Mặc định AppKit chỉ kích hoạt app, không hiện cửa
// sổ đang ẩn (app mở nền – StartHidden). Không dựa vào hasVisibleWindows: viền quanh màn hình cũng tính là cửa sổ.
static BOOL handle_reopen(id self, SEL _cmd, NSApplication *app, BOOL hasVisible) {
	Class wails = objc_getClass("WailsWindow");
	for (NSWindow *w in [app windows]) if ([w isKindOfClass:wails] && [w isVisible]) return YES;
	winfloatReopen();
	return NO;
}

// Wails v2 không cài applicationShouldHandleReopen → thêm vào lớp delegate của nó. Phải trước khi Wails gắn delegate.
static int install_reopen(void) {
	Class c = objc_getClass("AppDelegate");
	return c && class_addMethod(c, @selector(applicationShouldHandleReopen:hasVisibleWindows:), (IMP)handle_reopen, "c@:@c");
}
*/
import "C"

import "sync/atomic"

var onReopen atomic.Pointer[func()]

// OnReopen đăng ký việc cần làm khi người dùng mở lại app mà cửa sổ đang ẩn / thu nhỏ.
func OnReopen(f func()) { onReopen.Store(&f) }

//export winfloatReopen
func winfloatReopen() {
	if f := onReopen.Load(); f != nil {
		go (*f)() // đang ở luồng chính – hàm của Wails / khoá của App không được chặn nó
	}
}

func installReopen() bool { return C.install_reopen() != 0 }
