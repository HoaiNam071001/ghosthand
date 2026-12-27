package session

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"ghosthand/internal/device"
	"ghosthand/internal/device/devicetest"
	"ghosthand/internal/engine"
	"ghosthand/internal/model"
	"ghosthand/internal/policy"
)

// handoverRig – lượt chạy với cảm biến giả: send bơm sự kiện vật lý, lost = cảm biến chết.
type handoverRig struct {
	m    *Manager
	in   *devicetest.FakeInput
	ev   chan device.PhysEvent
	lost chan struct{}
}

func newHandoverRig(t *testing.T, resume time.Duration) *handoverRig {
	t.Helper()
	m, _, _ := testManager(t)
	h := &handoverRig{m: m, in: &devicetest.FakeInput{}, ev: make(chan device.PhysEvent), lost: make(chan struct{})}
	m.deps.Input = func() device.Input { return h.in }
	m.deps.TouchResume = func() time.Duration { return resume }
	m.deps.Still = func(ctx context.Context, d time.Duration, last func() time.Time, cancel func() bool, at func(time.Time)) bool {
		return device.WaitStill(ctx, func() (int, int) { return 0, 0 }, d, last, cancel, at)
	}
	m.deps.Physical = func(ctx context.Context, on func(device.PhysEvent)) error {
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-h.lost:
				return device.ErrPhysLost
			case e := <-h.ev:
				e.At = time.Now()
				on(e)
			}
		}
	}
	return h
}

func (h *handoverRig) send(k device.PhysKind) {
	select {
	case h.ev <- device.PhysEvent{Kind: k, X: 500, Y: 500}:
	case <-time.After(2 * time.Second):
		panic("cảm biến giả không còn ai nghe – lượt chạy đã xong?")
	}
}

// waits – hai node Chờ: tạm dừng có tác dụng ở giữa hai node.
func waits(ms int) model.Script {
	return stepScript(model.Step{Type: "wait", DelayAfter: ms}, model.Step{Type: "wait", DelayAfter: ms})
}

// until chờ điều kiện (hạn dư cho máy đang bận).
func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(8 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("hết giờ chờ: %s", what)
}

func (h *handoverRig) paused(id string) (bool, string) {
	st, _ := h.m.Status(id)
	if st.Progress == nil {
		return false, ""
	}
	return st.Progress.Paused, st.Progress.TouchBy
}

func stepScript(steps ...model.Step) model.Script {
	sc := model.NewScript()
	sc.Loops = 1
	for i, s := range steps {
		s.ID, s.Ref, s.Enabled = string(rune('a'+i)), "n"+string(rune('1'+i)), true
		if s.Button == "" {
			s.Button = "left"
		}
		sc.Steps = append(sc.Steps, s)
		if i > 0 {
			sc.Edges = append(sc.Edges, model.Edge{ID: "e" + s.ID, From: sc.Steps[i-1].ID, Port: model.PortSuccess, To: s.ID})
		}
	}
	sc.Start = sc.Steps[0].ID
	return sc
}

func TestKeyPausesAndTypingKeepsWaiting(t *testing.T) {
	h := newHandoverRig(t, 200*time.Millisecond)
	id := mustStart(t, h.m, waits(100), Options{Source: SourceAI})
	until(t, "bắt đầu chạy", func() bool { st, _ := h.m.Status(id); return st.State == StateRunning && st.Progress != nil })
	h.send(device.PhysKey)
	until(t, "tạm dừng vì phím", func() bool { p, by := h.paused(id); return p && by == device.TouchKey })
	for range 8 { // gõ liên tục lâu hơn hạn tự chạy tiếp mà chuột đứng yên
		time.Sleep(60 * time.Millisecond)
		h.send(device.PhysKey)
		if p, _ := h.paused(id); !p {
			t.Fatal("đang gõ mà đã chạy tiếp")
		}
	}
	if st, err := h.m.Wait(context.Background(), id); err != nil || st.State != StateSuccess {
		t.Fatalf("thôi gõ thì tự chạy tiếp: %+v %v", st, err)
	}
}

