package annotate

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework QuartzCore
#import <Cocoa/Cocoa.h>
#import <QuartzCore/QuartzCore.h>
#include <stdlib.h>

// Một miếng của lớp vẽ, toạ độ robotgo (gốc trên trái màn chính): ảnh (pix) hoặc dòng chữ (s). sx, sy = tâm màn chứa nó.
typedef struct { double sx, sy, x, y, w, h; void *pix; int pw, ph; char *s; double size; } ann_part;

static CALayer *ann_layer(ann_part p, NSRect screen, CGFloat mainH) {
	CALayer *l;
	if (p.pix) {
		CFDataRef d = CFDataCreate(NULL, p.pix, (CFIndex)p.pw * p.ph * 4);
		CGDataProviderRef src = CGDataProviderCreateWithCFData(d);
		CGColorSpaceRef cs = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
		CGImageRef img = CGImageCreate(p.pw, p.ph, 8, 32, (size_t)p.pw * 4, cs, (CGBitmapInfo)kCGImageAlphaPremultipliedLast | kCGBitmapByteOrder32Big, src, NULL, false, kCGRenderingIntentDefault);
		l = [CALayer layer];
		l.contents = (__bridge_transfer id)img;
		CGColorSpaceRelease(cs);
		CGDataProviderRelease(src);
		CFRelease(d);
	} else {
		CATextLayer *t = [CATextLayer layer];
		NSFont *f = [NSFont systemFontOfSize:p.size weight:NSFontWeightSemibold];
		t.font = (__bridge CFTypeRef)f;
		t.fontSize = p.size;
		t.string = [NSString stringWithUTF8String:p.s] ?: @"";
		t.foregroundColor = NSColor.whiteColor.CGColor;
		t.alignmentMode = kCAAlignmentCenter;
		t.truncationMode = kCATruncationEnd;
		t.contentsScale = 2;
		l = t;
		CGFloat line = ceil(f.ascender - f.descender); // CATextLayer canh trên: tự đưa vào giữa theo chiều cao
		p.y += (p.h - line) / 2;
		p.h = line;
	}
	l.frame = CGRectMake(p.x - screen.origin.x, mainH - p.y - p.h - screen.origin.y, p.w, p.h);
	return l;
}

// Cửa sổ như viền lúc chạy (runborder): không kích hoạt, chuột xuyên qua, hiện trên app toàn màn hình, không vào ảnh chụp.
static NSPanel *ann_panel(void) {
	NSPanel *p = [[NSPanel alloc] initWithContentRect:NSMakeRect(0, 0, 100, 100)
		styleMask:NSWindowStyleMaskBorderless | NSWindowStyleMaskNonactivatingPanel backing:NSBackingStoreBuffered defer:NO];
	[p setTitle:@"ghosthand-annotate"];
	[p setOpaque:NO];
	[p setBackgroundColor:[NSColor clearColor]];
	[p setHasShadow:NO];
	[p setIgnoresMouseEvents:YES];
	[p setReleasedWhenClosed:NO];
	[p setHidesOnDeactivate:NO];
	[p setFloatingPanel:YES];
	[p setLevel:NSScreenSaverWindowLevel];
	[p setSharingType:NSWindowSharingNone];
	[p setCollectionBehavior:NSWindowCollectionBehaviorCanJoinAllSpaces | NSWindowCollectionBehaviorFullScreenAuxiliary |
		NSWindowCollectionBehaviorStationary | NSWindowCollectionBehaviorIgnoresCycle];
	[[p contentView] setWantsLayer:YES];
	return p;
}

static NSMutableArray<NSPanel *> *ann_panels; // mỗi màn một cửa sổ, chỉ luồng chính đụng tới

// parts chuyển quyền sở hữu: giải phóng sau khi dựng xong lớp vẽ.
static void ann_show(ann_part *parts, int n) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (!ann_panels) ann_panels = [NSMutableArray array];
		NSArray<NSScreen *> *screens = [NSScreen screens];
		CGFloat mainH = [[screens firstObject] frame].size.height;
		while (ann_panels.count < screens.count) [ann_panels addObject:ann_panel()];
		[CATransaction begin];
		[CATransaction setDisableActions:YES];
		for (NSUInteger i = 0; i < ann_panels.count; i++) {
			NSPanel *panel = ann_panels[i];
			CALayer *root = [[panel contentView] layer];
			root.sublayers = nil;
			if (i >= screens.count) { [panel orderOut:nil]; continue; }
			NSRect frame = [screens[i] frame];
			for (int k = 0; k < n; k++)
				if (NSPointInRect(NSMakePoint(parts[k].sx, mainH - parts[k].sy), frame)) [root addSublayer:ann_layer(parts[k], frame, mainH)];
			if (root.sublayers.count == 0) { [panel orderOut:nil]; continue; }
			[panel setFrame:frame display:NO];
			[panel orderFrontRegardless];
		}
		[CATransaction commit];
		for (int k = 0; k < n; k++) { free(parts[k].pix); free(parts[k].s); }
		free(parts);
	});
}
*/
import "C"

import (
	"unsafe"

	"ghosthand/internal/model"
)

const pixelsPerPoint = 2 // vẽ đủ nét cho màn Retina; màn thường hệ điều hành tự thu nhỏ

func show(placed []Placed) {
	var parts []C.ann_part
	add := func(p Placed, r model.Rect, part C.ann_part) {
		part.sx, part.sy = C.double(p.Screen.X)+C.double(p.Screen.W)/2, C.double(p.Screen.Y)+C.double(p.Screen.H)/2
		part.x, part.y, part.w, part.h = C.double(r.X), C.double(r.Y), C.double(r.W), C.double(r.H)
		parts = append(parts, part)
	}
	for _, p := range placed {
		img := p.Render(pixelsPerPoint)
		if len(img.Pix) == 0 {
			continue
		}
		add(p, p.Bounds(), C.ann_part{pix: C.CBytes(img.Pix), pw: C.int(img.Rect.Dx()), ph: C.int(img.Rect.Dy())})
	}
	for _, p := range placed { // chữ sau cùng: không hình nào đè lên lời
		for _, t := range p.Texts() {
			add(p, t.Box, C.ann_part{s: C.CString(t.S), size: C.double(t.Size)})
		}
	}
	size := C.size_t(len(parts)) * C.size_t(unsafe.Sizeof(C.ann_part{}))
	if size == 0 {
		C.ann_show(nil, 0)
		return
	}
	mem := (*C.ann_part)(C.malloc(size))
	copy(unsafe.Slice(mem, len(parts)), parts)
	C.ann_show(mem, C.int(len(parts)))
}

func hide() { C.ann_show(nil, 0) }
