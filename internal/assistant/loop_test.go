package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"ghosthand/internal/agentcli"
	"ghosthand/internal/ai"
	"ghosthand/internal/ai/aitest"
)

// fakeBox – máy giả: trả lần lượt kết quả đã soạn theo tên tool; hết thì trả kết quả cuối.
type fakeBox struct {
	out    map[string][]string
	calls  []string
	onCall func(name string)
}

const (
	stepOK   = `{"done":true,"runId":"r","state":"success","nodes":[{"status":"success","effect":{"verdict":"seen"}}]}`
	stepNone = `{"done":true,"runId":"r","state":"success","nodes":[{"status":"success","effect":{"verdict":"none"}}]}`
	stepDeny = `{"done":true,"runId":"r","state":"fail","nodes":[{"status":"fail","error":{"code":"policy_denied","message":"cấm"}}]}`
	stepHeld = `{"done":false,"runId":"r","current":{"paused":{"by":"touch"}}}`
	click    = `{"draft":"tro-ly","step":{"type":"click","x":1,"y":2}}`
	done     = `{"ok":true,"summary":"xong rồi"}`
)

func (b *fakeBox) Tools(context.Context) ([]ai.Tool, error) {
	return []ai.Tool{{Name: "run_step"}}, nil
}
func (b *fakeBox) Call(_ context.Context, name string, _ json.RawMessage) (ai.Result, error) {
	b.calls = append(b.calls, name)
	if b.onCall != nil {
		b.onCall(name)
	}
	q := b.out[name]
	if len(q) == 0 {
		return ai.Result{Text: stepOK}, nil
	}
	if len(q) > 1 {
		b.out[name] = q[1:]
	}
	return ai.Result{Text: q[0], IsError: strings.Contains(q[0], `"code"`) && !strings.Contains(q[0], "nodes")}, nil
}

func run(t *testing.T, l *Loop, turns ...aitest.Turn) (string, error, *aitest.ScriptedChat) {
	t.Helper()
	chat := &aitest.ScriptedChat{Turns: turns}
	l.Chat = chat
	if l.Hist == nil {
		l.Hist = &History{}
	}
	if l.Box == nil {
		l.Box = &fakeBox{}
	}
	l.wait = func(context.Context, time.Duration) error { return nil }
	say, err := l.Run(context.Background(), "mở mail", func(agentcli.Event) {})
	return say, err, chat
}

func TestLoopFinishes(t *testing.T) {
	box := &fakeBox{}
	var spent ai.Usage
	l := &Loop{Box: box, Spend: func(u ai.Usage) float64 { spent.Add(u); return 0 }}
	say, err, chat := run(t, l, aitest.Do("describe_screen", `{}`), aitest.Do("run_step", click), aitest.Do("finish", done))
	if err != nil || say != "xong rồi" || strings.Join(box.calls, " ") != "describe_screen run_step" || spent.In != 300 {
		t.Fatal(say, err, box.calls, spent)
	}
	if chat.Sys[0] != chat.Sys[2] || len(chat.Tools[0]) != 3 || !strings.Contains(chat.Got[0][0].Text, "mở mail") {
		t.Error("lời nhắc / tool phải đứng yên và có việc được giao")
	}
	if len(loopPrompt) > 3200 || len([]rune(loopPrompt)) > 2048 {
		t.Errorf("loopPrompt %d chữ", len([]rune(loopPrompt)))
	}
	// nói tiếp trên cùng lịch sử: cặp lời gọi – kết quả của finish vẫn đủ
	chat2 := &aitest.ScriptedChat{Turns: []aitest.Turn{aitest.Do("finish", done)}}
	l2 := &Loop{Chat: chat2, Box: box, Hist: l.Hist}
	if _, err := l2.Run(context.Background(), "đóng lại", func(agentcli.Event) {}); err != nil {
		t.Fatal(err)
	}
}

func TestLoopStopsBeforeNextCall(t *testing.T) {
	many := []aitest.Turn{}
	for range 10 {
		many = append(many, aitest.Do("run_step", click))
	}
	_, err, chat := run(t, &Loop{Turns: 3}, many...)
	if err == nil || len(chat.Got) != 3 {
		t.Error("hết lượt:", err, len(chat.Got))
	}
	n, broke := 0, errors.New("hết tiền")
	_, err, chat = run(t, &Loop{Allow: func() error {
		if n++; n > 2 {
			return broke
		}
		return nil
	}}, many...)
	if !errors.Is(err, broke) || len(chat.Got) != 2 {
		t.Error("hết tiền phải dừng trước lời gọi kế:", err, len(chat.Got))
	}
}

func TestLoopDoubtsEarlyFinishOnce(t *testing.T) {
	box := &fakeBox{out: map[string][]string{"run_step": {stepNone}}}
	say, err, chat := run(t, &Loop{Box: box}, aitest.Do("run_step", click), aitest.Do("finish", done), aitest.Do("finish", done))
	if err != nil || len(chat.Got) != 3 || !strings.Contains(say, "Chưa kiểm chứng") {
		t.Fatal(say, err, len(chat.Got))
	}
}

func TestLoopWaitsWithoutAskingModel(t *testing.T) {
	box := &fakeBox{out: map[string][]string{"run_step": {stepHeld}, "wait_run": {stepHeld, stepHeld, stepOK}}}
	_, err, chat := run(t, &Loop{Box: box}, aitest.Do("run_step", click), aitest.Do("finish", done))
	if err != nil || strings.Join(box.calls, " ") != "run_step wait_run wait_run wait_run" || len(chat.Got) != 2 {
		t.Fatal(err, box.calls, len(chat.Got))
	}
	if got := chat.Got[1]; got[len(got)-1].Results[0].Text != stepOK {
		t.Error("model phải nhận kết quả cuối")
	}
}

