package agentcli

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// Codex: `codex exec --json` (learn.chatgpt.com/docs/non-interactive-mode, config-reference; cờ đã thử trên bản 0.180).

type codex struct{}

func (codex) args(j Job) ([]string, func(), error) {
	srv := "mcp_servers." + serverName + "."
	args := []string{"exec", "--json", "--skip-git-repo-check", "--ignore-user-config", "-s", "read-only", "--web-search", "disabled",
		"-c", srv + "command=" + strconv.Quote(j.MCP), // chuỗi TOML cơ bản thoát ký tự như Go với đường dẫn thường gặp
		"-c", srv + `args=["--mcp"]`,
		"-c", srv + `env_vars=["` + RunEnv + `"]`, // mã lượt đi qua môi trường, không hiện trong danh sách tiến trình
		"-c", srv + `default_tools_approval_mode="approve"`, // Ghosthand tự hỏi người dùng theo mức AI
		"-c", srv + "tool_timeout_sec=600",
		"-c", srv + "required=true",
		"-c", `approval_policy="never"`,
		"-c", "features.shell_tool=false"}
	if j.Resume != "" {
		args = append(args, "resume", j.Resume)
	}
	return append(args, "-"), func() {}, nil
}

func (codex) parser() parser { return &codexOut{} }

type codexOut struct {
	r   Reply
	err error
}

type codexLine struct {
	Type     string `json:"type"`
	ThreadID string `json:"thread_id"`
	Message  string `json:"message"`
	Error    struct {
		Message string `json:"message"`
	} `json:"error"`
	Item struct {
		Type string `json:"type"`
		Text string `json:"text"`
		Tool string `json:"tool"`
	} `json:"item"`
}

func (o *codexOut) line(b []byte, on func(Event)) {
	var l codexLine
	if json.Unmarshal(b, &l) != nil {
		return
	}
	switch l.Type {
	case "thread.started":
		o.r.Session = l.ThreadID
	case "item.started":
		if l.Item.Type == "mcp_tool_call" {
			on(Event{Tool: l.Item.Tool})
		}
	case "item.completed":
		if l.Item.Type == "agent_message" { // câu cuối cùng là câu trả lời
			o.r.Text = strings.TrimSpace(l.Item.Text)
			on(Event{Text: o.r.Text})
		}
	case "turn.completed":
		o.err = nil // lỗi thoáng qua đã tự thử lại
	case "turn.failed", "error":
		msg := l.Error.Message
		if msg == "" {
			msg = l.Message
		}
		if notLoggedIn(msg) || strings.Contains(msg, "401") {
			o.err = ErrLogin
		} else {
			o.err = errors.New("Codex báo lỗi: " + msg)
		}
	}
}

func (o *codexOut) reply() (Reply, error) { return o.r, o.err }
