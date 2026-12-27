package mcpsrv

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"ghosthand/internal/model"
	"ghosthand/internal/session"
)

// run_step: chạy một node, hoặc một cụm node liền (72 – burst.go), nối vào nháp phần đã chạy xong.

type runStepIn struct {
	Step  any    `json:"step,omitempty" jsonschema:"một node dạng gọn như trong create_script (type + trường); không cần id / cạnh – tự nối sau node trước của nháp"`
	Steps []any  `json:"steps,omitempty" jsonschema:"nhiều node chạy liền thay cho step (≤ 12 node, ≤ 20 s)"`
	ID    string `json:"id,omitempty" jsonschema:"mã tự đặt: gọi lại cùng id thì không chạy lần hai"`
	Draft string `json:"draft,omitempty" jsonschema:"tên nháp (mặc định \"nhap\") – mỗi tên một kịch bản nháp"`
	WaitS *int   `json:"waitS,omitempty" jsonschema:"chờ tối đa bấy nhiêu giây (mặc định 20, tối đa 30); quá thì node bị dừng và không vào nháp"`
}

func (s *Server) runStep(ctx context.Context, _ *mcp.CallToolRequest, in runStepIn) (*mcp.CallToolResult, any, error) {
	if (in.Step == nil) == (len(in.Steps) == 0) {
		return fail(errors.New("gửi step (một node) hoặc steps (cụm node), đúng một trong hai"))
	}
	name := draftName(in.Draft)
	if in.ID == "" {
		res, _, err := s.stepOnce(ctx, name, in)
		return res, nil, err
	}
	call, mine, err := s.drafts.done.claim(name, in)
	if err != nil {
		return fail(err)
	}
	if !mine {
		return call.wait(ctx)
	}
	res, ran, err := s.stepOnce(ctx, name, in)
	s.drafts.done.finish(call, res, err, ran)
	return res, nil, err
}

// stepOnce chạy step / steps trên nháp; ran = máy đã (có thể) bị đụng tới, gọi lại y hệt là làm hai lần.
func (s *Server) stepOnce(ctx context.Context, name string, in runStepIn) (res *mcp.CallToolResult, ran bool, err error) {
	refuse := func(e error) (*mcp.CallToolResult, bool, error) {
		r, _, err := fail(e)
		return r, ran, err
	}
	d, err := s.drafts.hold(name)
	if err != nil {
		return refuse(err)
	}
	defer d.mu.Unlock()
	add, first := in.Steps, len(d.steps)
	if in.Step != nil {
		add = []any{in.Step}
	}
	raws := append(append([]any{}, d.steps...), add...)
	sc, err := s.parseScript(map[string]any{"name": name, "steps": raws})
	if err != nil {
		return refuse(err)
	}
	steps := sc.Steps[first:]
	if in.Step != nil && steps[0].Type == model.StepGuide { // chờ người dùng có thể vài phút, run_step tối đa 30 s
		return refuse(errors.New("node guide chờ người dùng làm nên không chạy bằng run_step – dùng run_script (script tạm) rồi wait_run"))
	}
	wait := defaultWaitS
	if in.WaitS != nil {
		wait = min(max(*in.WaitS, 0), maxWaitS)
	}
	opt := session.Options{Token: runToken(ctx), From: steps[0].ID, Only: true, SeedRun: d.lastRun, Source: session.SourceAI, NoHistory: true}
	if in.Step == nil {
		if err := checkBurst(steps); err != nil {
			return refuse(err)
		}
		wait = min(max(wait, 1), burstMaxS)
		opt.Only, opt.Burst, opt.Nodes = false, time.Duration(wait)*time.Second, nodeIDs(steps)
		wait += burstGraceS // cụm tự dừng trước node kế khi hết giờ; quá nữa là một node chạy mãi không xong
	}
	for _, st := range steps {
		if err := s.idle.check(name, st, s.repeatTol()); err != nil {
			return refuse(err)
		}
	}
	id, err := s.back.Run(sc, "", nil, opt)
	if err != nil {
		return refuse(err)
	}
	ran = true
	s.temp.put(id, sc)
	tr, err := s.waitOrStop(ctx, id, wait)
	if err != nil {
		return refuse(err)
	}
	if in.Step != nil && tr.State != session.StateSuccess && tr.StoppedBy == session.StopByAI {
		return refuse(fmt.Errorf("node %s chưa xong sau %d s – đã dừng, KHÔNG vào nháp. Rút ngắn (timeout nhỏ hơn) hoặc chia nhỏ", steps[0].Ref, wait))
	}
	done := finished(steps, tr.Results)
	for i, r := range tr.Results[:min(len(tr.Results), len(steps))] {
		s.idle.note(name, steps[i], []model.StepResult{r})
	}
	var shot []byte
	where := ""
	if done > 0 {
		var area model.Rect
		shot, area = s.stepShot(tr.Results)
		d.steps, d.lastRun = raws[:first+done], id
		d.shots = append(append(d.shots, make([][]byte, done-1)...), shot)
		where = fmt.Sprintf(" Ảnh dưới: vùng x %d, y %d, rộng %d, cao %d (toạ độ chuột).", area.X, area.Y, area.W, area.H)
	}
	note := oneNote(name, steps[0], done, len(d.steps))
	if in.Step == nil {
		note = burstNote(name, steps, tr, done, len(d.steps))
	}
	noWait := 0
	res, _, err = s.report(ctx, id, sc, &noWait, nil, nil)
	if err != nil || res == nil {
		return res, ran, err
	}
	res.Content = append(res.Content, &mcp.TextContent{Text: note + where})
	if shot != nil {
		res.Content = append(res.Content, &mcp.ImageContent{Data: shot, MIMEType: "image/png"})
	}
	return res, ran, nil
}

