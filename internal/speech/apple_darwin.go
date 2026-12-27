package speech

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Speech -framework AVFoundation -framework Foundation
#import <Foundation/Foundation.h>
#import <Speech/Speech.h>
#import <AVFoundation/AVFoundation.h>
#include <stdlib.h>
#include <string.h>

static SFSpeechRecognizer *stt_rec(const char *lang) {
	return [[SFSpeechRecognizer alloc] initWithLocale:[NSLocale localeWithLocaleIdentifier:@(lang)]];
}

static int stt_on_device(const char *lang) {
	@autoreleasepool { return stt_rec(lang).supportsOnDeviceRecognition; }
}

// Trả chữ (malloc) hoặc NULL; *code: 0 xong, 1 không có bộ nhận cho tiếng này / đang không dùng được, 2 lỗi (chữ = lời lỗi), 3 hết giờ.
static char *stt_run(const short *pcm, int n, int rate, const char *lang, int local, double limit, int *code) {
	@autoreleasepool {
		SFSpeechRecognizer *r = stt_rec(lang);
		if (!r || !r.isAvailable) { *code = 1; return NULL; }
		r.queue = [NSOperationQueue new]; // mặc định là luồng chính, đang bận vẽ giao diện
		AVAudioFormat *f = [[AVAudioFormat alloc] initWithCommonFormat:AVAudioPCMFormatFloat32 sampleRate:rate channels:1 interleaved:NO];
		AVAudioPCMBuffer *b = [[AVAudioPCMBuffer alloc] initWithPCMFormat:f frameCapacity:n];
		b.frameLength = n;
		float *out = b.floatChannelData[0];
		for (int i = 0; i < n; i++) out[i] = pcm[i] / 32768.0f;
		SFSpeechAudioBufferRecognitionRequest *q = [SFSpeechAudioBufferRecognitionRequest new];
		q.shouldReportPartialResults = NO;
		q.requiresOnDeviceRecognition = local;
		q.taskHint = SFSpeechRecognitionTaskHintDictation;
		[q appendAudioPCMBuffer:b];
		[q endAudio];
		dispatch_semaphore_t done = dispatch_semaphore_create(0);
		__block NSString *text = nil;
		__block NSError *err = nil;
		__block bool over = false;
		SFSpeechRecognitionTask *t = [r recognitionTaskWithRequest:q resultHandler:^(SFSpeechRecognitionResult *res, NSError *e) {
			if (over || (!e && !res.isFinal)) return;
			over = true;
			text = res.bestTranscription.formattedString;
			err = e;
			dispatch_semaphore_signal(done);
		}];
		if (dispatch_semaphore_wait(done, dispatch_time(DISPATCH_TIME_NOW, (int64_t)(limit * NSEC_PER_SEC)))) {
			[t cancel];
			*code = 3;
			return NULL;
		}
		if (err && !text.length) {
			// 1110: không nghe ra lời nào – là kết quả trống, không phải lỗi
			if (err.code == 1110) { *code = 0; return strdup(""); }
			*code = 2;
			return strdup(err.localizedDescription.UTF8String ?: "");
		}
		*code = 0;
		return strdup(text.UTF8String ?: "");
	}
}
*/
import "C"

import (
	"context"
	"errors"
	"unsafe"

	"ghosthand/internal/audio"
)

// Apple – bộ nhận giọng có sẵn của macOS. Tiếng Anh nhận ngay trên máy; tiếng Việt thì Apple nhận trên máy chủ của họ
// (đo 2026-12-27, macOS 26.6: vi-VN không có bộ trên máy). Người gọi phải xin quyền Nhận giọng nói trước.
type Apple struct {
	Lang  string // vi | en
	Local bool   // chỉ nhận trên máy, không gửi đi đâu
}

func (a Apple) locale() string {
	if a.Lang == "en" {
		return "en-US"
	}
	return "vi-VN"
}

// AppleLocal – tiếng này nhận được ngay trên máy.
func AppleLocal(lang string) bool {
	c := C.CString(Apple{Lang: lang}.locale())
	defer C.free(unsafe.Pointer(c))
	return C.stt_on_device(c) != 0
}

func (a Apple) Transcribe(ctx context.Context, pcm []int16) (string, error) {
	if len(pcm) == 0 {
		return "", nil
	}
	type answer struct {
		text string
		err  error
	}
	ch := make(chan answer, 1)
	go func() {
		lang := C.CString(a.locale())
		defer C.free(unsafe.Pointer(lang))
		local := C.int(0)
		if a.Local {
			local = 1
		}
		var code C.int
		s := C.stt_run((*C.short)(&pcm[0]), C.int(len(pcm)), audio.Rate, lang, local, 30, &code)
		defer C.free(unsafe.Pointer(s))
		switch code {
		case 0:
			ch <- answer{text: Clean(C.GoString(s))}
		case 1:
			ch <- answer{err: errors.New("bộ nhận giọng của macOS đang không dùng được – kiểm tra mạng, hoặc chọn cách gọi qua API")}
		case 2:
			ch <- answer{err: errors.New("macOS không nhận được giọng nói: " + C.GoString(s))}
		default:
			ch <- answer{err: errors.New("macOS nhận giọng nói quá lâu – thử lại")}
		}
	}()
	select {
	case r := <-ch:
		return r.text, r.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}
