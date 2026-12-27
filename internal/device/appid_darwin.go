package device

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>
#include <stdlib.h>
#include <string.h>

static char *app_id(const char *name) {
	@autoreleasepool {
		NSString *n = [NSString stringWithUTF8String:name];
		NSWorkspace *ws = NSWorkspace.sharedWorkspace;
		if (!n.length) return NULL;
		if (![n hasPrefix:@"/"] && [ws URLForApplicationWithBundleIdentifier:n]) return strdup(name);
		NSString *path = [n hasPrefix:@"/"] ? n : nil;
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
		if (!path) path = [ws fullPathForApplication:n]; // không có hàm thay thế tìm theo tên
#pragma clang diagnostic pop
		NSString *id = path ? [NSBundle bundleWithPath:path].bundleIdentifier : nil;
		return id ? strdup(id.UTF8String) : NULL;
	}
}
*/
import "C"

import "unsafe"

func appID(name string) string {
	c := C.CString(name)
	defer C.free(unsafe.Pointer(c))
	id := C.app_id(c)
	if id == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(id))
	return C.GoString(id)
}
