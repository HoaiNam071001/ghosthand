package device

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework CoreGraphics
#import <Foundation/Foundation.h>
#import <CoreGraphics/CoreGraphics.h>
#include <unistd.h>

// Cửa sổ lớn nhất đang hiện của tiến trình này, lớp nào cũng tính: đặt luôn trên cùng thì layer khác 0 nên win_list bỏ qua.
static int own_window(double *x, double *y, double *w, double *h) {
	NSArray *list = (__bridge_transfer NSArray *)CGWindowListCopyWindowInfo(kCGWindowListOptionOnScreenOnly, kCGNullWindowID);
	double best = 0;
	for (NSDictionary *d in list) {
		if ([d[(id)kCGWindowOwnerPID] intValue] != getpid() || [d[(id)kCGWindowAlpha] doubleValue] < 0.01) continue;
		CGRect b;
		if (!CGRectMakeWithDictionaryRepresentation((__bridge CFDictionaryRef)d[(id)kCGWindowBounds], &b)) continue;
		if (b.size.width * b.size.height <= best) continue;
		best = b.size.width * b.size.height;
		*x = b.origin.x; *y = b.origin.y; *w = b.size.width; *h = b.size.height;
	}
	return best > 0;
}
*/
import "C"

import "ghosthand/internal/model"

// OwnWindow – khung cửa sổ của app này đang hiện (false = không hiện). SystemWindows.List bỏ cửa sổ luôn trên cùng / của app.
func OwnWindow() (model.Rect, bool) {
	var x, y, w, h C.double
	if C.own_window(&x, &y, &w, &h) == 0 {
		return model.Rect{}, false
	}
	return model.Rect{X: int(x), Y: int(y), W: int(w), H: int(h)}, true
}
