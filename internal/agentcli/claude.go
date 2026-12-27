package agentcli

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
)

// Claude Code: `claude -p --output-format stream-json` (code.claude.com/docs/en/headless; dạng dòng đã xem trên bản 2.1.358).

type claude struct{}

func (claude) args(j Job) ([]string, func(), error) {
	cfg := map[string]any{"mcpServers": map[string]any{serverName: map[string]any{"command": j.MCP, "args": []string{"--mcp"}, "env": map[string]string{RunEnv: j.Token}}}}
	b, err := json.Marshal(cfg)
	if err != nil {
		return nil, nil, err
	}
	f, err := os.CreateTemp("", "ghosthand-mcp-*.json") // CreateTemp đã đặt quyền 0600
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { os.Remove(f.Name()) }
	_, werr := f.Write(b)
	if err := errors.Join(werr, f.Close()); err != nil {
		cleanup()
		return nil, nil, err
	}
	args := []string{"-p", "--output-format", "stream-json", "--verbose",
		"--tools", "", // không tool riêng nào: chỉ còn tool của Ghosthand
		"--strict-mcp-config", "--mcp-config", f.Name(), "--allowedTools", "mcp__" + serverName,
		"--permission-prompts", "none", "--setting-sources", "", "--disable-slash-commands"}
	if j.Resume != "" {
		args = append(args, "--resume", j.Resume)
	}
	return args, cleanup, nil
}

func (claude) parser() parser { return &claudeOut{} }

type claudeOut struct {
	r   Reply
	err error
}

type claudeLine struct {
	Type      string  `json:"type"`
	Subtype   string  `json:"subtype"`
	SessionID string  `json:"session_id"`
	IsError   bool    `json:"is_error"`
	Result    string  `json:"result"`
	Cost      float64 `json:"total_cost_usd"`
	Parent    *string `json:"parent_tool_use_id"`
	Message   struct {
		Content json.RawMessage `json:"content"` // mảng khối; tin user có thể là chuỗi
	} `json:"message"`
	Servers []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"mcp_servers"`
}

func (o *claudeOut) line(b []byte, on func(Event)) {
	var l claudeLine
	if json.Unmarshal(b, &l) != nil {
		return
	}
	if l.SessionID != "" {
		o.r.Session = l.SessionID
	}
	switch l.Type {
	case "system":
		for _, s := range l.Servers {
			if s.Name == serverName && s.Status == "failed" {
				o.err = errors.New("Claude Code không nối được tới Ghosthand – mở lại app rồi thử")
			}
		}
	case "assistant":
		var blocks []struct{ Type, Text, Name string }
		if l.Parent != nil || json.Unmarshal(l.Message.Content, &blocks) != nil {
			return
		}
		for _, c := range blocks {
			switch c.Type {
			case "text":
				on(Event{Text: strings.TrimSpace(c.Text)})
			case "tool_use":
				on(Event{Tool: strings.TrimPrefix(c.Name, "mcp__"+serverName+"__")})
			}
		}
	case "result":
		o.r.Text, o.r.CostUSD = strings.TrimSpace(l.Result), l.Cost
		switch {
		case notLoggedIn(l.Result) && l.IsError:
			o.err = ErrLogin
		case l.IsError || l.Subtype != "success":
			msg := l.Result
			if msg == "" {
				msg = l.Subtype
			}
			o.err = errors.New("Claude Code báo lỗi: " + msg)
		}
	}
}

func (o *claudeOut) reply() (Reply, error) { return o.r, o.err }
