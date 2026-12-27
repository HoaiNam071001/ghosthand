package device

import "unsafe"

// labelAt – tên phần tử UI Automation tại (x, y): trúng chữ / icon bên trong nút thì leo lên vài cha tới nút.
func labelAt(x, y int) (string, bool) {
	var label string
	input := false
	if late := onCOM(comPoint, func() {
		if uiaInit() != nil {
			return
		}
		pt := uintptr(uint32(int32(x))) | uintptr(uint32(int32(y)))<<32 // POINT truyền theo giá trị (x64: một thanh ghi)
		var el, walker *comObj
		if vcall(uiaAuto, "ElementFromPoint", 7, pt, uintptr(unsafe.Pointer(&el))) != nil || el == nil {
			return
		}
		defer func() { el.release() }()
		if vcall(uiaAuto, "get_ControlViewWalker", 14, uintptr(unsafe.Pointer(&walker))) != nil {
			walker = nil
		}
		defer walker.release()
		for i := range 5 {
			var typ int32
			if vcall(el, "get_CurrentControlType", 21, uintptr(unsafe.Pointer(&typ))) != nil || uiaContainer[typ] {
				return
			}
			if i == 0 && (typ == 50003 || typ == 50004) { // ComboBox, Edit
				input = true
				return
			}
			name := uiaName(el)
			if label == "" {
				label = name
			}
			if uiaPressable[typ] {
				if name != "" {
					label = name
				}
				return
			}
			var up *comObj
			if walker == nil || vcall(walker, "GetParentElement", 3, uintptr(unsafe.Pointer(el)), uintptr(unsafe.Pointer(&up))) != nil || up == nil {
				return
			}
			el.release()
			el = up
		}
	}); late != nil {
		return "", false
	}
	label = oneLine(label)
	return label, label != "" || input
}

// uiaPressable – UIA_*ControlTypeId bấm được: Button, CheckBox, Hyperlink, MenuItem, RadioButton, SplitButton.
var uiaPressable = map[int32]bool{50000: true, 50002: true, 50005: true, 50011: true, 50013: true, 50031: true}

// uiaContainer – khung chứa, tên là tiêu đề trang / cửa sổ: Document, Window, Pane.
var uiaContainer = map[int32]bool{50030: true, 50032: true, 50033: true}

func uiaName(el *comObj) string {
	var s uintptr
	if vcall(el, "get_CurrentName", 23, uintptr(unsafe.Pointer(&s))) != nil || s == 0 {
		return ""
	}
	defer procSysFreeString.Call(s)
	return bstr(s)
}
