package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"ghosthand/internal/annotate"
	"ghosthand/internal/device"
	"ghosthand/internal/model"
)

// Node Chỉ chỗ cho người dùng (73): tìm một chỗ trên màn hình, khoanh lại kèm lời, rồi chờ chính người dùng làm – không đụng chuột /
// phím. Xong khi (GuideUntil): họ bấm vào chỗ đó (cảm biến chuột vật lý của phiên báo qua UserPressed), chữ GuideText hiện ra, hoặc
// bấm Xong trên thanh mini (cách nào cũng có nút này – máy không cho nghe chuột thì vẫn đi tiếp được).

// AskGuide – AskQuestion.Kind: đang chỉ chỗ, chờ người dùng tự làm (nút Xong / Bỏ qua, không giành focus).
const AskGuide = "guide"

const (
	guideSlack  = 8   // bấm lệch khỏi khung chừng này vẫn tính là bấm đúng chỗ
	guideMinPx  = 44  // khung nhỏ nhất, như hình khoanh nhỏ nhất
	guidePollMs = 700 // nhịp đọc màn hình chờ GuideText
)

// guiding – chỗ đang khoanh, chờ người dùng bấm.
type guiding struct {
	mu   sync.Mutex
	area model.Rect
	hit  func() // nil = không chờ bấm
}

// UserPressed – người dùng vừa bấm chuột thật tại (x, y); true = đúng chỗ đang khoanh, không phải chen tay.
func (e *Engine) UserPressed(x, y int) bool {
	g := &e.guided
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.hit == nil || !inRect(model.Point{X: x, Y: y}, g.area) {
		return false
	}
	g.hit()
	return true
}

func (g *guiding) wait(area model.Rect, hit func()) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.area, g.hit = area, hit
}

// Lý do kết thúc sớm lúc đang chờ người dùng (context.Cause) – cũng là output by.
var (
	errGuideClick = errors.New(model.GuideClick)
	errGuideText  = errors.New(model.GuideText)
)

func (e *Engine) guide(ctx context.Context, s model.Step) (map[string]any, error) {
	if e.ask == nil || e.annotate == nil {
		return nil, &timeoutErr{msg: "lượt chạy này không có người ngồi máy (hẹn giờ / CLI / API) nên không chỉ chỗ được"}
	}
	at, out, err := e.guidePlace(ctx, s)
	if err != nil {
		return nil, err
	}
	say := e.mask.str(strings.TrimSpace(s.Message))
	if err := e.annotate([]annotate.Shape{{Kind: annotate.Circle, Box: at, Text: say}}); err != nil {
		return nil, &invalidErr{err.Error()}
	}
	defer e.annotate(nil)

	start := time.Now()
	wctx, done := context.WithCancelCause(ctx)
	if s.GuideUntil == model.GuideClick {
		w, h := max(at.W+2*guideSlack, guideMinPx), max(at.H+2*guideSlack, guideMinPx)
		area := model.Rect{X: at.X + at.W/2 - w/2, Y: at.Y + at.H/2 - h/2, W: w, H: h}
		e.guided.wait(area, func() { done(errGuideClick) })
		defer e.guided.wait(model.Rect{}, nil)
	}
	var watch sync.WaitGroup
	defer watch.Wait()
	defer done(nil)
	if s.GuideUntil == model.GuideText {
		watch.Go(func() {
			if e.guideTextShown(wctx, s) {
				done(errGuideText)
			}
		})
	}
	a, err := e.askWait(wctx, AskQuestion{Kind: AskGuide, Ref: s.Ref, Message: say, TimeoutMs: s.GuideWaitMs})
	out["waitedMs"] = time.Since(start).Milliseconds()
	cause := context.Cause(wctx)
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case errors.Is(cause, errGuideClick), errors.Is(cause, errGuideText):
		out["by"] = cause.Error()
		return out, nil
	case errors.Is(err, context.DeadlineExceeded):
		return nil, &timeoutErr{msg: fmt.Sprintf("đã khoanh chỗ cần làm nhưng sau %s người dùng chưa làm", fmtSeconds(s.GuideWaitMs))}
	case err != nil:
		return nil, err
	case a.Answer != model.PortApprove:
		return nil, &timeoutErr{msg: "người dùng bấm Bỏ qua ở bước chỉ chỗ", detail: map[string]any{"skipped": true}}
	}
	out["by"] = model.GuideDone
	return out, nil
}

// guidePlace – khung cần khoanh: điểm đặt sẵn, chỗ node khác đã thấy, hoặc tự tìm (như Click theo ảnh).
func (e *Engine) guidePlace(ctx context.Context, s model.Step) (model.Rect, map[string]any, error) {
	switch s.ImageSource {
	case model.ImageFromPoint:
		p, err := e.pointAt(s, s.Points[0])
		return model.Rect{X: p.X, Y: p.Y}, map[string]any{"x": p.X, "y": p.Y}, err
	case model.ImageFromNode:
		p, box, err := e.nodeBox(s.ImageFrom)
		return box, map[string]any{"x": p.X, "y": p.Y, "w": box.W, "h": box.H}, err
	}
	h, err := e.findImage(ctx, s)
	return h.Box, h.output(), err
}

// guideTextShown đọc màn hình tới khi GuideText hiện ra (false = thôi chờ).
func (e *Engine) guideTextShown(ctx context.Context, s model.Step) bool {
	q := model.Step{FindBy: model.FindByText, FindText: s.GuideText, TextAccent: s.TextAccent}
	area := e.searchArea(s)
	for Sleep(ctx, guidePollMs) == nil {
		if _, _, ok, err := locateText(e.scr, e.ocr, area, q); ok && err == nil {
			return true
		}
	}
	return false
}

// guideOnlyErr – mức AI Hướng dẫn mà node này đụng tới máy (StepError code guide_only).
type guideOnlyErr struct{ typ string }

func (e *guideOnlyErr) Error() string {
	return fmt.Sprintf("app đang ở mức Hướng dẫn nên node %s không được chạy – chưa làm gì; dùng node guide để khoanh chỗ cho người dùng tự làm", e.typ)
}

func (e *guideOnlyErr) Unwrap() error { return device.ErrGuideOnly }
