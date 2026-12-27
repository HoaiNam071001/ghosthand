package engine

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"ghosthand/internal/model"
	"ghosthand/internal/script"
)

// Chạy một node: thay biến, thử lại, gom kết quả thành StepResult; đi theo cạnh ở flowrun.go.

// execNode chạy một node, thử lại theo Retry; không bao giờ trả lỗi – mọi kết quả nằm trong StepResult.
// wait: thời gian chờ sau node khi thành công (delayAfter đã tính biến + cộng jitter).
func (e *Engine) execNode(ctx context.Context, s model.Step, loop int) (res model.StepResult, wait int) {
	res = model.StepResult{NodeID: s.ID, Ref: s.Ref, Loop: loop, StartedAt: time.Now()}
	defer func() {
		res.DurationMs = time.Since(res.StartedAt).Milliseconds()
		if res.Status == model.StatusSuccess || res.Status == model.StatusSkipped { // output chung (CommonOutputs)
			if res.Output == nil {
				res.Output = map[string]any{}
			}
			res.Output["startedAt"], res.Output["durationMs"] = res.StartedAt.Format(time.RFC3339), res.DurationMs
		}
	}()
	logf := func(level, format string, a ...any) {
		res.Logs = append(res.Logs, model.LogLine{AtMs: time.Since(res.StartedAt).Milliseconds(), Level: level, Msg: fmt.Sprintf(format, a...)})
	}
	if !s.Enabled {
		res.Status, res.Port = model.StatusSkipped, model.PortSuccess
		logf("info", "node đang tắt – đi tiếp cổng success")
		return res, 0
	}
	if pin, ok := e.pins[s.ID]; ok && pin.Status == model.StatusSuccess {
		res.Status, res.Port, res.Output, res.Attempts = model.StatusSuccess, pin.Port, maps.Clone(pin.Output), 1
		logf("info", "node đã ghim – dùng kết quả đã lưu, không chạy")
		return res, 0
	}
	e.miss = nil
	tries := 1
	delay := 0
	if s.Retry != nil && !model.IsControl(s.Type) && e.sim == nil {
		tries += s.Retry.Count
		delay = s.Retry.DelayMs
	}
	e.setGuard(s)
	var err error
	var failOut map[string]any // output của lần thử cuối khi thất bại (HTTP: status / body cho nhánh Thất bại)
	for t := 1; t <= tries; t++ {
		if t > 1 {
			if err = Sleep(ctx, delay); err != nil {
				break
			}
		}
		if err = e.gate.wait(ctx); err != nil {
			break
		}
		res.Attempts = t
		e.update(true, func(p *Progress) {
			p.Loop, p.Step, p.NodeID, p.Ref, p.Retry, p.Retries = loop, e.order[s.ID], s.ID, s.Ref, t-1, tries-1
			p.Type, p.Name = s.Type, s.Name
		})
		var rs model.Step
		if rs, err = resolveNodeVars(s, e.rv); err == nil {
			res.Input = nodeInput(s, rs)
			err = script.ApplyNumVars(&rs)
		}
		if err != nil {
			res.Status, res.Port = model.StatusFail, model.PortFail
			res.Error = &model.StepError{Code: model.ErrInvalidInput, Message: err.Error()}
			logf("error", "%v", err)
			return res, 0
		}
		if e.sim == nil {
			err = e.resolveGameArea(ctx, rs)
		}
		if err != nil {
			res.Status, res.Port = model.StatusFail, model.PortFail
			res.Error = &model.StepError{Code: model.ErrNotFound, Message: err.Error()}
			logf("error", "%v", err)
			return res, 0
		}
		wait = e.jitterMs(rs.DelayAfter, rs.JitterMs)
		e.setHuman(rs)
		port, out := model.PortSuccess, map[string]any(nil)
		if sp, so, serr, handled := e.simStep(rs, logf); handled {
			port, out, err = sp, so, serr
			wait = 0
		} else if model.IsControl(s.Type) {
			port, out, err = e.runControl(ctx, rs, logf)
		} else {
			e.setEntry(s)
			e.setTarget(s)
			e.startEffect(rs)
			e.pasted = false
			out, err = e.runStep(ctx, rs, wait)
			out, err = e.handoff(ctx, s.Ref, out, err)
			port = actionPort(rs, out)
			for _, n := range e.notes {
				logf("warn", "%s", n)
			}
			e.notes = nil
		}
		if err == nil {
			out = e.noteTyping(e.noteTarget(e.noteRisk(e.noteEntry(out))))
			if rs.Type == model.StepOpen {
				wait = 0 // openStep đã tự chờ DelayAfter (dò cửa sổ mới trong lúc chờ)
			}
			res.Status, res.Port, res.Output = model.StatusSuccess, port, out
			if e.sim == nil {
				spent := 0
				res.Effect, spent = e.effectAfter(ctx, rs, out, wait)
				wait = max(wait-spent, 0)
			}
			if tries > 1 {
				e.update(true, func(p *Progress) { p.Retry, p.Retries = 0, 0 })
			}
			return res, wait
		}
		failOut = out
		if ctx.Err() != nil || slices.Contains(askedOnce, errCode(err)) {
			break
		}
		if t < tries {
			logf("warn", "lần %d / %d: %v – thử lại", t, tries, err)
		}
	}
	if tries > 1 {
		e.update(true, func(p *Progress) { p.Retry, p.Retries = 0, 0 })
	}
	if ctx.Err() != nil {
		res.Status = model.StatusCancelled
		res.Error = &model.StepError{Code: model.ErrCancelled, Message: "đã dừng"}
		return res, 0
	}
	res.Status, res.Port, res.Output = model.StatusFail, model.PortFail, failOut
	res.Error = &model.StepError{Code: errCode(err), Message: err.Error(), Detail: errDetail(err)}
	logf("error", "%v", err)
	return res, 0
}

// askedOnce – lỗi mà thử lại chỉ làm phiền người dùng thêm lần nữa.
var askedOnce = []string{model.ErrProtectedEntry, model.ErrPolicyDenied, model.ErrApprovalTimeout, model.ErrGuideOnly}

// restMinMs – nghỉ sau node từ mức này trở lên mới báo "đang chờ" (nghỉ ngắn giữa hai cú click không làm thanh mini / viền nháy).
const restMinMs = 300

// restAfter – nghỉ DelayAfter sau node (node Chờ chỉ có phần này). Báo Progress.Wait kind "delay" để thanh mini, viền và
// wait_run thấy app đang chờ chứ không phải đang thao tác – người dùng biết lúc này chạm chuột không sao.
func (e *Engine) restAfter(ctx context.Context, ms int) error {
	if ms >= restMinMs {
		e.update(true, func(p *Progress) { p.Wait = &WaitProgress{Kind: "delay", TimeoutMs: int64(ms)} })
		defer e.update(true, func(p *Progress) { p.Wait = nil })
	}
	return Sleep(ctx, ms)
}
