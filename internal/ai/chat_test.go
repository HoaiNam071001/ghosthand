package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func pngBytes(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// convo – một cuộc có đủ thứ hay hỏng: hai lời gọi một lượt, ảnh trong kết quả, một lỗi, câu người dùng nối sau kết quả.
func convo(t *testing.T, raw string) []Msg {
	as := Msg{Role: RoleAssistant, Text: "để xem", Calls: []Call{{ID: "c1", Name: "look", Args: json.RawMessage(`{"a":1}`)}, {ID: "c2", Name: "press", Args: json.RawMessage(`{hỏng`)}}}
	if raw != "" {
		as.Raw = json.RawMessage(raw)
	}
	return []Msg{{Role: RoleUser, Text: "mở mail"}, as,
		{Role: RoleUser, Results: []Result{{ID: "c1", Name: "look", Text: "thấy", Images: [][]byte{pngBytes(t)}}, {ID: "c2", Name: "press", Text: "sai tham số", IsError: true}}},
		{Role: RoleUser, Text: "nhanh lên"}}
}

var someTools = []Tool{{Name: "look", Desc: "nhìn", Schema: json.RawMessage(`{"type":"object","properties":{"a":{"type":["null","integer"]}}}`)}}

// exchange gửi một lượt tới máy chủ giả, trả câu trả lời đã đọc + thân request.
func exchange(t *testing.T, kind, reply string, msgs []Msg) (Reply, map[string]any, *http.Request) {
	t.Helper()
	var body map[string]any
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		b, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(b, &body); err != nil {
			t.Error(err)
		}
		_, _ = io.WriteString(w, reply)
	}))
	defer srv.Close()
	c, err := NewChat(Config{Kind: kind, BaseURL: srv.URL, Model: "m", Key: "k"}, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.Chat(context.Background(), "luật", someTools, msgs)
	if err != nil {
		t.Fatal(err)
	}
	return r, body, got
}

func text(v any) string { b, _ := json.Marshal(v); return string(b) }

func has(t *testing.T, where, s string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(s, w) {
			t.Errorf("%s thiếu %s\n%s", where, w, s)
		}
	}
}

func TestAnthropicChat(t *testing.T) {
	raw := `[{"type":"thinking","thinking":"","signature":"abc"},{"type":"tool_use","id":"c1","name":"look","input":{}},{"type":"tool_use","id":"c2","name":"press","input":{}}]`
	r, body, req := exchange(t, KindAnthropic, `{"stop_reason":"tool_use","content":[{"type":"thinking","thinking":"","signature":"s"},{"type":"text","text":"mở"},{"type":"tool_use","id":"t1","name":"look","input":{"a":2}}],"usage":{"input_tokens":10,"cache_read_input_tokens":90,"cache_creation_input_tokens":5,"output_tokens":7}}`, convo(t, raw))
	if r.Stop != StopTools || r.Text != "mở" || len(r.Calls) != 1 || string(r.Calls[0].Args) != `{"a":2}` || r.Usage != (Usage{105, 90, 7}) {
		t.Errorf("đọc sai: %+v", r)
	}
	if req.URL.Path != "/v1/messages" || req.Header.Get("x-api-key") != "k" {
		t.Error("sai địa chỉ / key")
	}
	msgs := body["messages"].([]any)
	has(t, "lượt model gửi lại nguyên", text(msgs[1]), `"signature":"abc"`)
	res := msgs[2].(map[string]any)["content"].([]any)
	if len(res) != 2 || res[0].(map[string]any)["type"] != "tool_result" || res[1].(map[string]any)["is_error"] != true {
		t.Errorf("kết quả tool phải chung một tin nhắn: %s", text(res))
	}
	has(t, "ảnh trong kết quả", text(res[0]), `"media_type":"image/png"`)
	has(t, "body", text(body), `"cache_control":{"type":"ephemeral"}`, `"input_schema":{`)
	// sau khi rút gọn (không còn Raw): dựng lại, tham số hỏng thành object rỗng
	_, body, _ = exchange(t, KindAnthropic, `{"stop_reason":"end_turn","content":[]}`, convo(t, ""))
	has(t, "dựng lại", text(body["messages"].([]any)[1]), `"id":"c2","input":{}`)
}

