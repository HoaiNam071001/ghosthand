package engine

import (
	"context"
	"errors"
	"image"
	"strings"
	"testing"
	"time"

	"ghosthand/internal/annotate"
	"ghosthand/internal/device/devicetest"
	"ghosthand/internal/model"
	"ghosthand/internal/model/modeltest"
	"ghosthand/internal/script/scripttest"
	"ghosthand/internal/vision"
)

// guideRun chạy một node Chỉ chỗ (điểm 200, 100 trừ khi mod đổi) với người dùng giả user; shown = các lần vẽ, nil cuối = đã xoá.
func guideRun(t *testing.T, user func(context.Context, *Engine) (AskAnswer, error), mod func(*model.Step), more ...func(*Engine)) (res model.StepResult, shown [][]annotate.Shape, in *devicetest.FakeInput) {
	t.Helper()
	s := modeltest.Step(model.StepGuide, func(s *model.Step) {
		s.Message, s.ImageSource, s.Points = "Bấm đây", model.ImageFromPoint, []model.Point{{X: 200, Y: 100}}
		if mod != nil {
			mod(s)
		}
	})
	in = &devicetest.FakeInput{}
	e := newEngine(in, scripttest.Linear(model.Script{Loops: 1, Steps: []model.Step{s}}), nil)
	e.annotate = func(sh []annotate.Shape) error { shown = append(shown, sh); return nil }
	if user != nil {
		e.ask = func(ctx context.Context, q AskQuestion) (AskAnswer, error) {
			if q.Kind != AskGuide || q.Message != "Bấm đây" {
				t.Errorf("thẻ: %+v", q)
			}
			return user(ctx, e)
		}
	}
	for _, f := range more {
		f(e)
	}
	e.onNode = func(r model.StepResult) { res = r }
	_ = e.Run(context.Background())
	if len(in.Lines()) > 0 {
		t.Errorf("node Chỉ chỗ đã đụng chuột / phím: %v", in.Lines())
	}
	return res, shown, in
}

// idle – người ngồi máy không trả lời thẻ.
func idle(ctx context.Context) (AskAnswer, error) {
	<-ctx.Done()
	return AskAnswer{}, ctx.Err()
}

func mustClear(t *testing.T, shown [][]annotate.Shape) {
	t.Helper()
	if len(shown) != 2 || len(shown[0]) != 1 || shown[1] != nil {
		t.Errorf("vẽ một lần rồi xoá: %+v", shown)
	}
}

func TestGuideDoneByClick(t *testing.T) {
	res, shown, _ := guideRun(t, func(ctx context.Context, e *Engine) (AskAnswer, error) {
		if e.UserPressed(260, 100) {
			t.Error("bấm ngoài khung mà tính là đúng chỗ")
		}
		if ctx.Err() != nil {
			t.Error("bấm ngoài khung đã kết thúc node")
		}
		if !e.UserPressed(215, 110) {
			t.Error("bấm trong khung 44 px quanh điểm mà không tính")
		}
		return idle(ctx)
	}, nil)
	if res.Status != model.StatusSuccess || res.Output["by"] != model.GuideClick || res.Output["x"] != 200 {
		t.Errorf("kết quả %+v", res)
	}
	mustClear(t, shown)
	if shown[0][0].Text != "Bấm đây" || shown[0][0].Box.X != 200 {
		t.Errorf("hình %+v", shown[0])
	}
}

func TestGuideDoneByButtonIgnoresClicks(t *testing.T) {
	res, shown, _ := guideRun(t, func(_ context.Context, e *Engine) (AskAnswer, error) {
		if e.UserPressed(200, 100) {
			t.Error("guideUntil done mà cú bấm vẫn tính")
		}
		return AskAnswer{Answer: model.PortApprove}, nil
	}, func(s *model.Step) { s.GuideUntil = model.GuideDone })
	if res.Output["by"] != model.GuideDone {
		t.Errorf("kết quả %+v", res)
	}
	mustClear(t, shown)
}

func TestGuideDoneByText(t *testing.T) {
	ocr := &fakeOCR{reads: [][]vision.TextLine{{line("Phụ đề đang bật", 0, 0, 100, 20)}}}
	res, shown, _ := guideRun(t, func(ctx context.Context, _ *Engine) (AskAnswer, error) { return idle(ctx) },
		func(s *model.Step) { s.GuideUntil, s.GuideText = model.GuideText, "đang bật" },
		func(e *Engine) {
			e.scr, e.ocr = &fakeScreen{frames: []image.Image{image.NewRGBA(image.Rect(0, 0, 400, 300))}}, ocr
		})
	if res.Status != model.StatusSuccess || res.Output["by"] != model.GuideText {
		t.Errorf("kết quả %+v", res)
	}
	mustClear(t, shown)
}

