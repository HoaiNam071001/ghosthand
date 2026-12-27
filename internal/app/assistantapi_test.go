package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"ghosthand/internal/agentcli"
	"ghosthand/internal/session"
	"ghosthand/internal/store"
)

// tempHome – cấu hình riêng cho test, không đụng cài đặt thật.
func tempHome(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, k := range []string{"HOME", "AppData", "XDG_CONFIG_HOME", "PATH"} {
		t.Setenv(k, dir)
	}
}

func setAssistant(t *testing.T, mode string, auto bool) {
	t.Helper()
	if err := store.SetMCP(store.MCPSettings{Enabled: mode != "off", Run: mode}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetAssistant(store.AssistantSettings{Auto: auto}); err != nil {
		t.Fatal(err)
	}
}

func hang(token chan<- string) func(context.Context, agentcli.Job, func(agentcli.Event)) (agentcli.Reply, error) {
	return func(ctx context.Context, j agentcli.Job, _ func(agentcli.Event)) (agentcli.Reply, error) {
		token <- j.Token
		<-ctx.Done()
		return agentcli.Reply{}, context.Cause(ctx)
	}
}

func TestAssistantAutoOnlyForOwnRun(t *testing.T) {
	tempHome(t)
	a := NewApp(false)
	tokens := make(chan string, 1)
	if err := a.helper.Ask("claude", hang(tokens), "việc", true); err != nil {
		t.Fatal(err)
	}
	token := <-tokens
	cases := []struct {
		mode  string
		auto  bool
		token string
		want  bool
	}{
		{store.AIRunAsk, true, token, true},
		{store.AIRunAsk, false, token, false},
		{store.AIRunAsk, true, "đoán", false},
		{store.AIRunAsk, true, "", false},
		{store.AIRunEdit, true, token, false},
		{store.AIRunGuide, true, token, false},
		{"off", true, token, false},
	}
	for _, c := range cases {
		setAssistant(t, c.mode, c.auto)
		if got := a.assistantAuto(c.token); got != c.want {
			t.Errorf("%+v → %v", c, got)
		}
	}
	setAssistant(t, store.AIRunAsk, true)
	a.assistantRunEnd(session.Status{StoppedBy: session.StopByAI}) // AI tự dừng một bước: việc vẫn tiếp
	if !a.helper.State().Busy {
		t.Fatal("AI dừng một bước mà việc dừng theo")
	}
	a.assistantRunEnd(session.Status{StoppedBy: session.StopByEsc})
	a.helper.Close(5 * time.Second)
	if a.helper.State().Busy || a.assistantAuto(token) {
		t.Error("người dùng dừng mà trợ lý còn quyền")
	}
}

func TestAskAssistantRefusals(t *testing.T) {
	tempHome(t)
	a := NewApp(false)
	if err := a.AskAssistant("  ", true); err == nil {
		t.Error("câu trống phải báo")
	}
	for _, mode := range []string{"off", store.AIRunEdit} {
		setAssistant(t, mode, true)
		if err := a.AskAssistant("mở trang tin rồi đọc", true); err == nil || errors.Is(err, agentcli.ErrNotFound) {
			t.Errorf("%s: %v", mode, err)
		}
	}
	setAssistant(t, store.AIRunAsk, true)
	if err := a.AskAssistant("mở trang tin rồi đọc", true); err == nil { // chưa có app AI hoặc chưa đồng ý
		t.Error("phải báo")
	}
	if a.helper.State().Busy || len(a.helper.State().Lines) != 0 {
		t.Error("bị từ chối mà vẫn ghi vào khung trò chuyện")
	}
	if _, err := a.SaveAssistantScript(""); err == nil {
		t.Error("chưa làm gì mà lưu được")
	}
}
