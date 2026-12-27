package session

import (
	"context"
	"errors"
	"runtime"
	"sync/atomic"
	"time"

	"ghosthand/internal/device"
	"ghosthand/internal/engine"
)

// Nhường quyền cho người ngồi máy giữa một lượt chạy (31b, 57 B4, 67). Hai nguồn báo chạm chạy song song:
//   - cảm biến vật lý (Deps.Physical): phím, nút, cuộn, dời chuột – biết ngay, không nhầm với engine;
//   - so vị trí chuột (Deps.Touch): dự phòng khi thiếu quyền, và là cách duy nhất thấy người đang điều khiển máy từ xa
//     (chuột của họ là sự kiện phần mềm).
//
// Chạm → tạm dừng + nhả nút đang giữ; máy yên đủ lâu thì tự chạy tiếp. Esc → dừng tới khi bấm Tiếp tục; Esc hai lần liền →
// dừng hẳn.

// escTwice – hai lần Esc cách nhau không quá ngần này là dừng hẳn.
const escTwice = 500 * time.Millisecond

// sensorOwns – chuột vừa có sự kiện vật lý trong khoảng này thì phần so vị trí nhường cảm biến xét.
const sensorOwns = 250 * time.Millisecond

type handover struct {
	m      *Manager
	ctx    context.Context
	eng    *engine.Engine
	in     *device.TrackingInput
	held   *device.HeldInput
	yields bool // người dùng chạm máy thì nhường; false: chỉ nghe chuột cho node Chỉ chỗ
	guided bool // lượt chỉ khoanh chỗ, không tự bấm / gõ: chuột phím là của người dùng, chạm không phải chen tay – chỉ Esc còn tác dụng
	ai     bool // Esc làm phím tạm dừng chỉ ở lượt AI; lượt người dùng Esc là phím thường

	touches  atomic.Int64 // số lần chạm: lần chờ cũ (đã Tiếp tục rồi lại chạm) tự thôi, không chạy tiếp sớm theo hạn cũ
	physMove atomic.Int64 // Unix nano lần chuột vật lý nhúc nhích gần nhất (cả rung nhẹ chưa tính là chạm)
	lastPhys atomic.Int64 // Unix nano lần chạm vật lý gần nhất – đang gõ mà chuột đứng yên vẫn là đang dùng máy
}

// watch theo dõi tới khi lượt chạy xong.
func (h *handover) watch() {
	if h.yields && !h.guided {
		go h.watchPointer()
	}
	go func() {
		h.m.sensing.Store(true)
		err := h.m.deps.Physical(h.ctx, h.physical())
		h.m.sensing.Store(false)
		if errors.Is(err, device.ErrPhysLost) && h.ctx.Err() == nil && h.yields {
			h.touch(device.TouchLost)
		}
	}()
}

// watchPointer – so vị trí chuột tới khi lượt chạy xong.
func (h *handover) watchPointer() {
	h.m.deps.Touch(h.ctx, h.in, h.eng.Paused, func() {
		if time.Since(time.Unix(0, h.physMove.Load())) > sensorOwns { // cảm biến đang thấy chuột này: để nó quyết (bỏ qua rung nhẹ)
			h.touch(device.TouchMouse)
		}
	})
}

// physical – hàm nhận sự kiện của cảm biến (gọi tuần tự trên một luồng).
func (h *handover) physical() func(device.PhysEvent) {
	var filter device.TouchFilter
	var lastEsc time.Time
	keys := h.m.deps.YieldKeys()
	return func(e device.PhysEvent) {
		if e.Kind == device.PhysButton || e.Kind == device.PhysKey {
			h.m.lastPress.Store(e.At.UnixNano())
		}
		if e.Kind == device.PhysButton && h.eng.UserPressed(e.X, e.Y) {
			return
		}
		if !h.yields {
			return
		}
		if e.Kind == device.PhysMove {
			// Windows: SetCursorPos của engine có thể tới hook mà không mang cờ "phần mềm tạo"
			if runtime.GOOS == "windows" && h.in.EngineAt(e.X, e.Y) {
				return
			}
			h.physMove.Store(e.At.UnixNano())
		}
		hit, by := filter.Feed(e)
		if by == device.TouchEsc && !h.ai {
			by = device.TouchKey
		}
		if !hit || by == device.TouchKey && !keys || h.guided && by != device.TouchEsc {
			return
		}
		h.lastPhys.Store(e.At.UnixNano())
		if by == device.TouchEsc {
			if !lastEsc.IsZero() && e.At.Sub(lastEsc) <= escTwice {
				h.m.StopWith(StopByEsc)
				return
			}
			lastEsc = e.At
		}
		if by == device.TouchButton || by == device.TouchScroll { // bấm nút trên thanh mini / cửa sổ app là điều khiển app
			if own, err := h.m.deps.OwnAt(e.X, e.Y); err == nil && own {
				return
			}
		}
		h.touch(by)
	}
}

// touch – người dùng chạm máy: tạm dừng, nhả nút đang giữ, hẹn tự chạy tiếp (57 B4) trừ khi chạm bằng Esc / mất cảm
// biến – hai trường hợp đó chờ người dùng bấm Tiếp tục.
func (h *handover) touch(by string) {
	stay := by == device.TouchEsc || by == device.TouchLost
	if !h.eng.PauseTouchedBy(by) {
		if stay {
			h.eng.HoldPause(by) // đang nhường sẵn: bỏ hẹn chạy tiếp
		}
		return
	}
	h.held.ReleaseAll()
	n := h.touches.Add(1)
	d := h.m.deps.TouchResume()
	if d <= 0 || stay {
		h.eng.HoldPause("")
		return
	}
	stale := func() bool { return h.touches.Load() != n || !h.eng.WillResume() }
	last := func() time.Time { return time.Unix(0, h.lastPhys.Load()) }
	go func() {
		if h.m.deps.Still(h.ctx, d, last, stale, h.eng.SetResumeAt) && !stale() {
			h.eng.Resume()
		}
	}()
}

// PressedByHand – trong khoảng within vừa rồi có người bấm chuột / phím thật (cảm biến 67). known = false: không có cảm biến
// (thiếu quyền) nên không biết. Dùng để câu trả lời trên thẻ duyệt không do phần mềm khác bấm hộ (70).
func (m *Manager) PressedByHand(within time.Duration) (yes, known bool) {
	if !m.sensing.Load() {
		return false, false
	}
	return time.Since(time.Unix(0, m.lastPress.Load())) <= within, true
}
