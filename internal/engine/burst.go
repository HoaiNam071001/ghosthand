package engine

import (
	"context"
	"fmt"
	"slices"
	"time"

	"ghosthand/internal/model"
)

// Cụm thao tác của AI (72, Options.Burst): vài node chạy liền trong một lần gọi mà AI không nhìn màn hình giữa chừng, nên có gì khác
// với lúc AI soạn cụm thì dừng TRƯỚC node kế: cửa sổ trước đổi / dời, màn hình đổi, cú bấm không tác dụng, người dùng vừa
// chạm máy hoặc vừa phải duyệt, hết giờ.

// Lý do dừng cụm (Cut.Why).
const (
	CutTarget   = "target_changed" // cửa sổ đang trước không phải cái cụm đang làm việc, hoặc nó đã dời
	CutNoEffect = "no_effect"      // cú bấm vừa rồi không làm màn hình đổi
	CutApproved = "approved"       // người dùng vừa duyệt một việc – AI nhìn lại rồi mới làm tiếp
	CutTouched  = "user_touched"   // người dùng vừa chạm máy / bấm tạm dừng
	CutTime     = "time"
)

const burstSettleMs = 250

// Burst – chạy theo cụm: tối đa Max, Displays đọc lại bố trí màn hình trước mỗi node.
type Burst struct {
	Max      time.Duration
	Displays func() []model.Rect
}

// Cut – cụm dừng giữa chừng: node Next và các node sau CHƯA chạy.
type Cut struct {
	Why  string `json:"why"`
	Note string `json:"note"`
	Next string `json:"next"` // id node chưa chạy đầu tiên
}

type bursting struct {
	opt      *Burst // nil = không chạy theo cụm
	until    time.Time
	wins     []model.WindowInfo // cửa sổ ngay trước node vừa chạy
	want     model.WindowInfo   // cửa sổ phải đang ở trước khi tới node kế; ID 0 = không biết
	displays []model.Rect
	pauses   int
	asked    bool // người dùng vừa duyệt một việc (decide)
	cut      *Cut
}

// Cut – vì sao cụm dừng giữa chừng (nil = chạy hết, hoặc không chạy theo cụm).
func (e *Engine) Cut() *Cut { return e.burst.cut }

// burstStop – trước khi chạy node s; prev = kết quả node trước (nil: node đầu – chỉ ghi lại hiện trạng). true = dừng cụm ở đây.
func (e *Engine) burstStop(ctx context.Context, s model.Step, prev *model.StepResult) bool {
	b := &e.burst
	if b.opt == nil {
		return false
	}
	ws, _ := e.wins.List()
	if prev == nil {
		b.until, b.pauses, b.displays = time.Now().Add(b.opt.Max), e.gate.count(), b.opt.Displays()
		b.wins, b.want = ws, frontMain(ws)
		return false
	}
	if mouseSteps[e.byID[prev.NodeID].Type] {
		if w := mainAt(b.wins, e.last); w.ID != 0 { // bấm vào cửa sổ nào thì cửa sổ đó lên trước (cú đầu thường kéo app đích lên trên app AI)
			b.want = w
		}
	}
	why, note := e.burstCheck(s, prev, frontMain(ws))
	if why == CutTarget && Sleep(ctx, burstSettleMs) == nil { // app vừa được bấm có khi chưa kịp lên trước
		ws, _ = e.wins.List()
		why, note = e.burstCheck(s, prev, frontMain(ws))
	}
	if why == "" {
		b.wins = ws
		return false
	}
	b.cut = &Cut{Why: why, Note: note, Next: s.ID}
	return true
}

func (e *Engine) burstCheck(s model.Step, prev *model.StepResult, front model.WindowInfo) (why, note string) {
	b := &e.burst
	known := b.want.ID != 0 && front.ID != 0
	switch {
	case b.asked:
		return CutApproved, "người dùng vừa duyệt một việc"
	case e.gate.count() != b.pauses:
		return CutTouched, "người dùng vừa chạm máy hoặc tạm dừng"
	case prev.Effect != nil && prev.Effect.Verdict == model.EffectNone && mouseSteps[e.byID[prev.NodeID].Type] && !e.alreadyIn(s):
		return CutNoEffect, prev.Ref + " bấm xong mà màn hình không đổi"
	case known && front.ID != b.want.ID:
		return CutTarget, fmt.Sprintf("cửa sổ đang trước là %q (%s), không phải %q (%s)", front.Title, front.App, b.want.Title, b.want.App)
	case known && front.Box != b.want.Box:
		return CutTarget, fmt.Sprintf("cửa sổ %q đã dời hoặc đổi cỡ", front.Title)
	case !slices.Equal(b.opt.Displays(), b.displays):
		return CutTarget, "bố trí màn hình vừa đổi"
	case time.Now().After(b.until):
		return CutTime, fmt.Sprintf("đã quá %d s", int(b.opt.Max.Seconds()))
	}
	return "", ""
}

// alreadyIn – sắp gõ vào chính ô vừa bấm và ô đó đang focus: bấm vào ô đã focus sẵn (ô đầu của form) thì màn hình không đổi là phải.
func (e *Engine) alreadyIn(next model.Step) bool {
	if next.Type != model.StepText && next.Type != model.StepKey {
		return false
	}
	en, win := e.focusNow(), e.burst.want.Box
	if en.Box.W*en.Box.H*2 > win.W*win.H { // cả trang / cả khung nội dung đang focus, không phải một ô (cũng gồm: không biết cửa sổ)
		return false
	}
	return en.Box.W > 0 && inRect(e.last, en.Box)
}

// frontMain – cửa sổ chính đang ở trước (zero = không biết).
func frontMain(ws []model.WindowInfo) model.WindowInfo {
	w, _ := foreground(ws)
	return mainOf(ws, w)
}

// mainAt – cửa sổ chính của cửa sổ trên cùng tại p (zero = không có).
func mainAt(ws []model.WindowInfo, p model.Point) model.WindowInfo {
	for _, w := range ws {
		if !w.Minimized && w.PID != selfPID && inRect(p, w.Box) {
			return mainOf(ws, w)
		}
	}
	return model.WindowInfo{}
}

// mainOf – w là cửa sổ phụ không tên (menu xổ, dải tab Chrome toàn màn hình) thì lấy cửa sổ có tên của cùng app.
func mainOf(ws []model.WindowInfo, w model.WindowInfo) model.WindowInfo {
	if w.Title != "" {
		return w
	}
	for _, o := range ws {
		if o.PID == w.PID && o.Title != "" && !o.Minimized {
			return o
		}
	}
	return w
}
