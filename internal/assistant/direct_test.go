package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"strings"
	"testing"

	"ghosthand/internal/ai"
	"ghosthand/internal/ai/aitest"
)

func TestBudget(t *testing.T) {
	warns := 0
	b := &Budget{Task: 1, Record: func(ai.Usage) float64 { return 0.3 }, Warn: func(string) { warns++ }}
	n := 0
	for ; b.Allow() == nil; n++ {
		b.Spend(ai.Usage{})
	}
	if n != 4 || warns != 1 {
		t.Errorf("dừng sau %d lần, báo %d lần", n, warns)
	}
	if (&Budget{Day: 5, Today: 5}).Allow() == nil {
		t.Error("hết trần ngày thì không được gọi lần nào")
	}
	if (&Budget{Today: 99}).Allow() != nil {
		t.Error("không đặt trần thì không chặn")
	}
}

func TestDirectKeepsTalking(t *testing.T) {
	chat := &aitest.ScriptedChat{Turns: []aitest.Turn{aitest.Do("finish", done), aitest.Do("finish", done), aitest.Do("finish", done)}}
	closed := 0
	d := Direct{Chat: chat, Notes: "- Lan = lan@x", Connect: func(_ context.Context, token string) (Toolbox, func(), error) {
		if token == "" {
			t.Error("thiếu mã lượt")
		}
		return &fakeBox{}, func() { closed++ }, nil
	}}
	m, talks := &Manager{}, &Talks{}
	for i, q := range []string{"mở mail", "đóng lại", "việc khác"} {
		if err := m.Ask("api", d.Runner(talks), q, i == 2); err != nil {
			t.Fatal(err)
		}
		if s := waitIdle(t, m); s.Lines[len(s.Lines)-1].Text != "xong rồi" || s.Tokens == 0 {
			t.Fatalf("%+v", s)
		}
	}
	if len(chat.Got[1]) != 4 || !strings.Contains(chat.Got[1][0].Text, "Lan = lan@x") || chat.Got[1][3].Text != "đóng lại" {
		t.Errorf("nói tiếp phải còn lịch sử: %+v", chat.Got[1])
	}
	if len(chat.Got[2]) != 1 || closed != 3 {
		t.Error("việc mới phải quên lịch sử, phiên MCP phải đóng", len(chat.Got[2]), closed)
	}
}

func TestTryChat(t *testing.T) {
	if _, err := TryChat(context.Background(), &aitest.ScriptedChat{Turns: []aitest.Turn{aitest.Do("ping", `{"ok":true}`)}}); err != nil {
		t.Error(err)
	}
	if _, err := TryChat(context.Background(), &aitest.ScriptedChat{Turns: []aitest.Turn{aitest.Say("ok")}}); err != errNoTools {
		t.Error(err)
	}
}

type shotBox struct{ fakeBox }

func (b *shotBox) Call(ctx context.Context, name string, args json.RawMessage) (ai.Result, error) {
	var img bytes.Buffer
	_ = png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 100, 50)))
	return ai.Result{Text: `{"area":{"x":10,"y":20,"w":200,"h":100},"imageWidth":100,"scale":2}`, Images: [][]byte{img.Bytes()}}, nil
}

func TestLookBox(t *testing.T) {
	for reply, want := range map[string]string{
		`{"found":true,"x":30,"y":10}`:              `"x":70,"y":40`, // 10 + 30×2, 20 + 10×2
		"```json\n{\"found\":true,\"x\":0,\"y\":0}": `"x":10,"y":20`,
		`tôi không biết`:                            `không đọc được`,
		`{"found":true,"x":500,"y":10}`:             `"found":false`,
		`{"found":false}`:                           `"found":false`,
	} {
		eye := &aitest.Fake{Reply: reply}
		r, err := LookBox{&shotBox{}, eye}.Call(context.Background(), toolLook, json.RawMessage(`{"what":"bánh răng"}`))
		if err != nil || !strings.Contains(r.Text, want) || len(r.Images) != 0 || len(eye.Asked[0].Images) != 1 {
			t.Errorf("%s → %+v %v", reply, r, err)
		}
	}
	tools, _ := LookBox{&fakeBox{}, nil}.Tools(context.Background())
	if len(tools) != 2 || tools[1].Name != toolLook {
		t.Error(tools)
	}
}
