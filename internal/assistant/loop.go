package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"ghosthand/internal/agentcli"
	"ghosthand/internal/ai"
	"ghosthand/internal/model"
)

// Vòng suy nghĩ khi trợ lý gọi thẳng nhà cung cấp AI (bước 74 C3): hỏi model → chạy lần lượt các tool nó xin → đưa kết quả → lặp.
// Chỉ biết hai interface nên test không cần mạng hay màn hình.

const (
	turnsMax   = 40
	callLimit  = 3 * time.Minute  // một lần hỏi model
	retryMax   = 3                // số lần thử lại lỗi tạm thời
	retryWait  = 60 * time.Second // hãng bảo chờ lâu hơn thế thì báo lỗi luôn
	strikesMax = 2                // bị cấm / không tiến triển bấy nhiêu lần thì dừng hẳn
)

// Toolbox – các tool model được dùng.
type Toolbox interface {
	Tools(ctx context.Context) ([]ai.Tool, error)
	Call(ctx context.Context, name string, args json.RawMessage) (ai.Result, error)
}

// Loop – một lượt giao việc.
type Loop struct {
	Chat ai.Chat
	Box  Toolbox
	Hist *History
	// Allow chạy trước mỗi lần hỏi model: lỗi = hết tiền / hết lượt được phép, dừng luôn.
	Allow func() error
	// Spend ghi token vừa dùng, trả số tiền ước tính (0 = người dùng chưa nhập giá).
	Spend func(ai.Usage) float64
	Turns int // 0 = turnsMax

	wait    func(context.Context, time.Duration) error // test thay
	nudged  bool                                       // đã nhắc gọi finish
	doubted bool                                       // đã hỏi lại finish khi thao tác cuối chưa thấy tác dụng
	noEff   bool                                       // thao tác cuối không làm màn hình đổi
	strikes int
}

const (
	toolFinish = "finish"
	toolAsk    = "ask_user"
)

var ownTools = []ai.Tool{
	{Name: toolFinish, Desc: "Kết thúc việc được giao. Gọi khi đã làm xong và đã thấy kết quả trên màn hình, hoặc khi chắc chắn không làm được.",
		Schema: json.RawMessage(`{"type":"object","properties":{"ok":{"type":"boolean","description":"true = xong việc"},"summary":{"type":"string","description":"1–3 câu cho người dùng: đã làm gì, phần nào chưa chắc"}},"required":["ok","summary"]}`)},
	{Name: toolAsk, Desc: "Hỏi người dùng khi thiếu thông tin hoặc cần họ quyết định. Lượt này kết thúc, câu trả lời tới ở tin nhắn sau.",
		Schema: json.RawMessage(`{"type":"object","properties":{"question":{"type":"string"}},"required":["question"]}`)},
}

// outcome của một lời gọi tool: end = lượt kết thúc với câu say.
type outcome struct {
	res  ai.Result
	end  bool
	say  string
	stop error // dừng hẳn lượt
	skip bool  // thao tác hỏng: các lời gọi sau trong cùng lượt dựa vào nó nên không chạy
}

// Run làm việc text tới khi xong; trả câu cuối cho người dùng.
func (l *Loop) Run(ctx context.Context, text string, on func(agentcli.Event)) (string, error) {
	tools, err := l.Box.Tools(ctx)
	if err != nil {
		return "", err
	}
	tools = append(append([]ai.Tool{}, ownTools...), tools...)
	l.Hist.Say(text)
	turns := l.Turns
	if turns == 0 {
		turns = turnsMax
	}
	for range turns {
		if l.Allow != nil {
			if err := l.Allow(); err != nil {
				return "", err
			}
		}
		l.Hist.Compact()
		r, err := l.think(ctx, tools)
		if err != nil {
			return "", err
		}
		e := agentcli.Event{Tokens: r.Usage.In + r.Usage.Out}
		if l.Spend != nil {
			e.CostUSD = l.Spend(r.Usage)
		}
		on(e)
		if r.Stop == ai.StopRefused {
			return "", errors.New("AI từ chối làm việc này" + tail(r.Text))
		}
		if r.Text == "" && len(r.Calls) == 0 {
			r.Text, r.Raw = "(không trả lời)", nil
		}
		l.Hist.Add(r.Msg())
		if len(r.Calls) == 0 {
			if l.nudged {
				return r.Text, nil
			}
			l.nudged = true
			l.Hist.Nudge("Chưa có lời gọi tool nào. Xong rồi thì gọi finish; cần hỏi thì ask_user; chưa xong thì làm tiếp.")
			continue
		}
		if r.Text != "" {
			on(agentcli.Event{Text: r.Text})
		}
		if say, end, err := l.act(ctx, r, on); end || err != nil {
			return say, err
		}
	}
	return "", fmt.Errorf("đã làm %d lượt mà chưa xong nên dừng – chia nhỏ việc rồi giao lại", turns)
}

