package device

/*
#cgo LDFLAGS: -framework ApplicationServices
#include <ApplicationServices/ApplicationServices.h>
#include <pthread.h>
#include <stdatomic.h>
#include <stdlib.h>
#include <unistd.h>

// Một lần nghe: event tap chỉ nghe trên luồng riêng. Callback chỉ ghi 1 gói vào pipe không chặn – làm chậm callback thì
// macOS tự tắt tap.
typedef struct { int32_t kind, x, y, dx, dy; } phys_msg;
typedef struct {
	int fd;
	int nskip;
	uint16_t skip[8];
	CFMachPortRef tap;
	pthread_t thread;
	atomic_int stop;
	double disabledAt; // lần macOS tắt tap gần nhất
	pthread_mutex_t mu;
	pthread_cond_t cond;
	int state; // 0 đang tạo, 1 chạy, -1 không tạo được
} phys_tap;

enum { K_MOVE, K_BUTTON, K_SCROLL, K_KEY, K_ESC, K_LOST };

static void phys_send(phys_tap *t, phys_msg m) {
	if (write(t->fd, &m, sizeof m) == sizeof m || m.kind == K_MOVE) return;
	// pipe đầy: người đọc kẹt – bỏ một lần di chuột thì được, bỏ phím / nút thì phải coi là mất cảm biến
	atomic_store(&t->stop, 2);
}

static CGEventRef phys_cb(CGEventTapProxy proxy, CGEventType type, CGEventRef e, void *user) {
	phys_tap *t = user;
	if (type == kCGEventTapDisabledByTimeout || type == kCGEventTapDisabledByUserInput) {
		double now = CFAbsoluteTimeGetCurrent();
		if (t->disabledAt > 0 && now - t->disabledAt < 10) {
			atomic_store(&t->stop, 2);
		} else {
			t->disabledAt = now;
			CGEventTapEnable(t->tap, true);
		}
		return e;
	}
	// phần cứng có pid nguồn = 0; engine (robotgo), điều khiển từ xa, app khác mang pid của chúng
	if (CGEventGetIntegerValueField(e, kCGEventSourceUnixProcessID) != 0) return e;
	CGPoint p = CGEventGetLocation(e);
	phys_msg m = {K_BUTTON, (int32_t)p.x, (int32_t)p.y, 0, 0};
	switch (type) {
	case kCGEventMouseMoved: case kCGEventLeftMouseDragged: case kCGEventRightMouseDragged: case kCGEventOtherMouseDragged:
		m.kind = K_MOVE;
		m.dx = (int32_t)CGEventGetIntegerValueField(e, kCGMouseEventDeltaX);
		m.dy = (int32_t)CGEventGetIntegerValueField(e, kCGMouseEventDeltaY);
		break;
	case kCGEventScrollWheel:
		// đuôi quán tính của touchpad vẫn tới sau khi nhấc tay – không phải chạm
		if (CGEventGetIntegerValueField(e, kCGScrollWheelEventMomentumPhase) != 0) return e;
		m.kind = K_SCROLL;
		break;
	case kCGEventKeyDown: {
		if (CGEventGetIntegerValueField(e, kCGKeyboardEventAutorepeat)) return e;
		int64_t code = CGEventGetIntegerValueField(e, kCGKeyboardEventKeycode);
		for (int i = 0; i < t->nskip; i++) if (t->skip[i] == code) return e;
		m.kind = code == 53 ? K_ESC : K_KEY; // mã phím dừng ở đây, không gửi đi đâu
		break;
	}
	default:
		break;
	}
	phys_send(t, m);
	return e;
}

static void *phys_loop(void *arg) {
	phys_tap *t = arg;
	CGEventMask mask = CGEventMaskBit(kCGEventMouseMoved) | CGEventMaskBit(kCGEventLeftMouseDragged) |
		CGEventMaskBit(kCGEventRightMouseDragged) | CGEventMaskBit(kCGEventOtherMouseDragged) |
		CGEventMaskBit(kCGEventLeftMouseDown) | CGEventMaskBit(kCGEventRightMouseDown) | CGEventMaskBit(kCGEventOtherMouseDown) |
		CGEventMaskBit(kCGEventScrollWheel) | CGEventMaskBit(kCGEventKeyDown);
	t->tap = CGEventTapCreate(kCGSessionEventTap, kCGHeadInsertEventTap, kCGEventTapOptionListenOnly, mask, phys_cb, t);
	int ok = t->tap != NULL;
	pthread_mutex_lock(&t->mu);
	t->state = ok ? 1 : -1;
	pthread_cond_signal(&t->cond);
	pthread_mutex_unlock(&t->mu);
	if (!ok) return NULL;
	CFRunLoopSourceRef src = CFMachPortCreateRunLoopSource(NULL, t->tap, 0);
	CFRunLoopAddSource(CFRunLoopGetCurrent(), src, kCFRunLoopDefaultMode);
	while (!atomic_load(&t->stop)) CFRunLoopRunInMode(kCFRunLoopDefaultMode, 0.1, true);
	CGEventTapEnable(t->tap, false);
	CFRunLoopRemoveSource(CFRunLoopGetCurrent(), src, kCFRunLoopDefaultMode);
	CFRelease(src);
	CFMachPortInvalidate(t->tap);
	CFRelease(t->tap);
	if (atomic_load(&t->stop) == 2) {
		phys_msg m = {K_LOST, 0, 0, 0, 0};
		(void)!write(t->fd, &m, sizeof m);
	}
	close(t->fd); // người đọc thấy EOF
	return NULL;
}

// phys_start – NULL khi không tạo được tap (thiếu quyền). Nhận quyền sở hữu fd (tự đóng), kể cả khi lỗi.
static phys_tap *phys_start(int fd, const uint16_t *skip, int nskip) {
	phys_tap *t = calloc(1, sizeof *t);
	t->fd = fd;
	t->nskip = nskip > 8 ? 8 : nskip;
	for (int i = 0; i < t->nskip; i++) t->skip[i] = skip[i];
	pthread_mutex_init(&t->mu, NULL);
	pthread_cond_init(&t->cond, NULL);
	if (pthread_create(&t->thread, NULL, phys_loop, t) != 0) { close(fd); free(t); return NULL; }
	pthread_mutex_lock(&t->mu);
	while (t->state == 0) pthread_cond_wait(&t->cond, &t->mu);
	int ok = t->state == 1;
	pthread_mutex_unlock(&t->mu);
	if (ok) return t;
	pthread_join(t->thread, NULL);
	close(fd);
	free(t);
	return NULL;
}

static void phys_stop(phys_tap *t) { int zero = 0; atomic_compare_exchange_strong(&t->stop, &zero, 1); }

static void phys_free(phys_tap *t) {
	pthread_join(t->thread, NULL);
	pthread_mutex_destroy(&t->mu);
	pthread_cond_destroy(&t->cond);
	free(t);
}
*/
import "C"

