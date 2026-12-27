package mcpsrv

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"

	"ghosthand/internal/model"
)

// Thao tác không tiến triển thì dừng (71 C4, chỉ run_step): AI bấm / gõ mấy lần liền mà app không thấy màn hình đổi, hoặc làm đi làm
// lại đúng một việc, thì lần kế không chạy – phải nhìn lại màn hình (screenshot / describe_screen) rồi mới làm tiếp.

const idleAfter = 3

// idleErr – run_step bị chặn vì làm mãi không thấy tác dụng; code: no_progress | repeat_blocked.
type idleErr struct{ code, msg string }

func (e *idleErr) Error() string { return e.msg }

func idleErrorf(code, format string, a ...any) error {
	return &idleErr{code, fmt.Sprintf(format, a...)}
}

type idleAct struct {
	step    model.Step
	what    string
	verdict string
}

// idleWatch – các thao tác liền nhau chưa thấy tác dụng, theo nháp.
type idleWatch struct {
	mu   sync.Mutex
	acts map[string][]idleAct
}

// acting – node bấm / gõ đo được tác dụng.
func acting(s model.Step) bool {
	switch s.Type {
	case model.StepClick, model.StepDouble, model.StepHold, model.StepDrag, model.StepClickImage, model.StepPath, model.StepText:
		return true
	case model.StepKey: // bấm mũi tên / Tab nhiều lần là bình thường
		return !slices.ContainsFunc(s.Keys, func(k string) bool {
			return slices.Contains([]string{"up", "down", "left", "right", "tab", "pageup", "pagedown", "backspace", "delete"}, k)
		})
	}
	return false
}

// check – trước khi chạy step: có nên chặn không. tol: hai điểm lệch không quá mức này coi là một.
func (w *idleWatch) check(draft string, step model.Step, tol int) error {
	if !acting(step) {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	acts := w.acts[draft]
	if len(acts) < idleAfter {
		return nil
	}
	acts = acts[len(acts)-idleAfter:]
	const next = "Gọi screenshot / describe_screen xem lại màn hình rồi đổi cách, hoặc hỏi người dùng"
	if !slices.ContainsFunc(acts, func(a idleAct) bool { return a.verdict != model.EffectNone }) {
		var did []string
		for _, a := range acts {
			did = append(did, a.what)
		}
		return idleErrorf("no_progress", "%d thao tác vừa rồi (%s) không làm màn hình đổi nên thao tác này chưa chạy. %s", idleAfter, strings.Join(did, "; "), next)
	}
	if !slices.ContainsFunc(acts, func(a idleAct) bool { return !sameAct(a.step, step, tol) }) {
		return idleErrorf("repeat_blocked", "đã làm y hệt %d lần liền mà không thấy tác dụng rõ ràng nên lần này chưa chạy. %s", idleAfter, next)
	}
	return nil
}

// note – step vừa chạy xong. Thấy tác dụng thì đếm lại từ đầu; lỗi / không đo được thì không tính.
func (w *idleWatch) note(draft string, step model.Step, res []model.StepResult) {
	if !acting(step) || len(res) == 0 || res[len(res)-1].Effect == nil {
		return
	}
	v := res[len(res)-1].Effect.Verdict
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.acts == nil {
		w.acts = map[string][]idleAct{}
	}
	if v == model.EffectSeen {
		delete(w.acts, draft)
		return
	}
	w.acts[draft] = append(w.acts[draft], idleAct{step, step.Ref + " " + step.Type, v})
}

// looked – AI vừa xem lại màn hình.
func (w *idleWatch) looked() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.acts = nil
}

// sameAct – cùng một thao tác: mọi trường như nhau, điểm lệch không quá tol.
func sameAct(a, b model.Step, tol int) bool {
	pa, pb := a.Points, b.Points
	if len(pa) != len(pb) {
		return false
	}
	for i := range pa {
		if max(pa[i].X-pb[i].X, pb[i].X-pa[i].X) > tol || max(pa[i].Y-pb[i].Y, pb[i].Y-pa[i].Y) > tol {
			return false
		}
	}
	return stepKey(a) == stepKey(b)
}

func stepKey(s model.Step) string {
	s.ID, s.Ref, s.Name, s.Pos = "", "", "", nil
	s.Points = slices.Clone(s.Points)
	for i := range s.Points {
		s.Points[i].X, s.Points[i].Y = 0, 0
	}
	b, _ := json.Marshal(s)
	return string(b)
}

// repeatTol – 0,8 % cạnh dài màn chính.
func (s *Server) repeatTol() int {
	for _, d := range s.back.Displays() {
		if d.Main {
			return max(d.W, d.H) * 8 / 1000
		}
	}
	return 0
}

// loopIdle – node chạy liên tiếp chừng này lần mà không lần nào thấy tác dụng thì nhắc.
const loopIdle = 5

// effectHint – nhắc trong kết quả chạy: cú bấm / gõ cuối, hoặc node trong vòng lặp, không làm màn hình đổi.
func effectHint(res []model.StepResult) string {
	streak, worst := map[string]int{}, ""
	for _, r := range res {
		if r.Effect == nil {
			continue
		}
		if r.Effect.Verdict != model.EffectNone {
			streak[r.Ref] = 0
			continue
		}
		if streak[r.Ref]++; streak[r.Ref] >= loopIdle {
			worst = r.Ref
		}
	}
	if worst != "" {
		return fmt.Sprintf("node %s chạy %d lần liền mà không lần nào thấy màn hình đổi – xem lại chỗ bấm", worst, loopIdle)
	}
	if n := len(res); n > 0 && res[n-1].Effect != nil && res[n-1].Effect.Verdict == model.EffectNone {
		return "thao tác cuối không làm màn hình đổi – đừng báo xong khi chưa kiểm"
	}
	return ""
}
