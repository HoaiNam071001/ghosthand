package doctor

import (
	"context"
	"unsafe"

	"golang.org/x/sys/windows"
)

// FreeSpace – số byte còn trống của ổ chứa dir.
func FreeSpace(dir string) (uint64, error) {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, err
	}
	var free uint64
	err = windows.GetDiskFreeSpaceEx(p, &free, nil, nil)
	return free, err
}

var procGetDpi = windows.NewLazySystemDLL("shcore.dll").NewProc("GetProcessDpiAwareness")

// OS – mức DPI (sai thì toạ độ lệch trên màn hình phóng to) và quyền quản trị.
func OS() []Probe {
	return []Probe{
		{ID: "dpi", Name: "Toạ độ theo pixel thật", Run: func(context.Context) Check {
			var level int32
			if procGetDpi.Find() != nil {
				return Check{State: Skip}
			}
			if hr, _, _ := procGetDpi.Call(0, uintptr(unsafe.Pointer(&level))); hr != 0 {
				return Check{State: Skip}
			}
			if level == 0 {
				return Check{State: Fail, Msg: "Windows đang tự phóng to cửa sổ app – toạ độ bấm sẽ lệch", Fix: "chuột phải ghosthand.exe → Properties → Compatibility → bỏ chọn Override high DPI scaling, rồi mở lại app"}
			}
			return Check{State: OK}
		}},
		{ID: "admin", Name: "Quyền chạy", Run: func(context.Context) Check {
			if windows.GetCurrentProcessToken().IsElevated() {
				return Check{State: OK, Msg: "đang chạy quyền quản trị"}
			}
			return Check{State: OK, Msg: "quyền thường – không bấm được vào app đang chạy quyền quản trị"}
		}},
	}
}
