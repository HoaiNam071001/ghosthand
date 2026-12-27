package ai

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// geminiChat – generateContent có gọi tool (Gemini 3 trở lên: ảnh nằm được trong kết quả tool).
type geminiChat struct {
	c  Config
	hc *http.Client
}

// geminiNoSignature – chữ ký thay thế hãng cho dùng khi gửi lại lời gọi tool mà không còn chữ ký gốc (đã rút gọn lịch sử).
const geminiNoSignature = "skip_thought_signature_validator"

func (g *geminiChat) Chat(ctx context.Context, sys string, tools []Tool, msgs []Msg) (Reply, error) {
	body := map[string]any{
		"systemInstruction": map[string]any{"parts": []map[string]string{{"text": sys}}},
		"contents":          geminiContents(msgs),
		"generationConfig":  map[string]any{"maxOutputTokens": chatMaxTokens},
	}
	if len(tools) > 0 {
		list := make([]map[string]any, len(tools))
		for i, t := range tools {
			list[i] = map[string]any{"name": t.Name, "description": t.Desc, "parametersJsonSchema": t.Schema}
		}
		body["tools"] = []map[string]any{{"functionDeclarations": list}}
	}
	endpoint := g.c.BaseURL + "/v1beta/models/" + url.PathEscape(g.c.Model) + ":generateContent"
	data, err := post(ctx, g.hc, endpoint, map[string]string{"x-goog-api-key": g.c.Key}, body)
	if err != nil {
		return Reply{}, err
	}
	var resp struct {
		Candidates []struct {
			Content json.RawMessage `json:"content"`
			Finish  string          `json:"finishReason"`
		} `json:"candidates"`
		Usage struct {
			In       int `json:"promptTokenCount"`
			Cached   int `json:"cachedContentTokenCount"`
			Out      int `json:"candidatesTokenCount"`
			Thoughts int `json:"thoughtsTokenCount"`
		} `json:"usageMetadata"`
	}
	if json.Unmarshal(data, &resp) != nil {
		return Reply{}, errors.New("phản hồi AI không đúng dạng generateContent")
	}
	u := resp.Usage
	r := Reply{Stop: StopDone, Usage: Usage{In: u.In, CachedIn: u.Cached, Out: u.Out + u.Thoughts}}
	if len(resp.Candidates) == 0 { // câu hỏi bị chặn từ đầu
		r.Stop = StopRefused
		return r, nil
	}
	c := resp.Candidates[0]
	var content struct {
		Parts []struct {
			Text    string `json:"text"`
			Thought bool   `json:"thought"`
			Call    *struct {
				ID   string          `json:"id"`
				Name string          `json:"name"`
				Args json.RawMessage `json:"args"`
			} `json:"functionCall"`
		} `json:"parts"`
	}
	if len(c.Content) > 0 {
		if json.Unmarshal(c.Content, &content) != nil {
			return Reply{}, errors.New("phản hồi AI không đúng dạng generateContent")
		}
	}
	if len(content.Parts) > 0 {
		r.Raw = c.Content
	}
	for i, p := range content.Parts {
		switch {
		case p.Call != nil:
			id := p.Call.ID
			if id == "" { // model cũ không đặt mã; khớp theo tên và thứ tự
				id = fmt.Sprintf("%s%d", noCallID, i)
			}
			args := p.Call.Args
			if len(args) == 0 {
				args = json.RawMessage("{}")
			}
			r.Calls, r.Stop = append(r.Calls, Call{ID: id, Name: p.Call.Name, Args: args}), StopTools
		case !p.Thought:
			r.Text += p.Text
		}
	}
	switch c.Finish {
	case "MAX_TOKENS", "MALFORMED_FUNCTION_CALL", "MALFORMED_RESPONSE":
		r.Stop = StopLength
	case "SAFETY", "BLOCKLIST", "PROHIBITED_CONTENT", "SPII", "RECITATION", "IMAGE_SAFETY":
		r.Stop = StopRefused
	}
	return r, nil
}

const noCallID = "noid-"

func geminiContents(msgs []Msg) []any {
	out := []any{}
	for _, m := range msgs {
		if m.Role == RoleAssistant && len(m.Raw) > 0 {
			out = append(out, m.Raw)
			continue
		}
		parts := []map[string]any{}
		for _, r := range m.Results {
			key := "output"
			if r.IsError {
				key = "error"
			}
			fr := map[string]any{"name": r.Name, "response": map[string]string{key: r.Text}}
			if len(r.ID) < len(noCallID) || r.ID[:len(noCallID)] != noCallID {
				fr["id"] = r.ID
			}
			if len(r.Images) > 0 {
				fr["parts"] = geminiImages(r.Images)
			}
			parts = append(parts, map[string]any{"functionResponse": fr})
		}
		parts = append(parts, geminiImages(m.Images)...)
		if m.Text != "" {
			parts = append(parts, map[string]any{"text": m.Text})
		}
		for i, c := range m.Calls {
			p := map[string]any{"functionCall": map[string]any{"name": c.Name, "args": argsObject(c.Args)}}
			if i == 0 {
				p["thoughtSignature"] = geminiNoSignature
			}
			parts = append(parts, p)
		}
		role := "user"
		if m.Role == RoleAssistant {
			role = "model"
		}
		out = append(out, map[string]any{"role": role, "parts": parts})
	}
	return out
}

func geminiImages(images [][]byte) []map[string]any {
	out := []map[string]any{}
	for _, b := range images {
		out = append(out, map[string]any{"inlineData": map[string]string{"mimeType": imageMime(b), "data": base64.StdEncoding.EncodeToString(b)}})
	}
	return out
}