func tail(s string) string {
	if s == "" {
		return ""
	}
	return ": " + s
}

// think hỏi model, tự thử lại lỗi mạng / quá tải. Không chạy lại thao tác nào.
func (l *Loop) think(ctx context.Context, tools []ai.Tool) (ai.Reply, error) {
	for try := 0; ; try++ {
		cctx, cancel := context.WithTimeout(ctx, callLimit)
		r, err := l.Chat.Chat(cctx, loopPrompt, tools, l.Hist.Msgs())
		late := cctx.Err() != nil
		cancel()
		if err == nil {
			return r, nil
		}
		if ctx.Err() != nil {
			return ai.Reply{}, context.Cause(ctx)
		}
		d, again := ai.Retryable(err)
		if late {
			again, err = true, errors.New("AI không trả lời sau 3 phút")
		}
		if !again || try >= retryMax || d > retryWait {
			return ai.Reply{}, err
		}
		if d == 0 {
			d = time.Duration(2<<(2*try)) * time.Second // 2, 8, 32 giây
		}
		if err := l.pause(ctx, d); err != nil {
			return ai.Reply{}, err
		}
	}
}

func (l *Loop) pause(ctx context.Context, d time.Duration) error {
	if l.wait != nil {
		return l.wait(ctx, d)
	}
	select {
	case <-ctx.Done():
		return context.Cause(ctx)
	case <-time.After(d):
		return nil
	}
}

// act chạy lần lượt các tool của một lượt (chỉ có một con chuột). Lời gọi nào cũng phải có kết quả trong lịch sử, kể cả khi dừng giữa
// chừng, không thì lượt sau hãng báo lỗi.
func (l *Loop) act(ctx context.Context, r ai.Reply, on func(agentcli.Event)) (say string, end bool, err error) {
	results := make([]ai.Result, 0, len(r.Calls))
	skip := ""
	if r.Stop == ai.StopLength {
		skip = "câu trả lời bị cắt vì quá dài nên chưa chạy – gửi lại ngắn hơn"
	}
	for _, c := range r.Calls {
		if skip != "" {
			results = append(results, failed(c, skip))
			continue
		}
		o := l.one(ctx, c, on)
		o.res.ID, o.res.Name = c.ID, c.Name
		results = append(results, o.res)
		switch {
		case o.stop != nil:
			err, skip = o.stop, "đã dừng"
		case o.end:
			say, end, skip = o.say, true, "không chạy – việc đã kết thúc"
		case o.skip:
			skip = "chưa chạy – thao tác ngay trước bị lỗi"
		}
	}
	l.Hist.Add(ai.Msg{Role: ai.RoleUser, Results: results})
	return say, end, err
}

func failed(c ai.Call, msg string) ai.Result {
	return ai.Result{ID: c.ID, Name: c.Name, Text: msg, IsError: true}
}

func (l *Loop) one(ctx context.Context, c ai.Call, on func(agentcli.Event)) outcome {
	var args map[string]json.RawMessage
	if json.Unmarshal(c.Args, &args) != nil {
		return outcome{res: failed(c, "tham số không phải một object JSON hợp lệ – gửi lại"), skip: true}
	}
	switch c.Name {
	case toolFinish:
		return l.finish(c)
	case toolAsk:
		var in struct{ Question string }
		if _ = json.Unmarshal(c.Args, &in); in.Question == "" {
			return outcome{res: failed(c, "thiếu question")}
		}
		return outcome{res: ai.Result{Text: "Đã hỏi. Câu trả lời ở tin nhắn sau."}, end: true, say: in.Question}
	}
	on(agentcli.Event{Tool: c.Name})
	res, err := l.Box.Call(ctx, c.Name, c.Args)
	if err == nil {
		res, err = l.settle(ctx, res)
	}
	if ctx.Err() != nil {
		return outcome{res: failed(c, "đã dừng"), stop: context.Cause(ctx)}
	}
	if err != nil {
		return outcome{res: failed(c, err.Error()), skip: true}
	}
	return l.judge(res, acts[c.Name])
}

