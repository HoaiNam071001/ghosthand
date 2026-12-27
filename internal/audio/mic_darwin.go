package audio

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AudioToolbox -framework CoreAudio -framework Foundation
#include <AudioToolbox/AudioToolbox.h>
#include <pthread.h>
#include <stdlib.h>
#include <string.h>

#define RING (16000 * 4)
#define FRAME 800 // 50 ms

typedef struct {
	AudioQueueRef q;
	pthread_mutex_t mu;
	short ring[RING];
	long wr, rd; // số mẫu đã ghi / đã đọc từ đầu
} mic;

// Luồng của AudioQueue: chép vào vòng đệm, Go tự tới lấy. Go chậm quá 4 giây thì mất phần cũ nhất.
static void mic_cb(void *u, AudioQueueRef q, AudioQueueBufferRef b, const AudioTimeStamp *t, UInt32 n, const AudioStreamPacketDescription *d) {
	mic *m = u;
	const short *s = b->mAudioData;
	long c = b->mAudioDataByteSize / 2;
	pthread_mutex_lock(&m->mu);
	for (long i = 0; i < c; i++) m->ring[(m->wr++) % RING] = s[i];
	if (m->wr - m->rd > RING) m->rd = m->wr - RING;
	pthread_mutex_unlock(&m->mu);
	AudioQueueEnqueueBuffer(q, b, 0, NULL);
}

static void mic_close(mic *m) {
	AudioQueueStop(m->q, true);
	AudioQueueDispose(m->q, true); // chờ xong lượt gọi lại cuối nên free được ngay
	pthread_mutex_destroy(&m->mu);
	free(m);
}

static mic *mic_open(int rate, int *err) {
	mic *m = calloc(1, sizeof(mic));
	pthread_mutex_init(&m->mu, NULL);
	AudioStreamBasicDescription f = {0};
	f.mSampleRate = rate;
	f.mFormatID = kAudioFormatLinearPCM;
	f.mFormatFlags = kLinearPCMFormatFlagIsSignedInteger | kLinearPCMFormatFlagIsPacked;
	f.mBitsPerChannel = 16;
	f.mChannelsPerFrame = f.mFramesPerPacket = 1;
	f.mBytesPerFrame = f.mBytesPerPacket = 2;
	*err = AudioQueueNewInput(&f, mic_cb, m, NULL, NULL, 0, &m->q);
	if (*err) { pthread_mutex_destroy(&m->mu); free(m); return NULL; }
	for (int i = 0; i < 4 && !*err; i++) {
		AudioQueueBufferRef b;
		*err = AudioQueueAllocateBuffer(m->q, FRAME * 2, &b);
		if (!*err) *err = AudioQueueEnqueueBuffer(m->q, b, 0, NULL);
	}
	if (!*err) *err = AudioQueueStart(m->q, NULL);
	if (*err) { mic_close(m); return NULL; }
	return m;
}

static int mic_read(mic *m, short *out, int max) {
	pthread_mutex_lock(&m->mu);
	int n = 0;
	while (n < max && m->rd < m->wr) out[n++] = m->ring[(m->rd++) % RING];
	pthread_mutex_unlock(&m->mu);
	return n;
}
*/
import "C"

import (
	"context"
	"fmt"
	"time"
)

// Record mở micro và đưa từng khúc âm cho on tới khi ctx xong. Người gọi phải kiểm quyền micro trước (package perm): thiếu quyền thì
// macOS vẫn cho mở nhưng chỉ trả im lặng.
func Record(ctx context.Context, on func(pcm []int16)) error {
	var code C.int
	m := C.mic_open(Rate, &code)
	if m == nil {
		return fmt.Errorf("%w (mã %d)", ErrNoMic, int(code))
	}
	defer C.mic_close(m)
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	buf := make([]int16, Rate)
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
		if n := int(C.mic_read(m, (*C.short)(&buf[0]), C.int(len(buf)))); n > 0 {
			on(append([]int16(nil), buf[:n]...))
		}
	}
}