func TestOpenAICompatChat(t *testing.T) {
	r, body, req := exchange(t, KindOpenAI, `{"choices":[{"finish_reason":"stop","message":{"content":null,"tool_calls":[{"id":"","function":{"name":"look","arguments":"{\"a\":2}"}},{"id":"x","function":{"name":"look","arguments":{"a":3}}}]}}],"usage":{"prompt_tokens":100,"completion_tokens":7,"prompt_tokens_details":{"cached_tokens":60}}}`, convo(t, ""))
	if r.Stop != StopTools || len(r.Calls) != 2 || r.Calls[0].ID == "" || string(r.Calls[1].Args) != `{"a":3}` || r.Usage != (Usage{100, 60, 7}) {
		t.Errorf("đọc sai: %+v", r)
	}
	if req.URL.Path != "/chat/completions" {
		t.Error(req.URL.Path)
	}
	msgs := body["messages"].([]any)
	roles := []string{}
	for _, m := range msgs {
		roles = append(roles, m.(map[string]any)["role"].(string))
	}
	// ảnh của kết quả tool ở tin nhắn user riêng, đứng sau MỌI kết quả tool của lượt
	if got := strings.Join(roles, " "); got != "system user assistant tool tool user user" {
		t.Error(got)
	}
	has(t, "ảnh", text(msgs[5]), "data:image/png;base64,")
	has(t, "tham số hỏng", text(msgs[2]), `"arguments":"{}"`)
}

func TestOpenAIResponsesChat(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/responses" {
			t.Error(r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = io.WriteString(w, `{"status":"completed","output":[{"type":"reasoning","id":"rs","encrypted_content":"zz"},{"type":"message","content":[{"type":"output_text","text":"mở"}]},{"type":"function_call","call_id":"t1","name":"look","arguments":"{\"a\":2}"}],"usage":{"input_tokens":100,"input_tokens_details":{"cached_tokens":60},"output_tokens":7}}`)
	}))
	defer srv.Close()
	c := &openaiResponses{Config{BaseURL: srv.URL, Model: "m", Key: "k"}, srv.Client()}
	r, err := c.Chat(context.Background(), "luật", someTools, convo(t, `[{"type":"reasoning","encrypted_content":"abc"},{"type":"function_call","call_id":"c1","name":"look","arguments":"{}"}]`))
	if err != nil || r.Stop != StopTools || r.Text != "mở" || r.Calls[0].ID != "t1" || r.Usage != (Usage{100, 60, 7}) {
		t.Fatalf("%+v %v", r, err)
	}
	s := text(body["input"])
	has(t, "input", s, `"encrypted_content":"abc"`, `"type":"function_call_output"`, `"type":"input_image"`, `"nhanh lên"`)
	has(t, "body", text(body), `"store":false`, `"strict":false`)
}

func TestGeminiChat(t *testing.T) {
	raw := `{"role":"model","parts":[{"functionCall":{"name":"look","args":{}},"thoughtSignature":"abc"}]}`
	r, body, req := exchange(t, KindGemini, `{"candidates":[{"finishReason":"STOP","content":{"role":"model","parts":[{"text":"nghĩ","thought":true},{"text":"mở"},{"functionCall":{"id":"g1","name":"look","args":{"a":2}},"thoughtSignature":"s"}]}}],"usageMetadata":{"promptTokenCount":100,"cachedContentTokenCount":60,"candidatesTokenCount":5,"thoughtsTokenCount":2}}`, convo(t, raw))
	if r.Stop != StopTools || r.Text != "mở" || r.Calls[0].ID != "g1" || r.Usage != (Usage{100, 60, 7}) {
		t.Errorf("đọc sai: %+v", r)
	}
	if req.URL.Path != "/v1beta/models/m:generateContent" {
		t.Error(req.URL.Path)
	}
	c := body["contents"].([]any)
	has(t, "chữ ký", text(c[1]), `"thoughtSignature":"abc"`)
	has(t, "kết quả", text(c[2]), `"functionResponse":{"id":"c1","name":"look"`, `"inlineData"`, `"error":"sai tham số"`)
	_, body, _ = exchange(t, KindGemini, `{"candidates":[]}`, convo(t, ""))
	has(t, "dựng lại", text(body["contents"].([]any)[1]), geminiNoSignature)
}

