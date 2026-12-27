package ai

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

// Trò chuyện có gọi tool – vòng suy nghĩ của trợ lý trong app (bước 74 C1). Tách khỏi Provider.Ask để node Hỏi AI giữ nguyên.

// Model mặc định của trợ lý khi người dùng để trống (cần biết gọi tool + nhìn ảnh). Tra tài liệu hãng 2026-12-27.
const (
	ChatOpenAIModel    = "gpt-6.2-sol"
	ChatAnthropicModel = "claude-opus-5-6"
	ChatGeminiModel    = "gemini-3.8-flash"
	chatMaxTokens      = 16000 // gồm cả phần model nghĩ thầm; đặt thấp thì bị cắt trước khi kịp gọi tool
)

// Vai của một tin nhắn.
const (
	RoleUser      = "user"      // câu người dùng, hoặc kết quả tool
	RoleAssistant = "assistant" // câu của model và các lời gọi tool
)

// Lý do model dừng.
const (
	StopDone    = "done"
	StopTools   = "tools"   // chờ kết quả tool
	StopLength  = "length"  // bị cắt vì quá dài – lời gọi tool trong đó có thể thiếu tham số
	StopRefused = "refused" // hãng từ chối
)

type Msg struct {
	Role    string
	Text    string
	Images  [][]byte
	Calls   []Call
	Results []Result
	// Raw – nguyên lượt trả lời theo dạng của hãng, gửi lại y như cũ: phần nghĩ thầm có chữ ký, thiếu hoặc sửa là hãng báo lỗi.
	// nil = dựng lại từ Text + Calls (sau khi rút gọn lịch sử).
	Raw json.RawMessage
}

type Call struct {
	ID   string
	Name string
	Args json.RawMessage // có thể không phải JSON hợp lệ – bên gọi kiểm trước khi dùng
}

type Result struct {
	ID      string
	Name    string
	Text    string
	Images  [][]byte
	IsError bool
}

type Tool struct {
	Name   string
	Desc   string
	Schema json.RawMessage // JSON Schema kiểu object
}

// Usage – token một lượt gọi. In gồm cả phần đọc từ cache (CachedIn).
type Usage struct{ In, CachedIn, Out int }

func (u *Usage) Add(v Usage) { u.In, u.CachedIn, u.Out = u.In+v.In, u.CachedIn+v.CachedIn, u.Out+v.Out }

type Reply struct {
	Text  string
	Calls []Call
	Usage Usage
	Stop  string
	Raw   json.RawMessage
}

// Msg – lượt trả lời dưới dạng tin nhắn để nối vào lịch sử.
func (r Reply) Msg() Msg { return Msg{Role: RoleAssistant, Text: r.Text, Calls: r.Calls, Raw: r.Raw} }

type Chat interface {
	Chat(ctx context.Context, sys string, tools []Tool, msgs []Msg) (Reply, error)
}

// NewChat – như New nhưng cho trò chuyện có gọi tool; Model để trống thì lấy model mặc định của trợ lý.
func NewChat(c Config, hc *http.Client) (Chat, error) {
	noModel := c.Model == ""
	c, err := c.Resolve()
	if err != nil {
		return nil, err
	}
	if hc == nil {
		hc = http.DefaultClient
	}
	switch c.Kind {
	case KindAnthropic:
		if noModel {
			c.Model = ChatAnthropicModel
		}
		return &anthropicChat{c, hc}, nil
	case KindGemini:
		if noModel {
			c.Model = ChatGeminiModel
		}
		return &geminiChat{c, hc}, nil
	}
	if c.BaseURL != DefaultOpenAIURL {
		if noModel {
			return nil, &Error{Msg: "chưa ghi tên model – AI chạy trên máy cần đúng tên model đã tải"}
		}
		return &openaiChat{c, hc}, nil
	}
	if noModel {
		c.Model = ChatOpenAIModel
	}
	return &openaiResponses{c, hc}, nil
}

// Retryable – lỗi tạm thời, gửi lại đúng lượt đó được. wait > 0: hãng bảo chờ bấy lâu.
func Retryable(err error) (wait time.Duration, ok bool) {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return 0, false
	}
	var e *Error
	if !errors.As(err, &e) {
		return 0, errors.Is(err, errNetwork) && !errors.Is(err, errRefused)
	}
	return e.RetryAfter, e.Status == http.StatusTooManyRequests || e.Status == http.StatusRequestTimeout || e.Status >= 500
}

func imageMime(b []byte) string { return http.DetectContentType(b) }

func dataURL(b []byte) string {
	return "data:" + imageMime(b) + ";base64," + base64.StdEncoding.EncodeToString(b)
}

// argsObject – tham số để gửi lại cho hãng: hãng nào cũng đòi object JSON, model trả hỏng thì gửi object rỗng.
func argsObject(raw json.RawMessage) json.RawMessage {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil || m == nil {
		return json.RawMessage("{}")
	}
	return raw
}
