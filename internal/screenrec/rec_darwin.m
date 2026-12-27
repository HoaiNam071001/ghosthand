// ScreenCaptureKit → AVAssetWriter. Mọi trạng thái chỉ đụng tới trên hàng đợi q.
//
// Khung hình không ghi ngay mà chờ `delay` giây: Go dò ô mật khẩu / app bị giấu theo nhịp thưa hơn thế, nên khi báo đen thì các
// khung vừa chụp trong lúc chưa kịp biết cũng bị bỏ.
#import <AVFoundation/AVFoundation.h>
#import <AppKit/AppKit.h>
#import <CoreMedia/CoreMedia.h>
#import <ScreenCaptureKit/ScreenCaptureKit.h>
#include "rec_darwin.h"

static const int kPool = 8; // khung SCStream cho giữ cùng lúc (tối đa của hệ)

@interface GHFrame : NSObject
@property(nonatomic) CVPixelBufferRef buf;
@property(nonatomic) double at; // giờ máy (CACurrentMediaTime)
@property(nonatomic) BOOL stale; // chụp trong lúc đang đen, chỉ dùng khi sau đó màn hình đứng yên
@end
@implementation GHFrame
- (void)dealloc { CVPixelBufferRelease(_buf); }
@end

API_AVAILABLE(macos(12.3))
@interface GHRec : NSObject <SCStreamOutput, SCStreamDelegate>
@end

@implementation GHRec {
	dispatch_queue_t q;
	dispatch_source_t timer;
	AVAssetWriter *writer;
	AVAssetWriterInput *input;
	AVAssetWriterInputPixelBufferAdaptor *adaptor;
	SCStream *stream;
	CVPixelBufferRef black;
	NSMutableArray<GHFrame *> *pending;
	CVPixelBufferRef latest;
	size_t W, H;
	int fps, frames, failed;
	double delay;
	double base, runAt; // giờ trong video = base + (giờ máy - runAt); lúc nghỉ không tính
	double last;        // giờ trong video của khung cuối
	BOOL running, blank;
}

static double hostNow(void) { return CMTimeGetSeconds(CMClockGetTime(CMClockGetHostTimeClock())); }

static CGDirectDisplayID displayAt(double x, double y) {
	CGDirectDisplayID d = CGMainDisplayID();
	uint32_t n = 0;
	CGDirectDisplayID hit;
	if (CGGetDisplaysWithPoint(CGPointMake(x, y), 1, &hit, &n) == kCGErrorSuccess && n > 0) d = hit;
	return d;
}

- (instancetype)initWithPath:(NSString *)path x:(double)x y:(double)y maxw:(int)maxw fps:(int)f delay:(double)dl {
	if (!(self = [super init])) return nil;
	q = dispatch_queue_create("ghosthand.screenrec", DISPATCH_QUEUE_SERIAL);
	pending = [NSMutableArray array];
	fps = f; delay = dl; last = -1;
	CGDirectDisplayID d = displayAt(x, y);
	CGDisplayModeRef mode = CGDisplayCopyDisplayMode(d);
	if (!mode) return nil;
	double pw = CGDisplayModeGetPixelWidth(mode), ph = CGDisplayModeGetPixelHeight(mode);
	CGDisplayModeRelease(mode);
	if (pw < 2 || ph < 2) return nil;
	double k = pw > maxw ? maxw / pw : 1;
	W = (size_t)(pw * k) & ~(size_t)1; H = (size_t)(ph * k) & ~(size_t)1; // H.264 cần cạnh chẵn

	NSDictionary *attrs = @{ (id)kCVPixelBufferIOSurfacePropertiesKey: @{} };
	if (CVPixelBufferCreate(NULL, W, H, kCVPixelFormatType_420YpCbCr8BiPlanarVideoRange, (__bridge CFDictionaryRef)attrs, &black) != kCVReturnSuccess) return nil;
	CVPixelBufferLockBaseAddress(black, 0);
	memset(CVPixelBufferGetBaseAddressOfPlane(black, 0), 16, CVPixelBufferGetBytesPerRowOfPlane(black, 0) * CVPixelBufferGetHeightOfPlane(black, 0));
	memset(CVPixelBufferGetBaseAddressOfPlane(black, 1), 128, CVPixelBufferGetBytesPerRowOfPlane(black, 1) * CVPixelBufferGetHeightOfPlane(black, 1));
	CVPixelBufferUnlockBaseAddress(black, 0);

	NSError *err = nil;
	writer = [AVAssetWriter assetWriterWithURL:[NSURL fileURLWithPath:path] fileType:AVFileTypeMPEG4 error:&err];
	if (!writer) return nil;
	input = [AVAssetWriterInput assetWriterInputWithMediaType:AVMediaTypeVideo outputSettings:@{
		AVVideoCodecKey: AVVideoCodecTypeH264, AVVideoWidthKey: @(W), AVVideoHeightKey: @(H),
		AVVideoCompressionPropertiesKey: @{ AVVideoAverageBitRateKey: @(1500000), AVVideoExpectedSourceFrameRateKey: @(fps), AVVideoMaxKeyFrameIntervalDurationKey: @(10) },
	}];
	input.expectsMediaDataInRealTime = YES;
	adaptor = [AVAssetWriterInputPixelBufferAdaptor assetWriterInputPixelBufferAdaptorWithAssetWriterInput:input sourcePixelBufferAttributes:nil];
	if (![writer canAddInput:input]) return nil;
	[writer addInput:input];
	if (![writer startWriting]) return nil;
	[writer startSessionAtSourceTime:kCMTimeZero];

	timer = dispatch_source_create(DISPATCH_SOURCE_TYPE_TIMER, 0, 0, q);
	dispatch_source_set_timer(timer, DISPATCH_TIME_NOW, NSEC_PER_SEC / fps, NSEC_PER_SEC / 50);
	__weak GHRec *me = self;
	dispatch_source_set_event_handler(timer, ^{ [me flushUntil:hostNow()]; });
	dispatch_resume(timer);
	return self;
}

