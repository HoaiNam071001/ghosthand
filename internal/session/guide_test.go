package session

import (
	"context"
	"testing"
	"time"

	"ghosthand/internal/device"
	"ghosthand/internal/engine"
	"ghosthand/internal/model"
)

// pointer – node Chỉ chỗ quanh (500, 500), nơi cảm biến giả bấm.
var pointer = model.Step{Type: model.StepGuide, Message: "Bấm đây", ImageSource: model.ImageFromPoint, Points: []model.Point{{X: 500, Y: 500}}, GuideUntil: model.GuideClick, GuideWaitMs: 5000}

func guideRig(t *testing.T) (*handoverRig, chan engine.AskQuestion) {
	h := newHandoverRig(t, 0) // 0 = tạm dừng rồi thì đứng luôn: hiểu nhầm là chen tay thì test hết giờ
	asked := make(chan engine.AskQuestion, 4)
	h.m.deps.Ask = func(ctx context.Context, q engine.AskQuestion) (engine.AskAnswer, error) {
		asked <- q
		<-ctx.Done()
		return engine.AskAnswer{}, ctx.Err()
	}
	return h, asked
}

func waitAsk(t *testing.T, asked chan engine.AskQuestion) {
	t.Helper()
	select {
	case <-asked:
	case <-time.After(3 * time.Second):
		t.Fatal("không chỉ chỗ")
	}
}

// Người dùng bấm đúng chỗ khoanh rồi rê chuột đi: không phải chen tay, lượt AI chạy tiếp sang chỗ kế.
func TestGuideClickIsNotATouch(t *testing.T) {
	h, asked := guideRig(t)
	id := mustStart(t, h.m, stepScript(pointer, model.Step{Type: "wait", DelayAfter: 50}, pointer), Options{Source: SourceAI})
	for range 2 {
		waitAsk(t, asked)
		time.Sleep(20 * time.Millisecond) // thẻ mở trước, chỗ khoanh đã nhận bấm từ trước đó
		h.send(device.PhysButton)
		h.send(device.PhysMove)
	}
	if st, err := h.m.Wait(context.Background(), id); err != nil || st.State != StateSuccess {
		t.Fatalf("%+v %v", st, err)
	}
}

// Lượt người dùng tự chạy, tắt nhường: vẫn nghe được cú bấm vào chỗ khoanh.
func TestGuideHearsClickInUserRun(t *testing.T) {
	h, asked := guideRig(t)
	id := mustStart(t, h.m, stepScript(pointer), Options{Source: SourceUser})
	waitAsk(t, asked)
	h.send(device.PhysButton)
	if st, err := h.m.Wait(context.Background(), id); err != nil || st.State != StateSuccess {
		t.Fatalf("%+v %v", st, err)
	}
}

// Mức Hướng dẫn chỉ áp cho lượt AI, và không sự kiện nào tới chuột / phím.
func TestGuideOnlyLevel(t *testing.T) {
	h := newHandoverRig(t, 0)
	h.m.deps.GuideOnly = func() bool { return true }
	click := stepScript(model.Step{Type: "click", Clicks: 1, Points: []model.Point{{X: 50, Y: 60}}})
	id := mustStart(t, h.m, click, Options{Source: SourceAI})
	if st, _ := h.m.Wait(context.Background(), id); st.State == StateSuccess || len(h.in.Lines()) != 0 {
		t.Errorf("AI: %+v, thao tác %v", st, h.in.Lines())
	}
	id = mustStart(t, h.m, click, Options{Source: SourceUser})
	if st, _ := h.m.Wait(context.Background(), id); st.State != StateSuccess || len(h.in.Lines()) == 0 {
		t.Errorf("người dùng: %+v, thao tác %v", st, h.in.Lines())
	}
}
