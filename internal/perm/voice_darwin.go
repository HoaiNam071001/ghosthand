package perm

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework AVFoundation -framework Speech
#import <Foundation/Foundation.h>
#import <AVFoundation/AVFoundation.h>
#import <Speech/Speech.h>

// 0 chưa hỏi, 1 bị cấm, 2 bị từ chối, 3 đã cấp – hai khung của Apple đánh số khác nhau, đổi về một kiểu.
static int mic_state(void) { return (int)[AVCaptureDevice authorizationStatusForMediaType:AVMediaTypeAudio]; }
static int speech_state(void) {
	switch ([SFSpeechRecognizer authorizationStatus]) {
	case SFSpeechRecognizerAuthorizationStatusAuthorized: return 3;
	case SFSpeechRecognizerAuthorizationStatusDenied: return 2;
	case SFSpeechRecognizerAuthorizationStatusRestricted: return 1;
	default: return 0;
	}
}

// Thiếu dòng giải thích trong Info.plist thì macOS giết app ngay lúc xin quyền (bản chạy bằng wails dev / go test).
static int has_usage(const char *key) { return [NSBundle.mainBundle objectForInfoDictionaryKey:@(key)] != nil; }

static void voice_ask(int speech, double limit) {
	dispatch_semaphore_t s = dispatch_semaphore_create(0);
	if (speech) [SFSpeechRecognizer requestAuthorization:^(SFSpeechRecognizerAuthorizationStatus st) { dispatch_semaphore_signal(s); }];
	else [AVCaptureDevice requestAccessForMediaType:AVMediaTypeAudio completionHandler:^(BOOL ok) { dispatch_semaphore_signal(s); }];
	dispatch_semaphore_wait(s, dispatch_time(DISPATCH_TIME_NOW, (int64_t)(limit * NSEC_PER_SEC)));
}
*/
import "C"

import "unsafe"

func voicePerm(id ID, ask bool) (State, string) {
	key, speech := "NSMicrophoneUsageDescription", C.int(0)
	if id == SpeechRecognition {
		key, speech = "NSSpeechRecognitionUsageDescription", 1
	}
	read := func() C.int {
		if speech == 1 {
			return C.speech_state()
		}
		return C.mic_state()
	}
	st := read()
	if st == 0 {
		c := C.CString(key)
		defer C.free(unsafe.Pointer(c))
		switch {
		case C.has_usage(c) == 0:
			return Denied, "Bản chạy thử này không xin được quyền – dùng bản đã đóng gói"
		case ask:
			C.voice_ask(speech, 60)
			st = read()
		}
	}
	switch st {
	case 3:
		return Granted, ""
	case 0:
		return Unknown, "Chưa hỏi lần nào – bấm Cấp quyền"
	}
	return Denied, ""
}