- (void)dealloc {
	CVPixelBufferRelease(black);
	CVPixelBufferRelease(latest);
}

// Trên q từ đây.
- (void)write:(CVPixelBufferRef)buf at:(double)host {
	if (failed || !input.readyForMoreMediaData) return; // nghẽn thì mất một khung, không giữ lại
	double t = MAX(base + (host - runAt), last + 0.001);
	if (t < 0) t = 0;
	if (![adaptor appendPixelBuffer:buf withPresentationTime:CMTimeMakeWithSeconds(t, 60000)]) { failed = 2; return; }
	last = t;
	frames++;
}

- (void)flushUntil:(double)now {
	if (!running || blank) return;
	while (pending.count && (now - pending[0].at >= delay || (int)pending.count > kPool - 3)) {
		GHFrame *f = pending[0];
		[pending removeObjectAtIndex:0];
		[self write:f.buf at:f.at];
	}
}

- (void)push:(CVPixelBufferRef)buf at:(double)at stale:(BOOL)stale {
	if (pending.lastObject.stale) [pending removeLastObject];
	GHFrame *f = [GHFrame new];
	f.buf = CVPixelBufferRetain(buf); f.at = at; f.stale = stale;
	[pending addObject:f];
}

- (void)stream:(SCStream *)s didOutputSampleBuffer:(CMSampleBufferRef)sb ofType:(SCStreamOutputType)type {
	if (type != SCStreamOutputTypeScreen || s != stream || !running) return;
	CVPixelBufferRef buf = CMSampleBufferGetImageBuffer(sb);
	if (!buf) return; // màn hình không đổi: khung trước giữ nguyên trong video
	CVPixelBufferRetain(buf);
	CVPixelBufferRelease(latest);
	latest = buf;
	if (!blank) [self push:buf at:hostNow() stale:NO];
}

- (void)stream:(SCStream *)s didStopWithError:(NSError *)error {
	dispatch_async(q, ^{ if (s == self->stream) { self->stream = nil; self->failed = 1; } });
}

- (void)setBlank:(BOOL)on {
	dispatch_sync(q, ^{
		if (on == self->blank) return;
		self->blank = on;
		if (!self->running) return;
		if (on) {
			[self->pending removeAllObjects];
			[self write:self->black at:hostNow()];
		} else if (self->latest) {
			[self push:self->latest at:hostNow() stale:YES];
		}
	});
}

