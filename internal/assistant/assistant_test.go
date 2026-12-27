package assistant

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"ghosthand/internal/agentcli"
)

func waitIdle(t *testing.T, m *Manager) State {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		if s := m.State(); !s.Busy {
			return s
		}
	}
	t.Fatal("trợ lý không xong")
	return State{}
}

func TestAskThenTalkOn(t *testing.T) {
	resets, steps := 0, 0
	var jobs []agentcli.Job
	m := &Manager{Steps: func() int { return steps }, Reset: func() { resets++ }}
	run := func(_ context.Context, j agentcli.Job, on func(agentcli.Event)) (agentcli.Reply, error) {
		jobs = append(jobs, j)
		if !m.Owns(j.Token) || m.Owns("khác") || m.Owns("") {
			t.Error("mã lượt không khớp trong lúc chạy")
		}
		steps = 1
		on(agentcli.Event{Tool: "run_step"})
		steps = -1 // đang chạy dở
		on(agentcli.Event{Tool: "run_step"})
		steps = 2
		on(agentcli.Event{Text: "xong rồi"})
		return agentcli.Reply{Text: "xong rồi", Session: "s1", CostUSD: 0.5}, nil
	}
	if err := m.Ask("claude", run, "mở trang", true); err != nil {
		t.Fatal(err)
	}
	s := waitIdle(t, m)
	if s.Steps != 2 || !s.CanTalk || len(s.Lines) != 3 || s.Lines[1].Count != 2 || s.Lines[2].Text != "xong rồi" {
		t.Fatalf("%+v", s)
	}
	if m.Owns(jobs[0].Token) {
		t.Error("mã lượt còn hiệu lực sau khi xong")
	}
	_ = m.Ask("claude", run, "rồi đóng lại", false)
	s = waitIdle(t, m)
	if jobs[1].Resume != "s1" || jobs[1].Prompt != "rồi đóng lại" || jobs[1].Token == jobs[0].Token || resets != 1 || s.CostUSD != 1 || m.Goal() != "mở trang" {
		t.Fatalf("%+v resets=%d %+v", jobs[1], resets, s)
	}
	_ = m.Ask("codex", run, "việc khác", false) // app khác: phiên cũ không dùng được
	s = waitIdle(t, m)
	if jobs[2].Resume != "" || resets != 2 || s.Lines[0].Text != "việc khác" || !strings.Contains(jobs[2].Prompt, "tro-ly") {
		t.Fatalf("%+v resets=%d %+v", jobs[2], resets, s)
	}
}

func TestStopBusyAndError(t *testing.T) {
	m := &Manager{}
	hang := func(ctx context.Context, _ agentcli.Job, _ func(agentcli.Event)) (agentcli.Reply, error) {
		<-ctx.Done()
		return agentcli.Reply{}, context.Cause(ctx)
	}
	_ = m.Ask("claude", hang, "một", true)
	if err := m.Ask("claude", hang, "hai", true); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	m.Close(5 * time.Second)
	s := m.State()
	if s.Busy || s.CanTalk || s.Lines[len(s.Lines)-1] != (Line{Kind: LineError, Text: "đã dừng"}) {
		t.Fatalf("%+v", s)
	}
	m.Stop() // không có lượt nào: không làm gì
}

func TestPromptSize(t *testing.T) {
	if n := len(role); n > 2600 {
		t.Errorf("lời nhắc %d byte – gửi mỗi việc, giữ gọn", n)
	}
}
