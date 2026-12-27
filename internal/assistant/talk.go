package assistant

import (
	"context"
	"crypto/rand"
	"sync"

	"ghosthand/internal/agentcli"
	"ghosthand/internal/ai"
)

// Talks giữ lịch sử của cuộc trò chuyện gần nhất khi tự gọi nhà cung cấp AI – chỉ trong bộ nhớ, thoát app là mất.
type Talks struct {
	mu   sync.Mutex
	id   string
	hist *History
}

func (t *Talks) open(resume, extra string) (string, *History) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if resume == "" || resume != t.id {
		t.id, t.hist = rand.Text(), &History{Extra: extra}
	}
	return t.id, t.hist
}

// Direct – bộ não tự gọi (AgentAPI).
type Direct struct {
	Chat    ai.Chat
	Eye     ai.Provider // nil = không có model nhìn riêng
	Budget  *Budget
	Notes   string
	Connect func(ctx context.Context, token string) (box Toolbox, closeBox func(), err error)
}

// Runner cho Manager.Ask.
func (d Direct) Runner(t *Talks) Runner {
	return func(ctx context.Context, j agentcli.Job, on func(agentcli.Event)) (agentcli.Reply, error) {
		id, hist := t.open(j.Resume, d.Notes)
		out := agentcli.Reply{Session: id}
		box, closeBox, err := d.Connect(ctx, j.Token)
		if err != nil {
			return out, err
		}
		defer closeBox()
		l := &Loop{Chat: d.Chat, Box: box, Hist: hist}
		if d.Eye != nil {
			l.Box = LookBox{box, d.Eye}
		}
		if d.Budget != nil {
			d.Budget.Warn = func(s string) { on(agentcli.Event{Text: s}) }
			l.Allow, l.Spend = d.Budget.Allow, d.Budget.Spend
		}
		out.Text, err = l.Run(ctx, j.Text, on)
		return out, err
	}
}

// pingTool – TryChat bắt model gọi đúng tool này.
var pingTool = ai.Tool{Name: "ping", Desc: "Kiểm tra kết nối. Hãy gọi ngay.", Schema: []byte(`{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"]}`)}

// TryChat – nút Thử kết nối: đúng key, đúng tên model, và model biết gọi tool (không biết thì trợ lý không làm được gì).
func TryChat(ctx context.Context, c ai.Chat) (ai.Usage, error) {
	r, err := c.Chat(ctx, "Bạn đang được kiểm tra kết nối.", []ai.Tool{pingTool}, []ai.Msg{{Role: ai.RoleUser, Text: "Gọi tool ping với ok = true."}})
	if err != nil {
		return ai.Usage{}, err
	}
	for _, k := range r.Calls {
		if k.Name == pingTool.Name {
			return r.Usage, nil
		}
	}
	return r.Usage, errNoTools
}
