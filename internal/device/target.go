package device

import "ghosthand/internal/model"

// Cửa sổ thật sự nằm dưới một điểm / đang nhận phím, hỏi ngay trước khi bấm hay gõ (69). Khác model.WindowInfo của
// Windows.List: gồm cả menu, hộp chọn, Dock, thanh menu – thứ một cú bấm có thể rơi vào.

// Phần của hệ điều hành (Target.System).
const (
	SystemDock    = "dock"
	SystemMenuBar = "menubar"
	SystemDesktop = "desktop"
	SystemTaskbar = "taskbar"
)

// Target – cửa sổ trên cùng tại một điểm.
type Target struct {
	WindowID uint64 // CGWindowID / HWND gốc – cùng số với WindowInfo.ID
	PID      int
	Start    int64 // lúc tiến trình bắt đầu (0 = không đọc được) – PID dùng lại không bị nhận nhầm
	App      string
	Title    string
	Box      model.Rect
	Popup    bool   // menu xổ, hộp chọn, chú thích… – cửa sổ phụ của app
	System   string // "" = cửa sổ app
	Elevated bool   // Windows: app chạy quyền cao hơn app này – hệ điều hành lặng lẽ bỏ chuột / phím gửi tới
}

// HitTarget – cửa sổ một cú bấm tại (x, y) sẽ rơi vào.
func HitTarget(x, y int) (Target, error) { return hitTarget(x, y) }

// FrontTarget – app đang nhận phím (WindowID / Box có thể trống).
func FrontTarget() (Target, error) { return frontTarget() }

// TargetProbe – cách hỏi (Options.Targets của engine); test thay bằng bản giả.
type TargetProbe struct {
	Hit   func(x, y int) (Target, error)
	Front func() (Target, error)
}

// SystemTargets – TargetProbe thật.
func SystemTargets() *TargetProbe { return &TargetProbe{Hit: HitTarget, Front: FrontTarget} }
