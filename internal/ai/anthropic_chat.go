package ai

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
)

// anthropicChat – Messages API có gọi tool. Bật cache cho cả lượt (tools + system + tin nhắn cũ đứng yên giữa các lượt).
type anthropicChat struct {
	c  Config
	hc *http.Client
}

func (a *anthropicChat) Chat(ctx context.Context, sys string, tools []Tool, msgs []Msg) (Reply, error) {
	body := map[string]any{
		"model": a.c.Model, "max_tokens": chatMaxTokens, "system": sys,
		"cache_control": map[string]string{"type": "ephemeral"},
		"messages":      anthropicMsgs(msgs),
	}
	if len(tools) > 0 {
		list := make([]map[string]any, len(tools))
		for i, t := range tools {
			list[i] = map[string]any{"name": t.Name, "description": t.Desc, "input_schema": t.Schema}
		}
		body["tools"] = list
	}
	data, err := post(ctx, a.hc, a.c.BaseURL+"/v1/messages", map[string]string{"x-api-key": a.c.Key, "anthropic-version": "2023-06-01"}, body)
	if err != nil {
		return Reply{}, err
	}
	var resp struct {
		Content    json.RawMessage `json:"content"`
		StopReason string          `json:"stop_reason"`
		Usage      struct {
			In     int `json:"input_tokens"`
			Write  int `json:"cache_creation_input_tokens"`
			Cached int `json:"cache_read_input_tokens"`
			Out    int `json:"output_tokens"`
		} `json:"usage"`
	}
	var blocks []struct {
		Type  string          `json:"type"`
		Text  string          `json:"text"`
		ID    string          `json:"id"`
		Name  string          `json:"name"`
		Input json.RawMessage `json:"input"`
	}
	if json.Unmarshal(data, &resp) != nil || json.Unmarshal(resp.Content, &blocks) != nil {
		return Reply{}, errors.New("phản hồi AI không đúng dạng Messages API")
	}
	u := resp.Usage
	r := Reply{Raw: resp.Content, Usage: Usage{In: u.In + u.Write + u.Cached, CachedIn: u.Cached, Out: u.Out}}
	for _, b := range blocks {
		switch b.Type {
		case "text":
			r.Text += b.Text
		case "tool_use":
			r.Calls = append(r.Calls, Call{ID: b.ID, Name: b.Name, Args: b.Input})
		}
	}
	switch resp.StopReason {
	case "tool_use":
		r.Stop = StopTools
	case "max_tokens", "model_context_window_exceeded", "schema_enforcement_failed":
		r.Stop = StopLength
	case "refusal":
		r.Stop = StopRefused
	default:
		r.Stop = StopDone
	}
	return r, nil
}

func anthropicMsgs(msgs []Msg) []map[string]any {
	out := make([]map[string]any, 0, len(msgs))
	for _, m := range msgs {
		if m.Role == RoleAssistant && len(m.Raw) > 0 {
			out = append(out, map[string]any{"role": RoleAssistant, "content": m.Raw})
			continue
		}
		blocks := []map[string]any{}
		for _, r := range m.Results { // kết quả tool phải đứng đầu tin nhắn
			blocks = append(blocks, map[string]any{"type": "tool_result", "tool_use_id": r.ID, "is_error": r.IsError,
				"content": append([]map[string]any{{"type": "text", "text": orBlank(r.Text)}}, anthropicImages(r.Images)...)})
		}
		blocks = append(blocks, anthropicImages(m.Images)...)
		if m.Text != "" {
			blocks = append(blocks, map[string]any{"type": "text", "text": m.Text})
		}
		for _, c := range m.Calls {
			blocks = append(blocks, map[string]any{"type": "tool_use", "id": c.ID, "name": c.Name, "input": argsObject(c.Args)})
		}
		out = append(out, map[string]any{"role": m.Role, "content": blocks})
	}
	return out
}

func anthropicImages(images [][]byte) []map[string]any {
	out := []map[string]any{}
	for _, b := range images {
		out = append(out, map[string]any{"type": "image",
			"source": map[string]string{"type": "base64", "media_type": imageMime(b), "data": base64.StdEncoding.EncodeToString(b)}})
	}
	return out
}

// orBlank – hãng không nhận khối chữ rỗng.
func orBlank(s string) string {
	if s == "" {
		return "(trống)"
	}
	return s
}
