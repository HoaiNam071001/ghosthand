package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
)

// openaiResponses – Responses API của OpenAI. Model mới của hãng chỉ cho gọi tool đầy đủ ở đây (/chat/completions bắt tắt phần nghĩ).
// store: false – không giữ cuộc trò chuyện trên máy chủ, mỗi lượt gửi lại nguyên các mục cũ.
type openaiResponses struct {
	c  Config
	hc *http.Client
}

func (o *openaiResponses) Chat(ctx context.Context, sys string, tools []Tool, msgs []Msg) (Reply, error) {
	input, err := responsesInput(msgs)
	if err != nil {
		return Reply{}, err
	}
	body := map[string]any{"model": o.c.Model, "instructions": sys, "input": input, "store": false, "max_output_tokens": chatMaxTokens}
	if len(tools) > 0 {
		list := make([]map[string]any, len(tools))
		for i, t := range tools {
			// strict: false – schema của tool có trường tuỳ chọn, để trống thì hãng tự ép thành bắt buộc
			list[i] = map[string]any{"type": "function", "name": t.Name, "description": t.Desc, "parameters": t.Schema, "strict": false}
		}
		body["tools"] = list
	}
	data, err := post(ctx, o.hc, o.c.BaseURL+"/responses", bearer(o.c.Key), body)
	if err != nil {
		return Reply{}, err
	}
	var resp struct {
		Status     string          `json:"status"`
		Output     json.RawMessage `json:"output"`
		Incomplete struct {
			Reason string `json:"reason"`
		} `json:"incomplete_details"`
		Usage struct {
			In      int `json:"input_tokens"`
			Out     int `json:"output_tokens"`
			Details struct {
				Cached int `json:"cached_tokens"`
			} `json:"input_tokens_details"`
		} `json:"usage"`
	}
	var items []struct {
		Type    string `json:"type"`
		CallID  string `json:"call_id"`
		Name    string `json:"name"`
		Args    string `json:"arguments"`
		Content []struct {
			Type    string `json:"type"`
			Text    string `json:"text"`
			Refusal string `json:"refusal"`
		} `json:"content"`
	}
	if json.Unmarshal(data, &resp) != nil || json.Unmarshal(resp.Output, &items) != nil {
		return Reply{}, errors.New("phản hồi AI không đúng dạng Responses API")
	}
	r := Reply{Raw: resp.Output, Stop: StopDone, Usage: Usage{In: resp.Usage.In, CachedIn: resp.Usage.Details.Cached, Out: resp.Usage.Out}}
	refused := resp.Incomplete.Reason == "content_filter"
	for _, it := range items {
		switch it.Type {
		case "function_call":
			r.Calls, r.Stop = append(r.Calls, Call{ID: it.CallID, Name: it.Name, Args: json.RawMessage(it.Args)}), StopTools
		case "message":
			for _, c := range it.Content {
				if c.Type == "refusal" {
					refused, r.Text = true, r.Text+c.Refusal
				}
				r.Text += c.Text
			}
		}
	}
	switch {
	case refused:
		r.Stop = StopRefused
	case resp.Status == "incomplete":
		r.Stop = StopLength
	case resp.Status == "failed":
		return Reply{}, errors.New("AI báo lỗi giữa chừng – thử lại")
	}
	return r, nil
}

func responsesInput(msgs []Msg) ([]any, error) {
	out := []any{}
	for _, m := range msgs {
		if m.Role == RoleAssistant && len(m.Raw) > 0 {
			var items []json.RawMessage
			if err := json.Unmarshal(m.Raw, &items); err != nil {
				return nil, err
			}
			for _, it := range items {
				out = append(out, it)
			}
			continue
		}
		for _, r := range m.Results {
			text := orBlank(r.Text)
			if r.IsError {
				text = "LỖI: " + text
			}
			out = append(out, map[string]any{"type": "function_call_output", "call_id": r.ID, "output": responsesParts(text, r.Images)})
		}
		if m.Role == RoleAssistant {
			if m.Text != "" {
				out = append(out, map[string]any{"role": RoleAssistant, "content": m.Text})
			}
		} else if m.Text != "" || len(m.Images) > 0 {
			out = append(out, map[string]any{"role": RoleUser, "content": responsesParts(m.Text, m.Images)})
		}
		for _, c := range m.Calls {
			out = append(out, map[string]any{"type": "function_call", "call_id": c.ID, "name": c.Name, "arguments": string(argsObject(c.Args))})
		}
	}
	return out, nil
}

func responsesParts(text string, images [][]byte) []map[string]any {
	out := []map[string]any{}
	if text != "" {
		out = append(out, map[string]any{"type": "input_text", "text": text})
	}
	for _, b := range images {
		out = append(out, map[string]any{"type": "input_image", "image_url": dataURL(b)})
	}
	return out
}
