package device

import "ghosthand/internal/model"

// OverlayPrefix – đầu tên các cửa sổ phủ màn hình của app (viền lúc chạy, chỉ dẫn): bấm xuyên qua nên không phải "cửa sổ tại điểm"
// và không được vào ảnh chụp. Mã C ở capture_darwin.go, target_darwin.go, winfloat chép nguyên chuỗi (annotate_test.go kiểm).
const OverlayPrefix = "ghosthand-"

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
	AppID    string // bundle id / đường dẫn exe, như WindowInfo.AppID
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

// LabelAt – tên phần tử nằm dưới (x, y) theo trợ năng; "" + ok = ô nhập (tên của nó là lời nhắc, không phải nhãn nút). ok = false:
// app không trả lời hoặc phần tử không có tên. Hỏi trong thời gian ngắn, không dựng cả cây.
func LabelAt(x, y int) (label string, ok bool) { return labelAt(x, y) }

// TargetProbe – cách hỏi (Options.Targets của engine); test thay bằng bản giả.
type TargetProbe struct {
	Hit   func(x, y int) (Target, error)
	Front func() (Target, error)
	Label func(x, y int) (string, bool) // nil = không hỏi
	AppID func(name string) string      // bundle id của app tên name, kể cả chưa chạy ("" = không biết)
}

// SystemTargets – TargetProbe thật.
func SystemTargets() *TargetProbe {
	return &TargetProbe{Hit: HitTarget, Front: FrontTarget, Label: LabelAt, AppID: AppID}
}

// AppID – bundle id của app cài trên máy theo tên / đường dẫn (macOS); hệ khác "".
func AppID(name string) string { return appID(name) }
