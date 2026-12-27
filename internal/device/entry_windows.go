package device

import (
	"unsafe"

	"ghosthand/internal/model"
)

// Ô đang nhận phím trên Windows qua UI Automation (68).

const propIsPassword = 30019

// readEntry đọc phần tử đang focus, hỏi IsPassword, rồi đọc phần tử focus lần nữa: focus nhảy đúng lúc đang hỏi thì câu trả
// lời là của ô cũ → không biết.
func readEntry() Entry {
	fg, _, _ := procGetForegroundWindow.Call()
	base := Entry{WindowID: uint64(fg)}
	if fg != 0 {
		base.PID = int(hwndPID(fg))
		base.App = processName(uint32(base.PID))
	}
	out := base
	if late := onCOM(comPoint, func() {
		if uiaInit() != nil {
			return
		}
		el := uiaFocused()
		if el == nil {
			return
		}
		defer el.release()
		var v variant
		// ignoreDefault: app không hỗ trợ thì trả đối tượng NotSupported (VT_UNKNOWN) thay vì "false"
		if vcall(el, "GetCurrentPropertyValueEx", 11, propIsPassword, 1, uintptr(unsafe.Pointer(&v))) != nil {
			return
		}
		defer v.clear()
		if v.vt != vtBool {
			return
		}
		again := uiaFocused()
		if again == nil {
			return
		}
		defer again.release()
		var same int32
		if vcall(uiaAuto, "CompareElements", 3, uintptr(unsafe.Pointer(el)), uintptr(unsafe.Pointer(again)), uintptr(unsafe.Pointer(&same))) != nil || same == 0 {
			return
		}
		if out.State = EntryProtected; int16(v.val) == 0 {
			out.State = EntryClear
		}
		var r struct{ L, T, R, B int32 }
		if vcall(el, "get_CurrentBoundingRectangle", 43, uintptr(unsafe.Pointer(&r))) == nil {
			out.Box = model.Rect{X: int(r.L), Y: int(r.T), W: int(r.R - r.L), H: int(r.B - r.T)}
		}
	}); late != nil {
		return base // không biết
	}
	return out
}

// uiaFocused – phần tử đang focus (nil = không đọc được); gọi trên luồng COM.
func uiaFocused() *comObj {
	var el *comObj
	if vcall(uiaAuto, "GetFocusedElement", 8, uintptr(unsafe.Pointer(&el))) != nil {
		return nil
	}
	return el
}
