package engine

import (
	"context"
	"errors"

	"ghosthand/internal/device"
	"ghosthand/internal/model"
)

// Nhường người dùng giữa lúc thao tác (67): chạm máy → tạm dừng ngay, thứ đang giữ được nhả (phiên gọi
// device.HeldInput.ReleaseAll). Giữ chuột thì nhấn lại phần còn lại sau khi chạy tiếp; kéo / vẽ / dãy phím có phím kèm đã
// thả ở chỗ dở thì không làm tiếp được → lỗi interrupted. Bấm nút Tạm dừng (không phải chạm máy) thì kéo / vẽ vẫn giữ nút
// chờ như trước – người dùng chủ động dừng, thả giữa chừng mới là hỏng việc.

// errInterrupted – đang kéo / giữ phím kèm thì người dùng chạm máy (StepError code interrupted).
var errInterrupted = errors.New("người dùng chạm máy khi đang kéo / giữ phím nên đã thả ra giữa chừng – chạy lại node này từ đầu")

// holdTickMs – nhịp xem có tạm dừng không khi đang giữ chuột.
const holdTickMs = 50

// strayTol – chuột lệch quá chừng này px so với chỗ engine vừa đặt = có người dời (khớp sai số của WatchTouch).
const strayTol = 2

// PauseTouchedBy tạm dừng vì người dùng chạm máy; by = loại chạm (device.TouchMouse…). false: đang tạm dừng sẵn, hoặc
// đang chờ node Hỏi người dùng – chạm máy chính là để trả lời (56 D1).
func (e *Engine) PauseTouchedBy(by string) bool {
	e.mu.Lock()
	asking := e.prog.Ask != nil
	e.mu.Unlock()
	if asking {
		return false
	}
	was := e.touched.Swap(true) // đặt trước khi dừng: vòng kéo thấy cờ này trước khi kịp đứng chờ mà vẫn giữ nút
	if !e.gate.pause() {
		e.touched.Store(was)
		return false
	}
	e.stay.Store(false)
	e.update(true, func(p *Progress) { p.PausedBy, p.TouchBy = PausedTouch, by })
	return true
}

// HoldPause – đang nhường vì chạm máy thì giữ dừng tới khi bấm Tiếp tục (bỏ hẹn tự chạy tiếp). by ≠ "": ghi lại loại chạm.
func (e *Engine) HoldPause(by string) bool {
	if !e.TouchPaused() {
		return false
	}
	e.stay.Store(true)
	e.update(true, func(p *Progress) {
		p.ResumeAt = 0
		if by != "" {
			p.TouchBy = by
		}
	})
	return true
}

// TouchPaused – đang tạm dừng vì chạm máy (chưa ai bấm Tiếp tục).
func (e *Engine) TouchPaused() bool { return e.touched.Load() && e.gate.paused() }

// WillResume – đang nhường và còn được tự chạy tiếp khi máy yên.
func (e *Engine) WillResume() bool { return e.TouchPaused() && !e.stay.Load() }

// heldSleep – như Sleep nhưng dành cho lúc đang giữ nút kéo: người dùng chạm máy thì errInterrupted.
func (e *Engine) heldSleep(ctx context.Context, ms int) error {
	if err := Sleep(ctx, ms); err != nil {
		return err
	}
	if e.touched.Load() {
		return errInterrupted
	}
	return nil
}

// ready – gọi ngay trước khi nhấn chuột: đang tạm dừng thì chờ; chuột không còn ở chỗ vừa đặt (người dùng dời trong lúc
// chờ, hoặc chạm vào đúng lúc này) thì nhường rồi đưa chuột về lại, không bấm vào chỗ khác. Cuối cùng kiểm tra đích (69) và luật AI (70).
func (e *Engine) ready(ctx context.Context) error {
	for range 5 {
		waited := e.gate.paused()
		if err := e.gate.wait(ctx); err != nil {
			return err
		}
		if !e.strayed() || !waited && e.yield == nil {
			e.markEffect() // trước checkPress: chụp mất cả trăm ms, kiểm tra đích phải sát lúc nhấn
			asked, err := e.checkPress(ctx)
			if err != nil || !asked {
				return err
			}
			e.fx.before = nil
			continue // vừa chờ người dùng duyệt: chuột có thể bị dời – xét lại (việc đã duyệt không hỏi nữa)
		}
		if !waited {
			e.yield(device.TouchMouse)
			if err := e.gate.wait(ctx); err != nil {
				return err
			}
		}
		if err := e.in.Move(e.last.X, e.last.Y); err != nil {
			return err
		}
	}
	return errInterrupted
}

// strayed – chuột lệch khỏi điểm engine vừa đặt. Điểm ngoài mọi màn thì hệ điều hành tự kéo chuột vào trong nên không so.
func (e *Engine) strayed() bool {
	if !e.hasLast || !inAnyRect(e.last, e.displays) {
		return false
	}
	x, y := e.in.Location()
	return max(x-e.last.X, e.last.X-x) > strayTol || max(y-e.last.Y, e.last.Y-y) > strayTol
}

func inAnyRect(p model.Point, rs []model.Rect) bool {
	for _, r := range rs {
		if p.X >= r.X && p.X < r.X+r.W && p.Y >= r.Y && p.Y < r.Y+r.H {
			return true
		}
	}
	return false
}

// hold – node Giữ chuột: giữ đủ ms; tạm dừng thì nhả, chạy tiếp thì đưa chuột về, nhấn lại phần còn thiếu.
func (e *Engine) hold(ctx context.Context, button string, ms int) error {
	in := e.in
	defer in.Toggle(button, false) // luôn nhả chuột, kể cả khi bị huỷ giữa chừng
	for {
		if err := e.ready(ctx); err != nil {
			return err
		}
		if err := in.Toggle(button, true); err != nil {
			return err
		}
		n := e.gate.count()
		for ms > 0 && !e.gate.paused() && e.gate.count() == n { // đếm lần dừng: dừng rồi chạy tiếp giữa hai nhịp vẫn phải nhấn lại
			t := min(ms, holdTickMs)
			if err := Sleep(ctx, t); err != nil {
				return err
			}
			ms -= t
		}
		if ms <= 0 {
			return nil
		}
		if err := in.Toggle(button, false); err != nil {
			return err
		}
		if err := e.gate.wait(ctx); err != nil {
			return err
		}
		if e.hasLast {
			if err := in.Move(e.last.X, e.last.Y); err != nil {
				return err
			}
		}
	}
}