func TestEscHoldsAndDoubleEscStops(t *testing.T) {
	h := newHandoverRig(t, 100*time.Millisecond)
	id := mustStart(t, h.m, waits(100), Options{Source: SourceAI})
	until(t, "bắt đầu chạy", func() bool { st, _ := h.m.Status(id); return st.State == StateRunning && st.Progress != nil })
	h.send(device.PhysKey) // đang hẹn tự chạy tiếp
	h.send(device.PhysEsc) // Esc bỏ hẹn
	time.Sleep(300 * time.Millisecond)
	if p, by := h.paused(id); !p || by != device.TouchEsc {
		t.Fatalf("Esc phải giữ dừng: %v %q", p, by)
	}
	time.Sleep(escTwice)
	h.send(device.PhysEsc)
	h.send(device.PhysEsc)
	if st, _ := h.m.Wait(context.Background(), id); st.State != StateStopped || st.StoppedBy != StopByEsc {
		t.Fatalf("Esc đôi phải dừng hẳn: %+v", st)
	}
}

func TestLostSensorHolds(t *testing.T) {
	h := newHandoverRig(t, 50*time.Millisecond)
	id := mustStart(t, h.m, waits(200), Options{Source: SourceAI})
	until(t, "bắt đầu chạy", func() bool { st, _ := h.m.Status(id); return st.State == StateRunning && st.Progress != nil })
	h.lost <- struct{}{}
	time.Sleep(200 * time.Millisecond)
	if p, by := h.paused(id); !p || by != device.TouchLost {
		t.Fatalf("mất cảm biến phải dừng chờ người dùng: %v %q", p, by)
	}
	h.m.Resume()
	h.m.Wait(context.Background(), id)
}

func TestHoldPauseKeepsPaused(t *testing.T) {
	h := newHandoverRig(t, 100*time.Millisecond)
	id := mustStart(t, h.m, waits(100), Options{Source: SourceAI})
	until(t, "bắt đầu chạy", func() bool { st, _ := h.m.Status(id); return st.State == StateRunning && st.Progress != nil })
	h.send(device.PhysButton)
	until(t, "tạm dừng", func() bool { p, _ := h.paused(id); return p })
	if !h.m.HoldPause() {
		t.Fatal("HoldPause khi đang nhường phải được")
	}
	time.Sleep(300 * time.Millisecond)
	if p, _ := h.paused(id); !p {
		t.Fatal("Giữ dừng mà vẫn tự chạy tiếp")
	}
	h.m.Resume()
	h.m.Wait(context.Background(), id)
}

// Bấm trên cửa sổ app (thanh mini) không phải chen tay; tắt nhường phím thì phím bỏ qua; lượt người dùng không theo dõi.
func TestNotATouch(t *testing.T) {
	h := newHandoverRig(t, 0)
	h.m.deps.OwnAt = func(int, int) (bool, error) { return true, nil }
	h.m.deps.YieldKeys = func() bool { return false }
	id := mustStart(t, h.m, waits(300), Options{Source: SourceAI})
	until(t, "bắt đầu chạy", func() bool { st, _ := h.m.Status(id); return st.State == StateRunning && st.Progress != nil })
	h.send(device.PhysButton)
	h.send(device.PhysKey)
	if st, err := h.m.Wait(context.Background(), id); err != nil || st.State != StateSuccess {
		t.Fatalf("%+v %v", st, err)
	}
	h.m.deps.Physical = func(context.Context, func(device.PhysEvent)) error {
		t.Error("lượt người dùng tự chạy không theo dõi chạm máy")
		return nil
	}
	h.m.Wait(context.Background(), mustStart(t, h.m, waitScript(t, 1), Options{Source: SourceUser}))
}

