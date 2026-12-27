package audio

import (
	"context"
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// waveIn (winmm) thay cho WASAPI: WAVE_MAPPER tự đổi tần số về 16 kHz một kênh, và hỏi cờ xong của từng khúc thay vì nhận gọi lại.
var (
	winmm       = syscall.NewLazyDLL("winmm.dll")
	procOpen    = winmm.NewProc("waveInOpen")
	procPrepare = winmm.NewProc("waveInPrepareHeader")
	procUnprep  = winmm.NewProc("waveInUnprepareHeader")
	procAdd     = winmm.NewProc("waveInAddBuffer")
	procStart   = winmm.NewProc("waveInStart")
	procReset   = winmm.NewProc("waveInReset")
	procClose   = winmm.NewProc("waveInClose")
)

type waveFormat struct {
	tag, channels         uint16
	rate, bytesPerSec     uint32
	blockAlign, bits, ext uint16
}

type waveHdr struct {
	data          uintptr
	size, got     uint32
	user          uintptr
	flags, loops  uint32
	next, reserve uintptr
}

const (
	waveMapper  = ^uintptr(0) // WAVE_MAPPER = (UINT)-1
	whdrDone    = 1
	badDeviceID = 2
	noDriver    = 6
)

// Record mở micro và đưa từng khúc âm cho on tới khi ctx xong. Viết theo tài liệu, chưa chạy thử trên máy Windows thật.
func Record(ctx context.Context, on func(pcm []int16)) error {
	f := waveFormat{tag: 1, channels: 1, rate: Rate, bytesPerSec: Rate * 2, blockAlign: 2, bits: 16}
	var h uintptr
	if r, _, _ := procOpen.Call(uintptr(unsafe.Pointer(&h)), waveMapper&0xFFFFFFFF, uintptr(unsafe.Pointer(&f)), 0, 0, 0); r != 0 {
		if r == badDeviceID || r == noDriver {
			return fmt.Errorf("%w (mã %d)", ErrNoMic, r)
		}
		return fmt.Errorf("%w – mở Settings → Privacy & security → Microphone, bật cho ứng dụng trên máy (mã %d)", ErrDenied, r)
	}
	const frame = Rate / 20
	var hdrs [6]waveHdr
	bufs := make([][frame]int16, len(hdrs))
	size := unsafe.Sizeof(hdrs[0])
	call := func(p *syscall.LazyProc, i int) { p.Call(h, uintptr(unsafe.Pointer(&hdrs[i])), size) }
	defer func() {
		procReset.Call(h) // trả lại mọi khúc đang giữ
		for i := range hdrs {
			call(procUnprep, i)
		}
		procClose.Call(h)
		runtime.KeepAlive(bufs)
		runtime.KeepAlive(&hdrs)
	}()
	for i := range hdrs {
		hdrs[i] = waveHdr{data: uintptr(unsafe.Pointer(&bufs[i][0])), size: frame * 2}
		call(procPrepare, i)
		call(procAdd, i)
	}
	if r, _, _ := procStart.Call(h); r != 0 {
		return fmt.Errorf("%w (mã %d)", ErrNoMic, r)
	}
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	for next := 0; ; {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
		for range hdrs {
			hd := &hdrs[next]
			if hd.flags&whdrDone == 0 {
				break
			}
			if n := int(hd.got / 2); n > 0 {
				on(append([]int16(nil), bufs[next][:n]...))
			}
			hd.flags &^= whdrDone
			hd.got = 0
			call(procAdd, next)
			next = (next + 1) % len(hdrs)
		}
	}
}