// waitOrStop chờ lượt chạy tối đa wait giây, quá thì dừng (StoppedBy = StopByAI) và chờ nó dừng hẳn để biết node nào đã xong.
func (s *Server) waitOrStop(ctx context.Context, id string, wait int) (session.Trace, error) {
	wctx, cancel := context.WithTimeout(ctx, time.Duration(wait)*time.Second)
	defer cancel()
	_ = s.back.Wait(wctx, id) // lỗi lúc chạy nằm trong Trace
	tr, err := s.back.Trace(id)
	if err != nil || tr.Done() {
		return tr, err
	}
	s.back.Stop(id)
	sctx, stop := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer stop()
	_ = s.back.Wait(sctx, id)
	return s.back.Trace(id)
}

func oneNote(name string, step model.Step, done, total int) string {
	if done == 0 {
		return fmt.Sprintf("Node %s lỗi – KHÔNG vào nháp (nháp %q còn %d node). Sửa step rồi gọi lại run_step.", step.Ref, name, total)
	}
	return fmt.Sprintf("Node %s thành công, đã vào nháp %q (%d node). Tiếp: run_step node kế, hoặc draft save.", step.Ref, name, total)
}

// stepShot – ảnh màn hình có chỗ node vừa thao tác (không rõ thì màn chính) + vùng đã chụp; nil nếu không chụp được.
func (s *Server) stepShot(res []model.StepResult) ([]byte, model.Rect) {
	r, err := s.area(areaIn{})
	if len(res) > 0 {
		out := res[len(res)-1].Output
		x, okX := out["x"].(int)
		y, okY := out["y"].(int)
		for _, d := range s.back.Displays() {
			if okX && okY && x >= d.X && x < d.X+d.W && y >= d.Y && y < d.Y+d.H {
				r, err = d.Rect, nil
			}
		}
	}
	if err != nil {
		return nil, r
	}
	img, _, err := s.back.Capture(r)
	if err != nil {
		return nil, r
	}
	s.back.NoteCapture()
	if c, _ := pngContent(img); c != nil {
		return c.Data, r
	}
	return nil, r
}
