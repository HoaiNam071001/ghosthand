package device

import (
	"context"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// Cảm biến vật lý trên Windows: hook mức thấp WH_MOUSE_LL / WH_KEYBOARD_LL. Không dùng chung với gohook (hotkey.go) –
// gohook không cho biết cờ "do phần mềm tạo". Hook phải trả trong vài ms (quá LowLevelHooksTimeout thì Windows lặng lẽ
// gỡ) nên chỉ đẩy vào hàng đợi rồi đi tiếp.
var (
	procSetHook    = user32.NewProc("SetWindowsHookExW")
	procUnhook     = user32.NewProc("UnhookWindowsHookEx")
	procNextHook   = user32.NewProc("CallNextHookEx")
	procGetMessage = user32.NewProc("GetMessageW")
	procPostThread = user32.NewProc("PostThreadMessageW")
	procThreadID   = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentThreadId")
)

const (
	whKeyboardLL = 13
	whMouseLL    = 14
	wmQuit       = 0x0012
	wmKeyDown    = 0x0100
	wmSysKeyDown = 0x0104
	wmMouseMove  = 0x0200
	wmLButton    = 0x0201
	wmRButton    = 0x0204
	wmMButton    = 0x0207
	wmMouseWheel = 0x020A
	wmXButton    = 0x020B
	wmHWheel     = 0x020E
	vkEscape     = 0x1B
	// LLMHF_INJECTED | LLMHF_LOWER_IL_INJECTED; LLKHF_LOWER_IL_INJECTED | LLKHF_INJECTED
	mouseInjected = 0x01 | 0x02
	keyInjected   = 0x02 | 0x10
	physQueue     = 256
)

type (
	msllHook struct {
		X, Y      int32
		MouseData uint32
		Flags     uint32
		Time      uint32
		Extra     uintptr
	}
	kbdllHook struct {
		VK, Scan, Flags, Time uint32
		Extra                 uintptr
	}
	physWatch struct {
		ch   chan PhysEvent
		full atomic.Bool // hàng đợi đầy mà phải bỏ phím / nút → coi như mất cảm biến
		skip []uint16
		held [256]bool // phím đang giữ – hook không báo sự kiện lặp
	}
)

// physCur – lần nghe đang chạy (mỗi lúc một phiên chạy). Callback đăng ký một lần: syscall.NewCallback không giải phóng.
var (
	physCur     atomic.Pointer[physWatch]
	physMouseCB = syscall.NewCallback(physMouseProc)
	physKeyCB   = syscall.NewCallback(physKeyProc)
)

func (w *physWatch) push(e PhysEvent) {
	e.At = time.Now()
	select {
	case w.ch <- e:
	default:
		if e.Kind != PhysMove {
			w.full.Store(true)
		}
	}
}

func physMouseProc(code, wp uintptr, info *msllHook) uintptr {
	if w := physCur.Load(); w != nil && int32(code) >= 0 && info.Flags&mouseInjected == 0 {
		e := PhysEvent{Kind: PhysButton, X: int(info.X), Y: int(info.Y)}
		switch wp {
		case wmMouseMove: // hook chạy trước khi con trỏ dời: độ dời = điểm mới – vị trí đang đứng
			x, y := cursorPos()
			e.Kind, e.DX, e.DY = PhysMove, e.X-x, e.Y-y
			w.push(e)
		case wmMouseWheel, wmHWheel:
			e.Kind = PhysScroll
			w.push(e)
		case wmLButton, wmRButton, wmMButton, wmXButton:
			w.push(e)
		}
	}
	r, _, _ := procNextHook.Call(0, code, wp, uintptr(unsafe.Pointer(info)))
	return r
}

func physKeyProc(code, wp uintptr, info *kbdllHook) uintptr {
	if w := physCur.Load(); w != nil && int32(code) >= 0 && info.Flags&keyInjected == 0 {
		down, vk := wp == wmKeyDown || wp == wmSysKeyDown, info.VK&0xFF
		repeat := down && w.held[vk]
		w.held[vk] = down
		if down && !repeat && !modifierVK(vk) && !w.skipped(vk) {
			kind := PhysKey
			if vk == vkEscape {
				kind = PhysEsc
			}
			w.push(PhysEvent{Kind: kind})
		}
	}
	r, _, _ := procNextHook.Call(0, code, wp, uintptr(unsafe.Pointer(info)))
	return r
}

// modifierVK – Shift / Ctrl / Alt / Win đứng một mình chưa phải gõ.
func modifierVK(vk uint32) bool {
	return vk >= 0x10 && vk <= 0x12 || vk >= 0xA0 && vk <= 0xA5 || vk == 0x5B || vk == 0x5C
}

func (w *physWatch) skipped(vk uint32) bool {
	for _, c := range w.skip {
		if uint32(c) == vk {
			return true
		}
	}
	return false
}

// WatchPhysical gọi on cho mỗi sự kiện chuột / phím vật lý tới khi ctx xong (trả nil). ErrPhysUnsupported: không đặt
// được hook; ErrPhysLost: người đọc không theo kịp nên đã bỏ sự kiện.
func WatchPhysical(ctx context.Context, on func(PhysEvent)) error {
	w := &physWatch{ch: make(chan PhysEvent, physQueue), skip: ignoredPhysKeys()}
	ready, ended := make(chan uintptr, 1), make(chan struct{})
	go func() {
		defer close(ended)
		runtime.LockOSThread() // hook gắn với luồng tạo ra nó, luồng đó phải bơm tin nhắn
		defer runtime.UnlockOSThread()
		mouse, _, _ := procSetHook.Call(whMouseLL, physMouseCB, 0, 0)
		key, _, _ := procSetHook.Call(whKeyboardLL, physKeyCB, 0, 0)
		for _, h := range []uintptr{mouse, key} {
			if h != 0 {
				defer procUnhook.Call(h)
			}
		}
		if mouse == 0 || key == 0 {
			ready <- 0
			return
		}
		var m [64]byte                                                // MSG (48 byte trên 64-bit)
		procPeekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 0) // tạo hàng đợi tin nhắn trước khi ai đó gửi WM_QUIT
		tid, _, _ := procThreadID.Call()
		physCur.Store(w)
		defer physCur.CompareAndSwap(w, nil)
		ready <- tid
		for {
			if r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
				return
			}
		}
	}()
	tid := <-ready
	if tid == 0 {
		<-ended
		return ErrPhysUnsupported
	}
	defer func() {
		procPostThread.Call(tid, wmQuit, 0, 0)
		<-ended
	}()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ended:
			return ErrPhysLost
		case e := <-w.ch:
			on(e)
			if w.full.Load() {
				return ErrPhysLost
			}
		}
	}
}

var procPeekMessage = user32.NewProc("PeekMessageW")
