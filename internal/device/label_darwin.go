package device

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework ApplicationServices -framework Foundation
#include <ApplicationServices/ApplicationServices.h>
#import <Foundation/Foundation.h>
#include <stdlib.h>
#include <string.h>

static NSString *label_str(AXUIElementRef el, CFStringRef name) {
	CFTypeRef v = NULL;
	if (AXUIElementCopyAttributeValue(el, name, &v) != kAXErrorSuccess || !v) return nil;
	id o = (__bridge_transfer id)v;
	if (![o isKindOfClass:NSString.class]) return nil;
	NSString *s = [o stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];
	return s.length ? s : nil;
}

static bool label_pressable(NSString *role) {
	static NSSet *roles;
	static dispatch_once_t once;
	dispatch_once(&once, ^{
		roles = [NSSet setWithObjects:@"AXButton", @"AXLink", @"AXMenuItem", @"AXMenuButton", @"AXPopUpButton", @"AXCheckBox", @"AXRadioButton", nil];
	});
	return role && [roles containsObject:role];
}

// Khung chứa – tên là tiêu đề trang / cửa sổ, không phải nhãn chỗ bấm.
static bool label_container(NSString *role) {
	static NSSet *roles;
	static dispatch_once_t once;
	dispatch_once(&once, ^{
		roles = [NSSet setWithObjects:@"AXWebArea", @"AXWindow", @"AXScrollArea", @"AXApplication", nil];
	});
	return !role || [roles containsObject:role];
}

// Tên nút chứa điểm (x, y): trúng chữ / icon bên trong thì leo lên vài cha tới nút. "" = ô nhập, NULL = không biết.
static char *label_at(double x, double y) {
	AXUIElementRef sys = AXUIElementCreateSystemWide(), el = NULL;
	AXUIElementSetMessagingTimeout(sys, 0.15);
	AXError err = AXUIElementCopyElementAtPosition(sys, x, y, &el);
	CFRelease(sys);
	if (err != kAXErrorSuccess || !el) return NULL;
	NSString *first = nil, *out = nil;
	for (int i = 0; el && i < 5; i++) {
		AXUIElementSetMessagingTimeout(el, 0.15);
		NSString *role = label_str(el, kAXRoleAttribute);
		if (label_container(role)) break;
		if (i == 0 && ([role isEqualToString:@"AXTextField"] || [role isEqualToString:@"AXTextArea"] || [role isEqualToString:@"AXComboBox"])) {
			CFRelease(el);
			return strdup("");
		}
		NSString *name = label_str(el, kAXTitleAttribute) ?: label_str(el, kAXDescriptionAttribute);
		if (!name && [role isEqualToString:@"AXStaticText"]) name = label_str(el, kAXValueAttribute);
		if (!first) first = name;
		if (label_pressable(role)) { out = name ?: first; break; }
		CFTypeRef up = NULL;
		AXUIElementCopyAttributeValue(el, kAXParentAttribute, &up);
		CFRelease(el);
		el = (AXUIElementRef)up;
	}
	if (el) CFRelease(el);
	if (!out) out = first;
	return out ? strdup(out.UTF8String) : NULL;
}
*/
import "C"

import "unsafe"

func labelAt(x, y int) (string, bool) {
	c := C.label_at(C.double(x), C.double(y))
	if c == nil {
		return "", false
	}
	defer C.free(unsafe.Pointer(c))
	return oneLine(C.GoString(c)), true
}
