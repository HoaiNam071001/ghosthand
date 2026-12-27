package engine

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"ghosthand/internal/device"
	"ghosthand/internal/model"
)

// Engine ghim cửa sổ đích trước khi đưa chuột đi rồi kiểm lại sát lúc nhấn (69) – so sánh + lỗi ở target.go.

// targetPin – cửa sổ đã nhắm; found = điểm bấm lấy từ thứ tìm thấy trong cửa sổ đó (cửa sổ dời thì điểm dời theo).
type targetPin struct {
	device.Target
	found bool
}

// targeting – trạng thái kiểm tra đích của lần chạy.
type targeting struct {
	probe   *device.TargetProbe  // nil = không kiểm
	fixed   bool                 // kéo / vẽ: điểm cuối không dời theo được nên cửa sổ dời là lỗi
	always  bool                 // kiểm mọi node; false = chỉ node đặt onlyInWindow
	on      bool                 // node đang chạy có kiểm
	pin     *targetPin           // đích của lần nhấn sắp tới
	next    *targetPin           // đích biết trước khi đưa chuột đi (kết quả tìm, cửa sổ của node) – move dùng một lần
	found   map[string]targetPin // node tìm → cửa sổ chứa kết quả (chỉ trong bộ nhớ, không vào lịch sử)
	hit     *device.Target       // cửa sổ lần nhấn gần nhất rơi vào
	unknown bool                 // có lần không hỏi được hệ điều hành
	elevate bool                 // Windows: đích quyền cao hơn thì báo lỗi (mọi nguồn chạy)
}

var nodeRefRe = regexp.MustCompile(`\{\{\s*([A-Za-z]\w*)\.output\b`)

// setTarget – đầu node s (chưa thay biến): bỏ đích node trước; điểm lấy từ {{nX.output…}} thì nhắm cửa sổ nX đã tìm thấy.
func (e *Engine) setTarget(s model.Step) {
	t := &e.target
	t.pin, t.next, t.hit, t.unknown, t.fixed = nil, nil, nil, false, false
	t.on = t.probe != nil && (t.always || s.OnlyInWindow)
	if !t.on || len(s.Points) == 0 {
		return
	}
	for _, v := range []string{s.Points[0].XVar, s.Points[0].YVar} {
		if m := nodeRefRe.FindStringSubmatch(v); m != nil {
			e.aimFound(e.idOf(m[1]))
			return
		}
	}
}

func (e *Engine) idOf(ref string) string {
	for id, s := range e.byID {
		if s.Ref == ref {
			return id
		}
	}
	return ""
}

// noteFound – node id vừa thấy thứ cần tìm ở p: nhớ cửa sổ chứa nó, ghi vào output.
func (e *Engine) noteFound(id string, p model.Point, out map[string]any) {
	t := &e.target
	if !t.on {
		return
	}
	got, err := t.probe.Hit(p.X, p.Y)
	if err != nil {
		return
	}
	if t.found == nil {
		t.found = map[string]targetPin{}
	}
	t.found[id] = targetPin{got, true}
	out["window"], out["windowApp"] = got.Title, got.App
}

// aimFound – lần bấm sắp tới nhắm thứ node id đã thấy.
func (e *Engine) aimFound(id string) {
	if p, ok := e.target.found[id]; ok && e.target.on {
		e.target.next = &p
	}
}

// aimWindow – lần bấm sắp tới nhắm cửa sổ w (onlyInWindow); anyOfApp: node chỉ chọn app, cửa sổ nào của app cũng được.
func (e *Engine) aimWindow(w model.WindowInfo, anyOfApp bool) {
	if !e.target.on {
		return
	}
	pin := targetPin{Target: device.Target{WindowID: w.ID, PID: w.PID, App: w.App, Title: w.Title, Box: w.Box}}
	if anyOfApp {
		pin.WindowID, pin.Title = 0, ""
	}
	e.target.next = &pin
}

// pinTarget – gọi trước khi chuột bắt đầu đi tới (x, y): chốt cửa sổ đích.
func (e *Engine) pinTarget(x, y int) {
	t := &e.target
	if !t.on {
		return
	}
	t.pin, t.next = t.next, nil
	// điểm tính từ kết quả tìm nhưng cộng thêm ra ngoài cửa sổ đó: nhắm theo thứ đang ở điểm bấm
	if t.pin != nil && (!t.pin.found || inAnyRect(model.Point{X: x, Y: y}, []model.Rect{t.pin.Box})) {
		return
	}
	t.pin = nil
	if got, err := t.probe.Hit(x, y); err == nil {
		t.pin = &targetPin{Target: got}
	}
}

