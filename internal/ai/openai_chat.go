package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
)

// openaiChat – /chat/completions có gọi tool, cho AI chạy trên máy (Ollama, LM Studio) và các dịch vụ tương thích. Kết quả tool ở đây
// chỉ nhận chữ nên ảnh gửi ở tin nhắn user ngay sau.
type openaiChat struct {
	c  Config
	hc *http.Client
}

func bearer(key string) map[string]string {
	if key == "" {
		return nil
	}
	return map[string]string{"Authorization": "Bearer " + key}
}

func (o *openaiChat) Chat(ctx context.Context, sys string, tools []Tool, msgs []Msg) (Reply, error) {
	body := map[string]any{"model": o.c.Model, "messages": append([]map[string]any{{"role": "system", "content": sys}}, openaiMsgs(msgs)...)}
	if len(tools) > 0 {
		list := make([]map[string]any, len(tools))
		for i, t := range tools {
			list[i] = map[string]any{"type": "function", "function": map[string]any{"name": t.Name, "description": t.Desc, "parameters": t.Schema}}
		}
		body["tools"] = list
	}
	data, err := post(ctx, o.hc, o.c.BaseURL+"/chat/completions", bearer(o.c.Key), body)
	if err != nil {
		return Reply{}, err
	}
	var resp struct {
		Choices []struct {
			Finish  string `json:"finish_reason"`
			Message struct {
				Content string `json:"content"`
				Refusal string `json:"refusal"`
				Calls   []struct {
					ID       string `json:"id"`
					Function struct {
						Name string          `json:"name"`
						Args json.RawMessage `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			In      int `json:"prompt_tokens"`
			Out     int `json:"completion_tokens"`
			Details struct {
				Cached int `json:"cached_tokens"`
			} `json:"prompt_tokens_details"`
		} `json:"usage"`
	}
	if json.Unmarshal(data, &resp) != nil || len(resp.Choices) == 0 {
		return Reply{}, errors.New("phản hồi AI không đúng dạng chat/completions")
	}
	c := resp.Choices[0]
	r := Reply{Text: c.Message.Content, Usage: Usage{In: resp.Usage.In, CachedIn: resp.Usage.Details.Cached, Out: resp.Usage.Out}}
	for i, k := range c.Message.Calls {
		id := k.ID
		if id == "" { // vài máy chủ trên máy không đặt mã
			id = "call_" + string(rune('a'+i%26))
		}
		r.Calls = append(r.Calls, Call{ID: id, Name: k.Function.Name, Args: looseArgs(k.Function.Args)})
	}
	switch {
	case c.Message.Refusal != "":
		r.Stop, r.Text = StopRefused, c.Message.Refusal
	case c.Finish == "content_filter":
		r.Stop = StopRefused
	case c.Finish == "length":
		r.Stop = StopLength
	case len(r.Calls) > 0: // có máy chủ vẫn báo "stop" khi gọi tool
		r.Stop = StopTools
	default:
		r.Stop = StopDone
	}
	return r, nil
}

// looseArgs – arguments là chuỗi chứa JSON; vài máy chủ trả thẳng object.
func looseArgs(raw json.RawMessage) json.RawMessage {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return raw
	}
	if s == "" {
		s = "{}"
	}
	return json.RawMessage(s)
}

func openaiMsgs(msgs []Msg) []map[string]any {
	out := []map[string]any{}
	for _, m := range msgs {
		if m.Role == RoleAssistant {
			v := map[string]any{"role": RoleAssistant, "content": m.Text}
			if len(m.Calls) > 0 {
				calls := make([]map[string]any, len(m.Calls))
				for i, c := range m.Calls {
					calls[i] = map[string]any{"id": c.ID, "type": "function", "function": map[string]string{"name": c.Name, "arguments": string(argsObject(c.Args))}}
				}
				v["tool_calls"] = calls
			}
			out = append(out, v)
			continue
		}
		images := m.Images
		for _, r := range m.Results {
			text := orBlank(r.Text)
			if r.IsError {
				text = "LỖI: " + text
			}
			if len(r.Images) > 0 {
				text += "\n(ảnh ở tin nhắn sau)"
				images = append(images[:len(images):len(images)], r.Images...)
			}
			out = append(out, map[string]any{"role": "tool", "tool_call_id": r.ID, "content": text})
		}
		if m.Text == "" && len(images) == 0 {
			continue
		}
		if len(images) == 0 {
			out = append(out, map[string]any{"role": RoleUser, "content": m.Text})
			continue
		}
		text := m.Text
		if text == "" {
			text = "Ảnh của kết quả tool vừa rồi:"
		}
		parts := []map[string]any{{"type": "text", "text": text}}
		for _, b := range images {
			parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]string{"url": dataURL(b)}})
		}
		out = append(out, map[string]any{"role": RoleUser, "content": parts})
	}
	return out
}