func TestChatStops(t *testing.T) {
	for _, c := range []struct{ kind, reply, want string }{
		{KindAnthropic, `{"stop_reason":"max_tokens","content":[]}`, StopLength},
		{KindAnthropic, `{"stop_reason":"refusal","content":[]}`, StopRefused},
		{KindOpenAI, `{"choices":[{"finish_reason":"length","message":{"content":"a"}}]}`, StopLength},
		{KindOpenAI, `{"choices":[{"finish_reason":"stop","message":{"refusal":"không"}}]}`, StopRefused},
		{KindGemini, `{"candidates":[{"finishReason":"MAX_TOKENS"}]}`, StopLength},
		{KindGemini, `{"candidates":[]}`, StopRefused},
	} {
		if r, _, _ := exchange(t, c.kind, c.reply, []Msg{{Role: RoleUser, Text: "a"}}); r.Stop != c.want {
			t.Errorf("%s %s: %q", c.kind, c.reply, r.Stop)
		}
	}
}

func TestRetryable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "7")
		http.Error(w, `{"error":{"message":"chậm lại"}}`, http.StatusTooManyRequests)
	}))
	c, _ := NewChat(Config{Kind: KindAnthropic, BaseURL: srv.URL, Key: "k"}, srv.Client())
	_, err := c.Chat(context.Background(), "", nil, nil)
	if d, ok := Retryable(err); !ok || d != 7*time.Second {
		t.Error(d, ok, err)
	}
	srv.Close()
	cut := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		conn, _, _ := http.NewResponseController(w).Hijack()
		conn.Close() // đang gọi thì mất kết nối
	}))
	defer cut.Close()
	c, _ = NewChat(Config{Kind: KindAnthropic, BaseURL: cut.URL, Key: "k"}, cut.Client())
	if _, err = c.Chat(context.Background(), "", nil, nil); err == nil {
		t.Fatal("mất kết nối mà không báo")
	} else if _, ok := Retryable(err); !ok || strings.Contains(err.Error(), "Client.Timeout") {
		t.Error("đứt mạng phải thử lại được:", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = c.Chat(ctx, "", nil, nil)
	if _, ok := Retryable(err); ok || !errors.Is(err, context.Canceled) {
		t.Error("người dùng dừng thì không thử lại:", err)
	}
	if _, ok := Retryable(&Error{Status: 401}); ok {
		t.Error("sai key thì không thử lại")
	}
}

func TestNewChatDefaults(t *testing.T) {
	c, err := NewChat(Config{Key: "k"}, nil)
	if o, ok := c.(*openaiResponses); err != nil || !ok || o.c.Model != ChatOpenAIModel {
		t.Error("OpenAI chính hãng đi Responses API", err)
	}
	if _, err = NewChat(Config{BaseURL: "http://localhost:11434/v1"}, nil); err == nil {
		t.Error("AI trên máy phải có tên model")
	}
}

func TestRefusedIsNotRetried(t *testing.T) {
	srv := httptest.NewServer(nil)
	url := srv.URL
	srv.Close() // cổng vừa đóng: không ai nghe
	_, err := post(t.Context(), http.DefaultClient, url, nil, map[string]any{})
	if _, again := Retryable(err); err == nil || again || !strings.Contains(err.Error(), "không có máy chủ nào") {
		t.Fatalf("%v (thử lại: %v)", err, again)
	}
}
