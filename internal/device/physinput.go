package device

import (
	"context"
	"errors"
	"sync/atomic"
	"time"
)

// Cảm biến chuột / phím vật lý (67): biết người ngồi máy vừa chạm chuột hay bàn phím, phân biệt với thao tác do phần
// mềm tạo (engine, app khác). Chỉ báo *loại* sự kiện – không bao giờ mang mã phím.

type PhysKind uint8

const (
	PhysMove PhysKind = iota
	PhysButton
	PhysScroll
	PhysKey
	PhysEsc
	physLost // nội bộ: hệ điều hành tắt cảm biến
)

// PhysEvent – một sự kiện phần cứng. DX, DY: độ dời của riêng sự kiện (PhysMove) – vị trí con trỏ gồm cả phần engine
// đang đưa chuột đi nên không dùng để đo tay người.
type PhysEvent struct {
	Kind         PhysKind
	X, Y, DX, DY int
	At           time.Time
}

var (
	// ErrPhysUnsupported – không tạo được cảm biến (thiếu quyền, hệ điều hành không có).
	ErrPhysUnsupported = errors.New("không nghe được chuột / phím vật lý (thiếu quyền Accessibility / Input Monitoring)")
	// ErrPhysLost – cảm biến đang chạy thì mất: không còn biết người dùng có chạm máy hay không.
	ErrPhysLost = errors.New("mất cảm biến chuột / phím vật lý")
)

// HasPhysicalSensor thử tạo cảm biến rồi bỏ ngay – cảnh báo trước khi AI chạy khi không nghe được phím / nút.
func HasPhysicalSensor() bool {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return !errors.Is(WatchPhysical(ctx, func(PhysEvent) {}), ErrPhysUnsupported)
}

// Loại chạm (TouchFilter.Feed, Progress.TouchBy).
const (
	TouchMouse  = "mouse"
	TouchButton = "button"
	TouchScroll = "scroll"
	TouchKey    = "key"
	TouchEsc    = "esc"
	TouchLost   = "lost"
)

// Chuột rung / bàn lắc không tính: phải dời quá touchMovePx trong touchMoveIn.
const (
	touchMovePx = 6
	touchMoveIn = 250 * time.Millisecond
)

// TouchFilter gộp sự kiện vật lý thành "người dùng chạm máy / không". Nút, cuộn, phím tính ngay ở sự kiện đầu.
type TouchFilter struct {
	from   time.Time // bắt đầu cửa sổ đo đang tính
	dx, dy int
}

// Feed nhận một sự kiện; touched + by = loại chạm.
func (f *TouchFilter) Feed(e PhysEvent) (touched bool, by string) {
	switch e.Kind {
	case PhysButton:
		return true, TouchButton
	case PhysScroll:
		return true, TouchScroll
	case PhysKey:
		return true, TouchKey
	case PhysEsc:
		return true, TouchEsc
	case PhysMove:
		if e.At.Sub(f.from) > touchMoveIn {
			f.from, f.dx, f.dy = e.At, 0, 0
		}
		f.dx, f.dy = f.dx+e.DX, f.dy+e.DY
		if f.dx*f.dx+f.dy*f.dy > touchMovePx*touchMovePx {
			f.from = time.Time{} // đếm lại từ đầu cho lần chạm kế
			return true, TouchMouse
		}
	}
	return false, ""
}

// physIgnore – mã phím hệ điều hành của phím tắt app (F6 / F8 / F10): bấm để điều khiển app, không phải chen tay.
var physIgnore atomic.Pointer[[]uint16]

// IgnorePhysKeys đặt các phím không tính là chạm (app gọi lúc đăng ký phím tắt).
func IgnorePhysKeys(codes ...uint16) { physIgnore.Store(&codes) }

func ignoredPhysKeys() []uint16 {
	if p := physIgnore.Load(); p != nil {
		return *p
	}
	return nil
}
