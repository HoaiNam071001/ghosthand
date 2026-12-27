package mcphost

import "fmt"

// ClientConfig – đoạn cấu hình mẫu cho một client AI (Cài đặt → AI): app chưa có trong danh sách nối tự động, hoặc file
// cấu hình có comment nên Ghosthand không tự ghi.
type ClientConfig struct {
	Client string `json:"client"` // Claude Desktop, Claude Code…
	Where  string `json:"where"`  // dán vào đâu
	Text   string `json:"text"`
}

// ClientConfigs – cấu hình stdio (exe --mcp) cho từng client; httpPort > 0 (API cho chương trình khác đang bật) thì
// thêm cấu hình HTTP cho client nối thẳng URL.
func ClientConfigs(exe string, httpPort int, token string) []ClientConfig {
	stdio := snippet([]string{"mcpServers", ServerName}, stdioEntry(exe))
	out := []ClientConfig{
		{"Claude Desktop", "claude_desktop_config.json (Settings → Developer → Edit Config)", stdio},
		{"Claude Code", "chạy trong terminal", "claude mcp add " + ServerName + " -- \"" + exe + "\" --mcp"},
		{"Cursor", "~/.cursor/mcp.json", stdio},
		{"VS Code Copilot", ".vscode/mcp.json", snippet([]string{"servers", ServerName}, stdioEntry(exe))},
		{"Codex CLI", "~/.codex/config.toml", tomlBlock(exe, "\n")},
		{"Gemini CLI", "~/.gemini/settings.json", stdio},
		{"OpenCode", "~/.config/opencode/opencode.json (bản 2)", snippet([]string{"mcp", "servers", ServerName}, openCodeEntry(exe, false))},
		{"OpenCode 1", "~/.config/opencode/opencode.json (bản 1)", snippet([]string{"mcp", ServerName}, openCodeEntry(exe, true))},
		{"GitHub Copilot CLI", "~/.copilot/mcp-config.json", snippet([]string{"mcpServers", ServerName}, copilotEntry(exe))},
	}
	if httpPort > 0 {
		out = append(out, ClientConfig{"HTTP (client nối URL)", "cổng của API cho chương trình khác", snippet([]string{"mcpServers", ServerName}, map[string]any{
			"type": "http", "url": fmt.Sprintf("http://127.0.0.1:%d/mcp", httpPort), "headers": map[string]string{"Authorization": "Bearer " + token}})})
	}
	return out
}

// entry – mục server viết vào cấu hình, thứ tự trường cố định.
type entry struct {
	Type    string   `json:"type,omitempty"`
	Command any      `json:"command"` // chuỗi; OpenCode: mảng gồm cả tham số
	Args    []string `json:"args,omitempty"`
	Tools   []string `json:"tools,omitempty"`
	Enabled bool     `json:"enabled,omitempty"`
}

func stdioEntry(exe string) entry { return entry{Command: exe, Args: []string{mcpArg}} }

func claudeCodeEntry(exe string) entry {
	return entry{Type: "stdio", Command: exe, Args: []string{mcpArg}}
}

func copilotEntry(exe string) entry {
	return entry{Type: "local", Command: exe, Args: []string{mcpArg}, Tools: []string{"*"}}
}

// openCodeEntry – bản 1 bật bằng `enabled`; bản 2 bỏ trường đó.
func openCodeEntry(exe string, v1 bool) entry {
	return entry{Type: "local", Command: []string{exe, mcpArg}, Enabled: v1}
}

// snippet – JSON lồng theo path, để dán tay.
func snippet(path []string, v any) string {
	return string(layoutJSON(nest(path, v), "", "  ", "\n"))
}