func TestLoopStrikes(t *testing.T) {
	box := &fakeBox{out: map[string][]string{"run_step": {stepDeny}}}
	_, err, chat := run(t, &Loop{Box: box}, aitest.Do("run_step", click), aitest.Do("run_step", click, "run_step", click), aitest.Do("finish", done))
	if err == nil || len(chat.Got) != 2 || len(box.calls) != 2 {
		t.Fatal("bị cấm hai lần thì dừng:", err, len(chat.Got), box.calls)
	}
	box = &fakeBox{out: map[string][]string{"run_step": {`{"code":"no_progress","error":"x"}`}}}
	if _, err, _ = run(t, &Loop{Box: box}, aitest.Do("run_step", click), aitest.Do("run_step", click)); err == nil {
		t.Error("không tiến triển hai lần thì dừng")
	}
}

func TestLoopBadReplies(t *testing.T) {
	box := &fakeBox{}
	cutOff := aitest.Do("run_step", click)
	cutOff.Reply.Stop = ai.StopLength
	say, err, chat := run(t, &Loop{Box: box},
		aitest.Do("run_step", `{hỏng`, "run_step", click), // tham số hỏng: lời gọi sau cũng không chạy
		cutOff,
		aitest.Say("tôi nghĩ là xong"),
		aitest.Say("đúng là xong"))
	if err != nil || say != "đúng là xong" || len(box.calls) != 0 || len(chat.Got) != 4 {
		t.Fatal(say, err, box.calls, len(chat.Got))
	}
	if _, err, _ = run(t, &Loop{}, aitest.Turn{Reply: ai.Reply{Stop: ai.StopRefused}}); err == nil {
		t.Error("hãng từ chối phải báo")
	}
	if say, err, _ = run(t, &Loop{}, aitest.Do("ask_user", `{"question":"gửi cho Lan nào?"}`)); say != "gửi cho Lan nào?" || err != nil {
		t.Error(say, err)
	}
}

func TestLoopRetries(t *testing.T) {
	busy := aitest.Turn{Err: &ai.Error{Status: 529, Msg: "quá tải"}}
	_, err, chat := run(t, &Loop{}, busy, busy, aitest.Do("finish", done))
	if err != nil || len(chat.Got) != 3 {
		t.Error(err, len(chat.Got))
	}
	_, err, chat = run(t, &Loop{}, busy, busy, busy, busy, busy)
	if err == nil || len(chat.Got) != 1+retryMax {
		t.Error(err, len(chat.Got))
	}
	if _, err, chat = run(t, &Loop{}, aitest.Turn{Err: &ai.Error{Status: 401, Msg: "sai key"}}); err == nil || len(chat.Got) != 1 {
		t.Error("sai key không thử lại", err, len(chat.Got))
	}
}

func TestLoopStopKeepsPairs(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	box := &fakeBox{onCall: func(string) { cancel(errStopped) }}
	l := &Loop{Box: box, Hist: &History{}, Chat: &aitest.ScriptedChat{Turns: []aitest.Turn{aitest.Do("run_step", click, "run_step", click)}}}
	if _, err := l.Run(ctx, "a", func(agentcli.Event) {}); !errors.Is(err, errStopped) {
		t.Fatal(err)
	}
	l.Hist.Say("làm tiếp")
	if err := aitest.Paired(l.Hist.Msgs()); err != nil || len(box.calls) != 1 {
		t.Error(err, box.calls)
	}
}

func TestHistoryStaysSmall(t *testing.T) {
	h := &History{Extra: "- Lan = lan@x"}
	h.Say("việc gốc")
	folds, big := 0, strings.Repeat("chữ ", 20_000)
	for i := range 50 {
		if h.Compact() {
			folds++
			if h.Msgs()[len(h.Msgs())-1].Raw != nil {
				t.Fatal("rút gọn phải bỏ hết phần nghĩ thầm")
			}
		}
		if err := aitest.Paired(h.Msgs()); err != nil {
			t.Fatalf("lượt %d: %v", i, err)
		}
		turns, images, runes := h.size()
		if turns > foldTurns || images > foldImages || runes > foldRunes+20_000 {
			t.Fatalf("lượt %d phình: %d lượt %d ảnh %d chữ", i, turns, images, runes)
		}
		id := fmt.Sprint("c", i)
		h.Add(ai.Msg{Role: ai.RoleAssistant, Raw: json.RawMessage(`{}`), Calls: []ai.Call{{ID: id, Name: "run_step", Args: json.RawMessage(click)}}})
		h.Add(ai.Msg{Role: ai.RoleUser, Results: []ai.Result{{ID: id, Text: stepOK, Images: [][]byte{{1}}}}})
		if i == 20 {
			h.Say("nhớ gửi cả cho Nam")
			h.Add(ai.Msg{Role: ai.RoleAssistant, Calls: []ai.Call{{ID: "b", Name: "describe_screen"}}})
			h.Add(ai.Msg{Role: ai.RoleUser, Results: []ai.Result{{ID: "b", Text: big}}})
		}
	}
	first := h.Msgs()[0].Text
	if folds == 0 || folds > 10 || !strings.Contains(first, "việc gốc") || !strings.Contains(first, "Lan = lan@x") || !strings.Contains(first, "gửi cả cho Nam") || !strings.Contains(first, "run_step click 1 → xong, tác dụng seen") {
		t.Errorf("rút %d lần:\n%s", folds, first)
	}
}