// checkTarget – sát trước khi nhấn chuột tại e.last. Cửa sổ dời mà điểm bấm lấy từ thứ tìm thấy → dời theo một lần rồi kiểm lại.
func (e *Engine) checkTarget(ctx context.Context) error {
	t := &e.target
	if !e.hasLast || t.probe == nil {
		return nil
	}
	if !t.on && !t.elevate {
		return nil
	}
	for try := 0; ; try++ {
		got, err := t.probe.Hit(e.last.X, e.last.Y)
		if err != nil {
			t.unknown, t.hit = true, nil // không hỏi được thì bấm như cũ
			return nil
		}
		if got.Elevated {
			return &elevatedErr{got.App}
		}
		if !t.on {
			return nil
		}
		t.hit = &got
		if t.pin == nil {
			return nil
		}
		v := compareTarget(t.pin.Target, got)
		if v == targetSame || v == targetMoved && !t.pin.found {
			return nil
		}
		dx, dy, ok := 0, 0, false
		if t.pin.found {
			dx, dy, ok = e.shifted(got)
		}
		if try > 0 || !ok || t.fixed {
			return &targetErr{want: t.pin.Target, got: got, at: e.last, moved: ok}
		}
		t.pin.Box.X, t.pin.Box.Y = t.pin.Box.X+dx, t.pin.Box.Y+dy
		x, y := e.last.X+dx, e.last.Y+dy
		if err := e.checkCorner(x, y); err != nil {
			return err
		}
		if e.human != nil {
			err = e.glide(ctx, x, y, 0)
		} else {
			e.last = model.Point{X: x, Y: y}
			err = e.in.Move(x, y)
		}
		if err != nil {
			return err
		}
	}
}

// shifted – cửa sổ đã nhắm dời bao nhiêu từ lúc nhắm (got: cửa sổ đang ở điểm bấm); ok = tìm lại được và có dời.
func (e *Engine) shifted(got device.Target) (dx, dy int, ok bool) {
	pin, box := e.target.pin, got.Box
	if got.WindowID != pin.WindowID { // dời hẳn khỏi điểm bấm: tra trong danh sách cửa sổ
		wins, err := e.wins.List()
		if err != nil {
			return 0, 0, false
		}
		found := false
		for _, w := range wins {
			if w.ID == pin.WindowID && !w.Minimized {
				box, found = w.Box, true
			}
		}
		if !found {
			return 0, 0, false
		}
	}
	dx, dy = box.X-pin.Box.X, box.Y-pin.Box.Y
	return dx, dy, dx != 0 || dy != 0
}

// checkElevatedKeys – mọi nguồn chạy: app đang nhận phím quyền cao hơn thì chắc chắn không gõ được.
func (e *Engine) checkElevatedKeys() error {
	if !e.target.elevate {
		return nil
	}
	if got, err := e.target.probe.Front(); err == nil && got.Elevated {
		return &elevatedErr{got.App}
	}
	return nil
}

// typeCheckEvery – nhịp hỏi lại app đang nhận phím khi gõ từng ký tự.
const typeCheckEvery = 100 * time.Millisecond

// typingTarget – app nhận phím lúc bắt đầu gõ; hàm trả về kiểm lại giữa chừng (typed = số ký tự đã gõ). So theo app, không theo
// cửa sổ: hộp gợi ý của ô nhập cũng là cửa sổ.
func (e *Engine) typingTarget() (check func(typed int) error, err error) {
	t := &e.target
	none := func(int) error { return nil }
	if t.probe == nil {
		return none, nil
	}
	if err := e.checkElevatedKeys(); err != nil {
		return none, err
	}
	if !t.on {
		return none, nil
	}
	start, err := t.probe.Front()
	if err != nil {
		t.unknown = true
		return none, nil
	}
	last := time.Now()
	return func(typed int) error {
		if typed > 0 && time.Since(last) < typeCheckEvery {
			return nil
		}
		last = time.Now()
		now, err := t.probe.Front()
		if err != nil || now.PID == start.PID && now.Start == start.Start {
			return nil
		}
		return &targetErr{want: start, got: now, typed: typed, typing: true}
	}, nil
}

// noteTarget – ghi vào output của node chuột: cửa sổ cú bấm rơi vào; rơi vào phần của hệ điều hành thì nhắc.
func (e *Engine) noteTarget(out map[string]any) map[string]any {
	t := &e.target
	if !t.on || t.hit == nil && !t.unknown {
		return out
	}
	if out == nil {
		out = map[string]any{}
	}
	if t.unknown {
		out["targetCheck"] = "unavailable"
	}
	if t.hit != nil {
		if out["windowApp"] != t.hit.App { // trùng app đang ở trước thì window / windowApp đã nói rồi
			out["hitWindow"], out["hitApp"] = t.hit.Title, t.hit.App
		}
		if n := systemNames[t.hit.System]; n != "" {
			out["warning"] = fmt.Sprintf("điểm bấm nằm ở %s, không trúng cửa sổ app nào", n)
		}
	}
	return out
}
