package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"ghosthand/internal/model"
	"ghosthand/internal/script"
)

// Engine chạy flow (bước 20): từ node start, chạy node → StepResult → đi theo cạnh của cổng ra → node kế.
// Hết cạnh: cổng fail = dừng kịch bản báo lỗi, cổng khác = xong vòng. Lặp Loops vòng như trước.

// maxNodeRuns – số lần chạy node tối đa mỗi vòng (chặn vòng lặp không có node Đếm).
const maxNodeRuns = 10000

// run chạy tới khi đủ số vòng, hết MaxMinutes hoặc ctx bị huỷ.
// Hết thời gian là kết thúc bình thường (nil); bị huỷ trả ctx.Err().
// MaxMinutes tính theo đồng hồ thật, kể cả lúc tạm dừng.
func (e *Engine) Run(ctx context.Context) error {
	sc := e.sc
	if err := script.ValidateScript(sc, e.screen); err != nil {
		return err
	}
	runCtx := ctx
	if sc.MaxMinutes > 0 {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeout(ctx, time.Duration(sc.MaxMinutes)*time.Minute)
		defer cancel()
	}

	e.byID = make(map[string]model.Step, len(sc.Steps))
	e.order = map[string]int{}
	total := 0
	for _, id := range model.FlowOrder(sc) {
		for _, s := range sc.Steps {
			if s.ID == id && s.Enabled {
				total++
				e.order[id] = total
			}
		}
	}
	for _, s := range sc.Steps {
		e.byID[s.ID] = s
	}
	e.mu.Lock()
	e.start = time.Now()
	e.prog = Progress{Loops: sc.Loops, Total: total}
	e.mu.Unlock()

	for loop := 1; sc.Loops == 0 || loop <= sc.Loops; loop++ {
		err := e.runLoop(runCtx, loop)
		if err == nil && e.reached {
			return nil
		}
		if err == nil {
			continue
		}
		if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
			e.timedOut = true
			return nil // hết MaxMinutes
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	return nil
}

// runLoop chạy một vòng flow. Kết quả / biến đặt lại mỗi vòng (Đếm đếm lại từ 0, Lặp qua danh sách nạp lại).
func (e *Engine) runLoop(ctx context.Context, loop int) error {
	e.rv = runVars{byRef: map[string]*model.StepResult{}, vars: map[string]any{}, secrets: e.rv.secrets}
	e.results = map[string]*model.StepResult{}
	e.counts = map[string]int{}
	e.iters = nil
	e.lists = map[string]*listCursor{}
	if loop == 1 {
		e.plant()
	}
	var trail []string // các node gần nhất – báo lỗi lặp vô hạn
	e.setProg(func(p *Progress) { p.From, p.Counter = nil, nil })
	var prev *model.StepResult
	cur := e.sc.Start
	for n := 1; cur != ""; n++ {
		s := e.byID[cur]
		if n > maxNodeRuns {
			e.failed = s.ID
			return fmt.Errorf("vòng %d: đã chạy %d node mà chưa xong – có thể lặp vô hạn ở %s; thêm node Đếm để giới hạn số vòng lặp",
				loop, maxNodeRuns, strings.Join(trail, " → "))
		}
		if e.burstStop(ctx, s, prev) {
			return nil
		}
		e.breakBefore(s, loop)
		prevClick := e.lastClick
		e.lastClick = e.markClick(s)
		res, wait := e.execNode(ctx, s, loop)
		if m := e.fx.pressMark(s); m != nil {
			e.lastClick = m
		}
		if res.Status != model.StatusSuccess {
			e.lastClick = nil // node chuột lỗi (vd không thấy ảnh) chưa bấm gì
		}
		if res.Status == model.StatusFail {
			e.addContext(&res)
			e.noteUnchanged(&res, prevClick)
			if ch := e.treeChanges(); ch != nil && res.Error != nil {
				if res.Error.Detail == nil {
					res.Error.Detail = map[string]any{}
				}
				res.Error.Detail["changes"] = ch // popup / hộp thoại mới hiện từ node trước – thường là lý do node này lỗi
			}
			e.shoot(&res)
		}
		wait = e.shootAfter(ctx, &res, wait)
		e.iters.track(s, &res)
		shown := e.mask.result(res) // bản rời engine đã che bí mật; rv giữ bản thật cho node sau
		e.results[s.ID], e.rv.byRef[s.Ref], e.rv.last = &shown, &res, &res
		if e.onNode != nil {
			e.onNode(shown)
		}
		e.fx.clip = nil // node điều khiển kế tiếp không đo gì, đừng nhận nhầm ảnh của node này
		if res.Status == model.StatusCancelled {
			return ctx.Err()
		}
		if trail = append(trail, s.Ref); len(trail) > 6 {
			trail = trail[1:]
		}
		next := model.EdgeOut(e.sc.Edges, s.ID, res.Port)
		e.setProg(func(p *Progress) { trackFlow(p, s, res) })
		if res.Status == model.StatusFail && next == "" {
			e.failed = s.ID
			return fmt.Errorf("vòng %d, %s: %s", loop, s.Ref, shown.Error.Message)
		}
		if s.ID == e.stopAt {
			e.reached = true
			return nil
		}
		if res.Status == model.StatusSuccess {
			if err := e.restAfter(ctx, wait); err != nil {
				return err
			}
		}
		cur, prev = next, &res
	}
	return nil
}

// plant nạp kết quả + biến của lần chạy trước (Options.Seed) – node đã bị xoá thì bỏ; ref lấy theo kịch bản hiện tại.
func (e *Engine) plant() {
	if e.seed == nil {
		return
	}
	for id, r := range e.seed.Results {
		s, ok := e.byID[id]
		if !ok {
			continue
		}
		r.Ref = s.Ref
		e.results[id], e.rv.byRef[s.Ref] = &r, &r
	}
	for k, v := range e.seed.Vars {
		e.rv.vars[k] = v
	}
}

// trackFlow ghi node vừa chạy (+ lượt Đếm / phần tử thứ mấy của Lặp qua danh sách) vào tiến độ.
func trackFlow(p *Progress, s model.Step, res model.StepResult) {
	p.From = &FromPort{Ref: s.Ref, Port: res.Port}
	if s.Type != model.StepCounter && s.Type != model.StepForEach || res.Status != model.StatusSuccess {
		return
	}
	switch res.Port {
	case model.PortNext:
		n, _ := res.Output["count"].(int)
		p.Counter = &CounterLoop{Ref: s.Ref, Count: n, Max: s.Max}
	case model.PortItem:
		i, _ := res.Output["index"].(int)
		n, _ := res.Output["count"].(int)
		p.Counter = &CounterLoop{Ref: s.Ref, Count: i, Max: n}
	default:
		if p.Counter != nil && p.Counter.Ref == s.Ref {
			p.Counter = nil // hết lượt – ra khỏi vòng
		}
	}
}
