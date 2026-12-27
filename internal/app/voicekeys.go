package app

import (
	goruntime "runtime"
	"slices"
	"sync/atomic"

	hook "github.com/robotn/gohook"

	"ghosthand/internal/device"
	"ghosthand/internal/voice"
)

// Phím giữ để nói (75 C3): chỉ nhận phím mà giữ xuống không gõ ra chữ và không phải phím tắt của app (F6, F8, F9, F10).
var voiceKeys = func() map[string]uint16 {
	m := map[string]uint16{"f7": hook.KeycharToRawcode("f7"), "f12": hook.KeycharToRawcode("f12")}
	switch goruntime.GOOS {
	case "darwin": // kVK_RightOption, kVK_RightCommand
		m["ralt"], m["rcmd"] = 61, 54
	case "windows": // VK_RMENU, VK_RCONTROL
		m["ralt"], m["rctrl"] = 0xA5, 0xA3
	}
	return m
}()

func voiceKeyIDs() []string {
	out := []string{}
	for _, id := range []string{"ralt", "rcmd", "rctrl", "f7", "f12"} {
		if _, ok := voiceKeys[id]; ok {
			out = append(out, id)
		}
	}
	return out
}

// voiceKey – mã phím đang dùng (0 = tắt). Luồng nghe phím đọc ở mỗi lần bấm nên không khoá.
type voiceKey struct {
	code atomic.Uint32
	down atomic.Bool
}

func (k *voiceKey) set(id string) {
	code := voiceKeys[id]
	k.code.Store(uint32(code))
	keys := slices.Clone(appKeys())
	if code != 0 {
		keys = append(keys, code)
	}
	device.IgnorePhysKeys(keys...) // giữ phím nói không phải chen tay vào lượt chạy
}

// feedVoice xử lý một phím; true = phím này của giọng nói, chỗ khác không dùng nữa.
func (a *App) feedVoice(ev hook.Event) bool {
	press := ev.Kind == hook.KeyDown || ev.Kind == hook.KeyHold
	if !press && ev.Kind != hook.KeyUp {
		return false
	}
	code := uint16(a.voice.key.code.Load())
	switch {
	case code != 0 && ev.Rawcode == code && press:
		if !a.voice.key.down.Swap(true) {
			a.voice.do(a.voicePress)
		}
		return true
	case code != 0 && ev.Rawcode == code:
		if a.voice.key.down.Swap(false) {
			a.voice.do(a.voice.talk.Release)
		}
		return true
	case press && a.voice.key.down.Load(): // giữ phím này để bấm tổ hợp (⌥ + e…), không phải để nói
		a.voice.do(a.voice.talk.Cancel)
	case press && ev.Rawcode == escKey && a.voice.phase.Load() != voice.Idle:
		a.voice.do(a.voice.talk.Cancel)
	}
	return false
}