import (
	"context"
	"encoding/binary"
	"io"
	"os"
	"syscall"
	"time"
	"unsafe"
)

// WatchPhysical gọi on cho mỗi sự kiện chuột / phím vật lý tới khi ctx xong (trả nil). ErrPhysUnsupported: không tạo
// được cảm biến; ErrPhysLost: đang chạy thì mất. Con trỏ ở ô mật khẩu (Secure Input) thì macOS giấu phím với mọi app –
// chuột vẫn thấy.
func WatchPhysical(ctx context.Context, on func(PhysEvent)) error {
	var fds [2]int
	if err := syscall.Pipe(fds[:]); err != nil {
		return ErrPhysUnsupported
	}
	syscall.CloseOnExec(fds[0])
	syscall.CloseOnExec(fds[1])
	syscall.SetNonblock(fds[1], true)
	r := os.NewFile(uintptr(fds[0]), "phys")
	defer r.Close()
	skip := ignoredPhysKeys()
	var first *C.uint16_t
	if len(skip) > 0 {
		first = (*C.uint16_t)(unsafe.Pointer(&skip[0]))
	}
	t := C.phys_start(C.int(fds[1]), first, C.int(len(skip)))
	if t == nil {
		return ErrPhysUnsupported
	}
	defer C.phys_free(t) // sau khi luồng đã thôi (EOF)
	stop := context.AfterFunc(ctx, func() { C.phys_stop(t) })
	defer func() {
		if stop() { // ctx chưa xong mà pipe đã hết: luồng tự dừng
			C.phys_stop(t)
		}
	}()
	buf := make([]byte, 20)
	for {
		if _, err := io.ReadFull(r, buf); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return ErrPhysLost
		}
		v := func(i int) int { return int(int32(binary.NativeEndian.Uint32(buf[i*4:]))) }
		if PhysKind(v(0)) == physLost {
			return ErrPhysLost
		}
		if ctx.Err() == nil {
			on(PhysEvent{Kind: PhysKind(v(0)), X: v(1), Y: v(2), DX: v(3), DY: v(4), At: time.Now()})
		}
	}
}
