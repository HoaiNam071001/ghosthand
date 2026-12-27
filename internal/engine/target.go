package engine

import (
	"fmt"

	"ghosthand/internal/device"
	"ghosthand/internal/model"
)

// Kiểm tra đích (69): nhớ cửa sổ nằm dưới điểm bấm lúc tìm thấy / trước khi chuột bắt đầu đi, hỏi lại ngay trước khi nhấn. Giữa
// hai lúc đó thông báo, hộp thoại hay app khác có thể chen lên. Khác cửa sổ thì không nhấn. Chỉ bật khi Options.Targets có: lượt
// AI, Cài đặt → Khi chạy, hoặc node đặt onlyInWindow.

// targetErr – chỗ sắp bấm / gõ không còn là cửa sổ đã nhắm (StepError code target_changed).
type targetErr struct {
	want, got device.Target
	at        model.Point
	typed     int
	typing    bool
	moved     bool // vẫn cửa sổ đó nhưng đã dời, điểm bấm không dời theo được
	redrawn   bool // vẫn cửa sổ đó nhưng chỗ bấm trông khác lúc người dùng duyệt
}

func (e *targetErr) Error() string {
	if e.typing {
		return fmt.Sprintf("app đang nhận phím đổi từ %s sang %s giữa lúc gõ – đã dừng sau %d ký tự", targetName(e.want), targetName(e.got), e.typed)
	}
	if e.redrawn {
		return fmt.Sprintf("chỗ sắp bấm ở %s đã đổi khác lúc người dùng duyệt – chưa bấm gì; nhìn lại rồi làm", targetName(e.want))
	}
	if e.moved {
		return fmt.Sprintf("%s đã dời đi sau lúc tìm thấy chỗ bấm – chưa bấm gì; tìm lại rồi làm", targetName(e.want))
	}
	return fmt.Sprintf("điểm X %d Y %d giờ là %s, không còn là %s – chưa bấm gì", e.at.X, e.at.Y, targetName(e.got), targetName(e.want))
}

func (e *targetErr) detail() map[string]any {
	d := map[string]any{"expected": targetInfo(e.want), "got": targetInfo(e.got)}
	if e.typing {
		d["typed"] = e.typed
		return d
	}
	d["x"], d["y"] = e.at.X, e.at.Y
	if e.moved {
		d["moved"] = true
	}
	if e.redrawn {
		d["redrawn"] = true
	}
	return d
}

func targetInfo(t device.Target) map[string]any {
	return map[string]any{"app": t.App, "title": t.Title}
}

var systemNames = map[string]string{device.SystemDock: "Dock", device.SystemMenuBar: "thanh menu", device.SystemDesktop: "nền màn hình",
	device.SystemTaskbar: "thanh tác vụ"}

func targetName(t device.Target) string {
	if n := systemNames[t.System]; n != "" {
		return n
	}
	if t.Title == "" {
		return fmt.Sprintf("cửa sổ của %q", t.App)
	}
	return fmt.Sprintf("cửa sổ %q (%s)", t.Title, t.App)
}

// elevatedErr – đích chạy quyền cao hơn app này (Windows): hệ điều hành bỏ chuột / phím mà vẫn báo thành công.
type elevatedErr struct{ app string }

func (e *elevatedErr) Error() string {
	return fmt.Sprintf("%q chạy quyền quản trị nên Windows không cho Ghosthand bấm / gõ vào – mở Ghosthand bằng “Run as administrator”, hoặc mở app kia ở quyền thường", e.app)
}

type targetVerdict int

const (
	targetSame    targetVerdict = iota
	targetMoved                 // vẫn cửa sổ đó nhưng đã dời
	targetChanged               // cửa sổ khác
)

// compareTarget so cửa sổ đã nhắm với cửa sổ đang ở đó. Menu / hộp chọn mới xổ của cùng app coi là vẫn đúng chỗ.
func compareTarget(pinned, now device.Target) targetVerdict {
	proc := pinned.PID == now.PID && (pinned.Start == 0 || now.Start == 0 || pinned.Start == now.Start)
	switch {
	case proc && pinned.WindowID == 0: // nhắm cả app, không nhắm cửa sổ nào
		return targetSame
	case !proc || pinned.System != now.System:
		return targetChanged
	case pinned.WindowID == now.WindowID:
		if pinned.System == "" && (pinned.Box.X != now.Box.X || pinned.Box.Y != now.Box.Y) {
			return targetMoved
		}
		return targetSame
	case now.Popup, pinned.Title == "" && now.Title == "": // không tên cả hai: các dải của cùng một cửa sổ toàn màn hình (Chrome macOS)
		return targetSame
	}
	return targetChanged
}