func TestGuideFails(t *testing.T) {
	skip := func(context.Context, *Engine) (AskAnswer, error) { return AskAnswer{Answer: model.PortDeny}, nil }
	res, shown, _ := guideRun(t, skip, nil)
	if res.Error == nil || res.Error.Code != model.ErrTimeout || res.Error.Detail["skipped"] != true {
		t.Errorf("bỏ qua: %+v", res.Error)
	}
	mustClear(t, shown)

	late := func(ctx context.Context, _ *Engine) (AskAnswer, error) { return idle(ctx) }
	res, shown, _ = guideRun(t, late, func(s *model.Step) { s.GuideWaitMs = 20 })
	if res.Error == nil || res.Error.Code != model.ErrTimeout || res.Error.Detail["skipped"] != nil {
		t.Errorf("hết giờ: %+v", res.Error)
	}
	mustClear(t, shown)

	res, shown, _ = guideRun(t, nil, nil) // hẹn giờ / CLI: không có người
	if res.Error == nil || res.Error.Code != model.ErrTimeout || len(shown) != 0 {
		t.Errorf("không có người: %+v, vẽ %v", res.Error, shown)
	}

	asked := false
	res, _, _ = guideRun(t, func(context.Context, *Engine) (AskAnswer, error) { asked = true; return AskAnswer{}, nil }, nil,
		func(e *Engine) {
			e.annotate = func([]annotate.Shape) error { return errors.New("không vẽ được") }
		})
	if res.Error == nil || !strings.Contains(res.Error.Message, "không vẽ được") || asked {
		t.Errorf("vẽ lỗi thì không chờ: %+v, đã hỏi %v", res.Error, asked)
	}
}

// Bấm Dừng lúc đang chờ người dùng → node bị huỷ, hình được xoá.
func TestGuideStop(t *testing.T) {
	s := modeltest.Step(model.StepGuide, func(s *model.Step) {
		s.Message, s.ImageSource, s.Points = "x", model.ImageFromPoint, []model.Point{{X: 1, Y: 1}}
	})
	e := newEngine(&devicetest.FakeInput{}, scripttest.Linear(model.Script{Loops: 1, Steps: []model.Step{s}}), nil)
	last := 0
	e.annotate = func(sh []annotate.Shape) error { last = len(sh); return nil }
	ctx, cancel := context.WithCancel(context.Background())
	e.ask = func(ctx context.Context, _ AskQuestion) (AskAnswer, error) { cancel(); return idle(ctx) }
	done := make(chan error, 1)
	go func() { done <- e.Run(ctx) }()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) || last != 0 {
			t.Errorf("lỗi %v, còn %d hình", err, last)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Dừng mà node còn chờ")
	}
}

// Mức Hướng dẫn: node đụng tới máy bị từ chối trước khi làm gì; node chờ / tính vẫn chạy.
func TestGuideOnlyBlocksActions(t *testing.T) {
	for _, typ := range []string{model.StepClick, model.StepText, model.StepOpen, model.StepShell, model.StepFile, model.StepClipboard, model.StepWebClick, model.StepElementAction} {
		in := &devicetest.FakeInput{}
		s := modeltest.Step(typ, func(s *model.Step) {
			s.Points, s.Text, s.Script, s.Retry = []model.Point{{X: 5, Y: 5}}, "abc", "echo 1", &model.Retry{Count: 2}
			s.Target, s.FilePath, s.Selectors = "https://x.vn", "/tmp/gh-khong-duoc-ghi.txt", []string{"text=OK"}
		})
		e := newEngine(in, scripttest.Linear(model.Script{Loops: 1, Steps: []model.Step{s}}), nil)
		e.guideOnly = true
		var res model.StepResult
		e.onNode = func(r model.StepResult) { res = r }
		_ = e.Run(context.Background())
		if res.Error == nil || res.Error.Code != model.ErrGuideOnly || res.Attempts > 1 || len(in.Lines()) > 0 {
			t.Errorf("%s: %+v, thao tác %v", typ, res, in.Lines())
		}
	}
	e := newEngine(&devicetest.FakeInput{}, scripttest.Linear(model.Script{Loops: 1, Steps: []model.Step{modeltest.Step(model.StepWait, nil)}}), nil)
	e.guideOnly = true
	if err := e.Run(context.Background()); err != nil {
		t.Errorf("node chờ: %v", err)
	}
}
