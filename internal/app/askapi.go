package app

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"ghosthand/internal/engine"
	"ghosthand/internal/model"
	"ghosthand/internal/toast"
	"ghosthand/internal/winfloat"
)

// Node Hỏi người dùng (bước 56 D1): engine hỏi → event "run:ask" (thanh mini nở thành thẻ hỏi – AskCard.tsx; đang ở
// màn chính thì hiện hộp giữa màn) + thông báo hệ thống; người dùng bấm → AnswerAsk. Hết giờ / Dừng → "run:ask-done". Thẻ duyệt
// việc AI sắp làm (70, engine.AskApprove) dùng chung đường này.

const askBarH = 320 // cao thanh mini lúc hỏi – đủ câu hỏi, vài dòng danh sách, ô nhập, 2 nút

// UserAsk – nội dung event run:ask.
type UserAsk struct {
	ID          string `json:"id"`
	CanRemember bool   `json:"canRemember,omitempty"` // thẻ duyệt có nút “Luôn cho ở kịch bản này”
	engine.AskQuestion
}

// askGate – các câu hỏi đang chờ trả lời.
type askGate struct {
	mu      sync.Mutex
	n       int
	pending map[string]askWaiting
	always  map[string]bool // AskQuestion.Key người dùng đã chọn “Luôn cho ở kịch bản này” (tới khi đóng app)
}

type askWaiting struct {
	ch  chan engine.AskAnswer
	key string // AskQuestion.Key
	// approve – thẻ duyệt: câu trả lời phải do tay người bấm
	approve bool
}

// askUser – engine.Asker của phiên chạy trong app.
func (a *App) askUser(ctx context.Context, q engine.AskQuestion) (engine.AskAnswer, error) {
	g := &a.asks
	approve := q.Kind == engine.AskApprove
	g.mu.Lock()
	if approve && q.Key != "" && g.always[q.Key] {
		g.mu.Unlock()
		return engine.AskAnswer{Answer: model.PortApprove}, nil
	}
	g.n++
	id := strconv.Itoa(g.n)
	ch := make(chan engine.AskAnswer, 1)
	g.pending[id] = askWaiting{ch: ch, key: q.Key, approve: approve}
	g.mu.Unlock()
	handoff, guide := q.Kind == engine.AskHandoff, q.Kind == engine.AskGuide
	restore := func() {}
	quiet := handoff || approve || guide
	if quiet { // không giành focus: app đích phải còn ở trước khi AI làm tiếp
		restore = keepFront()
	}
	defer func() {
		g.mu.Lock()
		delete(g.pending, id)
		g.mu.Unlock()
		a.emit("run:ask-done", id)
		a.askBar(false, false)
		restore()
	}()
	a.askBar(true, !quiet)
	a.emitUI("run:ask", UserAsk{ID: id, CanRemember: approve && q.Key != "", AskQuestion: q})
	a.hub.Publish("run:ask", UserAsk{ID: id, AskQuestion: q.Public()})
	go func() { // thông báo chỉ để người dùng để ý – lỗi (thiếu quyền Thông báo) thì thôi
		tctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		title := "Ghosthand đang hỏi bạn"
		switch {
		case handoff:
			title = "Ghosthand nhờ bạn nhập mật khẩu"
		case guide:
			title = "Ghosthand chỉ chỗ cho bạn"
		case approve:
			title = "AI cần bạn cho phép"
		}
		_ = toast.System{}.Show(tctx, title, q.Message)
	}()
	select {
	case ans := <-ch:
		return ans, nil
	case <-ctx.Done():
		return engine.AskAnswer{}, ctx.Err()
	}
}

// AnswerAlways – AnswerAsk: cho lần này và mọi lần sau của đúng việc này trong kịch bản này (chỉ thẻ duyệt).
const AnswerAlways = "always"

// pressWindow – câu trả lời thẻ duyệt phải kèm một lần bấm chuột / phím thật trong khoảng này.
const pressWindow = time.Second

// AnswerAsk – người dùng trả lời câu hỏi id: approve | deny | always, text = chữ ô nhập. false = không nhận (thẻ duyệt mà không
// có tay người bấm – phần mềm khác bấm hộ).
func (a *App) AnswerAsk(id, answer, text string) bool {
	yes, known := a.sess.PressedByHand(pressWindow)
	return a.asks.answer(id, answer, text, yes || !known)
}

func (g *askGate) answer(id, answer, text string, byHand bool) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	w, ok := g.pending[id]
	if !ok {
		return true // hết giờ / đã trả lời – thẻ tự đóng
	}
	yes := answer == model.PortApprove || w.approve && answer == AnswerAlways
	if w.approve && yes && !byHand {
		return false
	}
	if answer == AnswerAlways && yes && w.key != "" {
		g.always[w.key] = true
	}
	if answer = model.PortDeny; yes {
		answer = model.PortApprove
	}
	select { // bấm hai lần (nút + Enter) – lần sau bỏ
	case w.ch <- engine.AskAnswer{Answer: answer, Text: text}:
	default:
	}
	return true
}

// askBar – thanh mini nở ra đủ chỗ cho thẻ hỏi; focus = nhận phím (ô nhập) – nhờ nhập mật khẩu thì không, con trỏ phải ở lại
// ô mật khẩu. Hỏi xong trả về như cũ.
func (a *App) askBar(on, focus bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ctx == nil || a.mode != ModeMinibar {
		return
	}
	h := miniBarH
	if on {
		h = askBarH
	}
	runtime.WindowSetSize(a.ctx, miniBarW, h)
	if on && focus {
		runtime.WindowShow(a.ctx)
		winfloat.Set(true, true)
		return
	}
	winfloat.Minibar(a.running)
}