// Đang giữ chuột thì chạm máy: nhả trước khi chờ, chạy tiếp thì nhấn lại phần còn thiếu.
func TestTouchReleasesHold(t *testing.T) {
	h := newHandoverRig(t, 0)
	sc := stepScript(model.Step{Type: "hold", HoldMs: 400, Points: []model.Point{{X: 50, Y: 60}}})
	id := mustStart(t, h.m, sc, Options{Source: SourceAI})
	until(t, "đang giữ", func() bool { return slices.Contains(h.in.Lines(), "toggle left true") })
	h.send(device.PhysKey)
	until(t, "nhả nút", func() bool { return slices.Contains(h.in.Lines(), "toggle left false") })
	if p, _ := h.paused(id); !p {
		t.Fatal("phải đang tạm dừng")
	}
	h.m.Resume()
	if st, err := h.m.Wait(context.Background(), id); err != nil || st.State != StateSuccess {
		t.Fatalf("%+v %v", st, err)
	}
	if got := strings.Join(toggles(h.in), " "); got != "true false true false" {
		t.Errorf("nhấn / nhả: %s", got)
	}
}

func toggles(in *devicetest.FakeInput) (out []string) {
	for _, l := range in.Lines() {
		if v, ok := strings.CutPrefix(l, "toggle left "); ok {
			out = append(out, v)
		}
	}
	return out
}

// Đang kéo thì chạm máy: thả ngay, node lỗi interrupted (thả ở chỗ dở thì không kéo tiếp được).
func TestTouchInterruptsDrag(t *testing.T) {
	h := newHandoverRig(t, 0)
	sc := stepScript(model.Step{Type: "drag", DragMs: 3000, Points: []model.Point{{X: 50, Y: 60}, {X: 900, Y: 600}}})
	id := mustStart(t, h.m, sc, Options{Source: SourceAI})
	until(t, "đang kéo", func() bool { return slices.Contains(h.in.Lines(), "toggle left true") })
	h.send(device.PhysButton)
	st, _ := h.m.Wait(context.Background(), id)
	tr, _ := h.m.Trace(id)
	if st.State != StateFail || len(tr.Results) != 1 || tr.Results[0].Error == nil || tr.Results[0].Error.Code != model.ErrInterrupted {
		t.Fatalf("muốn lỗi interrupted: %+v %+v", st, tr.Results)
	}
	if got := toggles(h.in); len(got) != 2 || got[1] != "false" {
		t.Errorf("phải thả nút đúng một lần: %v", got)
	}
}

// Dừng khi đang giữ chuột → nhả.
func TestStopReleases(t *testing.T) {
	h := newHandoverRig(t, 0)
	id := mustStart(t, h.m, stepScript(model.Step{Type: "hold", HoldMs: 5000, Points: []model.Point{{X: 50, Y: 60}}}), Options{Source: SourceUser})
	until(t, "đang giữ", func() bool { return slices.Contains(h.in.Lines(), "toggle left true") })
	h.m.Stop(id, StopByButton)
	h.m.Wait(context.Background(), id)
	if got := toggles(h.in); len(got) != 2 {
		t.Errorf("nhấn / nhả: %v", got)
	}
}