- (int)startX:(double)x y:(double)y hide:(NSSet<NSNumber *> *)hide {
	__block int rc = 1;
	dispatch_semaphore_t sem = dispatch_semaphore_create(0);
	CGDirectDisplayID want = displayAt(x, y);
	[SCShareableContent getShareableContentExcludingDesktopWindows:NO onScreenWindowsOnly:NO completionHandler:^(SCShareableContent *content, NSError *err) {
		SCDisplay *disp = nil;
		for (SCDisplay *d in content.displays) if (d.displayID == want) disp = d;
		if (err || !disp) { rc = 2; dispatch_semaphore_signal(sem); return; }
		NSMutableArray<SCRunningApplication *> *drop = [NSMutableArray array];
		NSMutableSet<NSNumber *> *left = [hide mutableCopy];
		for (SCRunningApplication *app in content.applications) {
			// thanh mini, viền của chính app nhấp nháy suốt – bỏ khỏi hình cho nhẹ file
			if (app.processID == getpid() || [hide containsObject:@(app.processID)]) [drop addObject:app];
			[left removeObject:@(app.processID)];
		}
		if (left.count) { rc = 3; dispatch_semaphore_signal(sem); return; } // app phải giấu mà hệ chưa liệt kê: chưa quay
		SCContentFilter *filter = [[SCContentFilter alloc] initWithDisplay:disp excludingApplications:drop exceptingWindows:@[]];
		dispatch_async(self->q, ^{
			void (^done)(NSError *) = ^(NSError *e) { rc = e ? 4 : 0; dispatch_semaphore_signal(sem); };
			if (self->stream) { [self->stream updateContentFilter:filter completionHandler:done]; return; }
			SCStreamConfiguration *c = [SCStreamConfiguration new];
			c.width = self->W; c.height = self->H;
			c.minimumFrameInterval = CMTimeMake(1, self->fps);
			c.pixelFormat = kCVPixelFormatType_420YpCbCr8BiPlanarVideoRange;
			c.queueDepth = kPool;
			c.showsCursor = YES;
			c.scalesToFit = YES;
			SCStream *s = [[SCStream alloc] initWithFilter:filter configuration:c delegate:self];
			NSError *e = nil;
			if (![s addStreamOutput:self type:SCStreamOutputTypeScreen sampleHandlerQueue:self->q error:&e]) { done(e); return; }
			self->stream = s;
			self->runAt = hostNow();
			self->running = YES;
			if (self->blank) [self write:self->black at:self->runAt];
			[s startCaptureWithCompletionHandler:^(NSError *e2) {
				if (e2) dispatch_async(self->q, ^{ if (self->stream == s) { self->stream = nil; self->running = NO; } });
				done(e2);
			}];
		});
	}];
	if (dispatch_semaphore_wait(sem, dispatch_time(DISPATCH_TIME_NOW, 5 * NSEC_PER_SEC)) != 0) return 5;
	return rc;
}

- (void)pause {
	__block SCStream *s = nil;
	dispatch_sync(q, ^{
		if (!self->running) return;
		double now = hostNow();
		[self flushUntil:now];
		[self->pending removeAllObjects]; // chưa đủ lâu để biết có phải che không
		self->base = MAX(self->base + (now - self->runAt), self->last + 0.1);
		self->running = NO;
		CVPixelBufferRelease(self->latest);
		self->latest = NULL;
		s = self->stream;
		self->stream = nil;
	});
	if (!s) return;
	dispatch_semaphore_t sem = dispatch_semaphore_create(0);
	[s stopCaptureWithCompletionHandler:^(NSError *e) { dispatch_semaphore_signal(sem); }];
	dispatch_semaphore_wait(sem, dispatch_time(DISPATCH_TIME_NOW, 2 * NSEC_PER_SEC));
}

- (int)failure {
	__block int f;
	dispatch_sync(q, ^{ f = self->failed; });
	return f;
}

- (int)close {
	[self pause];
	__block int n = 0;
	dispatch_sync(q, ^{
		dispatch_source_cancel(self->timer);
		n = self->failed == 2 ? -1 : self->frames;
		if (n > 0) {
			[self->input markAsFinished];
			[self->writer endSessionAtSourceTime:CMTimeMakeWithSeconds(MAX(self->base, self->last), 60000)];
		}
	});
	if (n <= 0) { [writer cancelWriting]; return n; }
	dispatch_semaphore_t sem = dispatch_semaphore_create(0);
	[writer finishWritingWithCompletionHandler:^{ dispatch_semaphore_signal(sem); }];
	if (dispatch_semaphore_wait(sem, dispatch_time(DISPATCH_TIME_NOW, 2 * NSEC_PER_SEC)) != 0) return -2;
	return writer.status == AVAssetWriterStatusCompleted ? n : -1;
}
@end

int rec_supported(void) {
	if (@available(macOS 12.3, *)) return 1;
	return 0;
}

void *rec_open(const char *path, double x, double y, int maxw, int fps, double delay) {
	if (@available(macOS 12.3, *)) {
		@autoreleasepool {
			GHRec *r = [[GHRec alloc] initWithPath:@(path) x:x y:y maxw:maxw fps:fps delay:delay];
			return r ? (void *)CFBridgingRetain(r) : NULL;
		}
	}
	return NULL;
}

int rec_start(void *r, double x, double y, const int *hide, int n) {
	if (@available(macOS 12.3, *)) {
		@autoreleasepool {
			NSMutableSet *s = [NSMutableSet set];
			for (int i = 0; i < n; i++) [s addObject:@(hide[i])];
			return [(__bridge GHRec *)r startX:x y:y hide:s];
		}
	}
	return 10;
}

void rec_blank(void *r, int on) {
	if (@available(macOS 12.3, *)) @autoreleasepool { [(__bridge GHRec *)r setBlank:on != 0]; }
}

void rec_pause(void *r) {
	if (@available(macOS 12.3, *)) @autoreleasepool { [(__bridge GHRec *)r pause]; }
}

int rec_failed(void *r) {
	if (@available(macOS 12.3, *)) @autoreleasepool { return [(__bridge GHRec *)r failure]; }
	return 1;
}

int rec_close(void *r) {
	if (@available(macOS 12.3, *)) @autoreleasepool { return [(GHRec *)CFBridgingRelease(r) close]; }
	return -1;
}