// acts – tool đụng tới máy.
var acts = map[string]bool{"run_step": true, "run_script": true, "wait_run": true}

// settle – lượt chạy chưa xong (đang nhường người dùng, chờ duyệt, chờ trả lời, hay chỉ là lâu) thì đứng yên chờ, không hỏi model: hỏi
// lúc này chỉ tốn tiền mà nó cũng không làm gì được.
func (l *Loop) settle(ctx context.Context, res ai.Result) (ai.Result, error) {
	for {
		v := readRun(res.Text)
		if v.Done == nil || *v.Done || v.RunID == "" {
			return res, nil
		}
		args, _ := json.Marshal(map[string]any{"runId": v.RunID, "waitS": 30})
		next, err := l.Box.Call(ctx, "wait_run", args)
		if err != nil {
			return res, err
		}
		if ctx.Err() != nil {
			return res, context.Cause(ctx)
		}
		if next.IsError { // lượt đã bị dọn – trả thứ đang có
			return res, nil
		}
		res = next
	}
}

// runView – phần kết quả chạy mà vòng cần đọc (mcpsrv/trace.go).
type runView struct {
	Done  *bool  `json:"done"`
	RunID string `json:"runId"`
	State string `json:"state"`
	Code  string `json:"code"`
	Error string `json:"error"`
	Nodes []struct {
		Status string        `json:"status"`
		Effect *model.Effect `json:"effect"`
		Error  *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	} `json:"nodes"`
}

func readRun(text string) runView {
	var v runView
	_ = json.Unmarshal([]byte(text), &v)
	return v
}

// lastCode – mã lỗi của lời gọi: ở ngoài (chưa chạy) hoặc ở node cuối.
func (v runView) lastCode() string {
	if v.Code != "" {
		return v.Code
	}
	if n := len(v.Nodes); n > 0 && v.Nodes[n-1].Error != nil {
		return v.Nodes[n-1].Error.Code
	}
	return ""
}

func (l *Loop) judge(res ai.Result, acting bool) outcome {
	v := readRun(res.Text)
	o := outcome{res: res}
	if acting {
		o.skip = res.IsError || v.lastCode() != ""
		if n := len(v.Nodes); n > 0 && v.Nodes[n-1].Effect != nil {
			l.noEff = v.Nodes[n-1].Effect.Verdict == model.EffectNone
		} else if n > 0 {
			l.noEff = false
		}
	}
	switch v.lastCode() {
	case model.ErrPolicyDenied:
		if l.strikes++; l.strikes >= strikesMax {
			o.stop = errors.New("Giới hạn AI không cho làm việc này nên đã dừng – xem Cài đặt → AI → Giới hạn")
		}
	case "no_progress", "repeat_blocked":
		if l.strikes++; l.strikes >= strikesMax {
			o.stop = errors.New("làm mãi mà màn hình không đổi nên đã dừng – thử giao việc theo cách khác")
		}
	}
	return o
}

func (l *Loop) finish(c ai.Call) outcome {
	var in struct {
		OK      bool
		Summary string
	}
	_ = json.Unmarshal(c.Args, &in)
	if in.Summary == "" {
		return outcome{res: failed(c, "thiếu summary")}
	}
	if in.OK && l.noEff {
		if !l.doubted {
			l.doubted = true
			return outcome{res: failed(c, "Chưa thấy thao tác cuối có tác dụng (effect none). Nhìn lại màn hình; đúng là xong rồi thì gọi finish lần nữa.")}
		}
		in.Summary += " (Chưa kiểm chứng được: thao tác cuối không thấy làm màn hình đổi.)"
	}
	return outcome{res: ai.Result{Text: "ok"}, end: true, say: in.Summary}
}