// AI tới ô mật khẩu (68): nhờ người dùng nhập – phím của họ không tính là chen tay, trạng thái là handoff.
func TestHandoffKeysDoNotYield(t *testing.T) {
	h := newHandoverRig(t, 0)
	h.m.deps.EntryProbe = func() device.Entry { return device.Entry{State: device.EntryProtected, App: "Safari"} }
	asked, done := make(chan engine.AskQuestion, 1), make(chan struct{})
	h.m.deps.Ask = func(ctx context.Context, q engine.AskQuestion) (engine.AskAnswer, error) {
		asked <- q
		select {
		case <-done:
		case <-ctx.Done():
		}
		return engine.AskAnswer{Answer: model.PortApprove}, ctx.Err()
	}
	id, err := h.m.Start(stepScript(model.Step{Type: model.StepText, Text: "abc"}, model.Step{Type: model.StepWait, DelayAfter: 1}), nil, Options{Source: SourceAI})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case q := <-asked:
		if q.Kind != engine.AskHandoff || q.App != "Safari" {
			t.Errorf("câu hỏi %+v", q)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("không nhờ người dùng")
	}
	h.send(device.PhysKey)
	h.send(device.PhysMove) // sự kiện sau được nhận = phím trước đã xét xong
	st, _ := h.m.Status(id)
	if a := ActivityOf(st, time.Now()); a.Doing != DoingHandoff || st.Progress.Paused {
		t.Errorf("đang chờ nhập mà trạng thái %+v, tạm dừng %v", a, st.Progress.Paused)
	}
	close(done)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if st, err := h.m.Wait(ctx, id); err != nil || st.State != StateSuccess {
		t.Fatalf("%+v %v", st, err)
	}
	if slices.ContainsFunc(h.in.Lines(), func(l string) bool { return strings.HasPrefix(l, "type") }) {
		t.Errorf("đã gõ vào ô mật khẩu: %v", h.in.Lines())
	}
}

// AI xin phép trước một việc (70): bấm trả lời thẻ không tính là chen tay, và app biết câu trả lời có do tay người hay không.
func TestApprovePressDoesNotYield(t *testing.T) {
	h := newHandoverRig(t, 0)
	h.m.deps.Policy = func() policy.Rules { return policy.Rules{Ask: []policy.Class{policy.Clipboard}} }
	asked, done := make(chan engine.AskQuestion, 1), make(chan struct{})
	h.m.deps.Ask = func(ctx context.Context, q engine.AskQuestion) (engine.AskAnswer, error) {
		asked <- q
		select {
		case <-done:
		case <-ctx.Done():
		}
		return engine.AskAnswer{Answer: model.PortDeny}, ctx.Err()
	}
	if _, known := h.m.PressedByHand(time.Second); known {
		t.Error("chưa chạy mà đã có cảm biến")
	}
	id, err := h.m.Start(stepScript(model.Step{Type: model.StepClipboard, ClipOp: model.ClipWrite, Text: "abc"}), nil, Options{Source: SourceAI, ApproveKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case q := <-asked:
		if q.Kind != engine.AskApprove || q.Class != string(policy.Clipboard) || !strings.HasPrefix(q.Key, "k") {
			t.Errorf("câu hỏi %+v", q)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("không xin phép")
	}
	h.send(device.PhysMove)
	if yes, known := h.m.PressedByHand(time.Second); yes || !known {
		t.Errorf("mới dời chuột: bấm %v, có cảm biến %v", yes, known)
	}
	h.send(device.PhysButton)
	h.send(device.PhysMove)
	if yes, _ := h.m.PressedByHand(time.Second); !yes {
		t.Error("đã bấm mà không ghi nhận")
	}
	st, _ := h.m.Status(id)
	if a := ActivityOf(st, time.Now()); a.Doing != DoingApproving || st.Progress.Paused {
		t.Errorf("đang chờ duyệt mà trạng thái %+v, tạm dừng %v", a, st.Progress.Paused)
	}
	close(done)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if st, _ := h.m.Wait(ctx, id); st.State != StateFail || !strings.Contains(st.Error, "không cho") {
		t.Fatalf("%+v", st)
	}
}

// Lượt người dùng tự bấm Chạy: không dò ô, gõ như trước.
func TestUserRunIgnoresEntry(t *testing.T) {
	h := newHandoverRig(t, 0)
	h.m.deps.EntryProbe = func() device.Entry {
		t.Error("lượt người dùng không được dò ô")
		return device.Entry{State: device.EntryProtected}
	}
	id, err := h.m.Start(stepScript(model.Step{Type: model.StepText, Text: "ab"}), nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if st, err := h.m.Wait(context.Background(), id); err != nil || st.State != StateSuccess || !slices.Contains(h.in.Lines(), "type b") {
		t.Errorf("%+v %v %v", st, err, h.in.Lines())
	}
}
