// Package mcphost – nối / gỡ Ghosthand ở các app AI đang cài (bước 76 C4): biết file cấu hình MCP của từng app, đọc trạng
// thái, thêm hoặc bỏ đúng một mục mà không đụng phần còn lại của người dùng.
//
// Không gọi `claude mcp add` dù có lệnh đó: app giao diện không thấy PATH của terminal, và lệnh không cho biết mục cũ đang
// trỏ đi đâu. Đọc lại file ngay trước khi thay (file.go) là đủ an toàn khi Claude Code đang chạy.
package mcphost

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// ServerName – tên server trong cấu hình của app AI; mcpArg – tham số để exe chạy làm MCP qua stdio.
const (
	ServerName = "ghosthand"
	mcpArg     = "--mcp"
)

// Env – nơi tìm file cấu hình (test thay bằng thư mục tạm).
type Env struct {
	Home      string
	ConfigDir string // %APPDATA% / ~/Library/Application Support / ~/.config
	Getenv    func(string) string
}

// System – môi trường thật.
func System() (Env, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Env{}, err
	}
	dir, err := os.UserConfigDir()
	return Env{Home: home, ConfigDir: dir, Getenv: os.Getenv}, err
}

// target – mục đang có trong file: command (rỗng = không phải kiểu chạy exe) hoặc url.
type target struct{ command, url string }

// format – cách đọc / sửa một mục trong file cấu hình.
type format interface {
	read(b []byte) (*target, error) // nil = chưa có mục
	set(b []byte, exe string) ([]byte, error)
	remove(b []byte) ([]byte, error)
	snippet(exe string) string // đoạn dán tay
}

type host struct {
	id, name string
	dir      func(Env) string // có thư mục này = app đã cài
	path     func(Env) string
	format   format
}

func (e Env) or(name, fallback string) string {
	if v := e.Getenv(name); v != "" {
		return v
	}
	return filepath.Join(e.Home, fallback)
}

func homeDir(dir, file string) (func(Env) string, func(Env) string) {
	return func(e Env) string { return filepath.Join(e.Home, dir) },
		func(e Env) string { return filepath.Join(e.Home, dir, file) }
}

func hosts() []host {
	servers := func(make func(string) entry) format { return jsonServers{path: []string{"mcpServers"}, entry: make} }
	claude := func(e Env) string { return filepath.Join(e.ConfigDir, "Claude") }
	codeDir, _ := homeDir(".claude", "")
	cursorDir, cursor := homeDir(".cursor", "mcp.json")
	geminiDir, gemini := homeDir(".gemini", "settings.json")
	openDir, open := homeDir(filepath.Join(".config", "opencode"), "opencode.json")
	codex := func(e Env) string { return e.or("CODEX_HOME", ".codex") }
	copilot := func(e Env) string { return e.or("COPILOT_HOME", ".copilot") }
	in := func(dir func(Env) string, file string) func(Env) string {
		return func(e Env) string { return filepath.Join(dir(e), file) }
	}
	return []host{
		{"claude-desktop", "Claude Desktop", claude, in(claude, "claude_desktop_config.json"), servers(stdioEntry)},
		{"claude-code", "Claude Code", codeDir, func(e Env) string { return filepath.Join(e.Home, ".claude.json") }, servers(claudeCodeEntry)},
		{"cursor", "Cursor", cursorDir, cursor, servers(stdioEntry)},
		{"codex", "Codex", codex, in(codex, "config.toml"), tomlFormat{}},
		{"gemini", "Gemini CLI", geminiDir, gemini, servers(stdioEntry)},
		{"opencode", "OpenCode", openDir, open, openCode{}},
		{"copilot", "GitHub Copilot CLI", copilot, in(copilot, "mcp-config.json"), servers(copilotEntry)},
	}
}

// ---- JSON mcpServers ----

type jsonServers struct {
	path  []string
	entry func(exe string) entry
}

func (f jsonServers) at(key ...string) []string {
	return append(append(append([]string{}, f.path...), ServerName), key...)
}

func (f jsonServers) read(b []byte) (*target, error) {
	raw, err := jsonGet(b, f.at()...)
	if err != nil || raw == nil {
		return nil, err
	}
	var v struct {
		Command json.RawMessage `json:"command"`
		URL     string          `json:"url"`
	}
	_ = json.Unmarshal(raw, &v) // mục viết lạ → target rỗng, coi như trỏ nơi khác
	t := &target{url: v.URL}
	var list []string
	if json.Unmarshal(v.Command, &list) == nil && len(list) > 0 {
		t.command = list[0]
	} else {
		_ = json.Unmarshal(v.Command, &t.command)
	}
	return t, nil
}

// set – mục đã chạy một exe thì chỉ đổi command / args, giữ env, timeout… người dùng tự thêm.
func (f jsonServers) set(b []byte, exe string) ([]byte, error) {
	want := f.entry(exe)
	t, err := f.read(b)
	if err != nil {
		return nil, err
	}
	if t == nil || t.command == "" {
		return jsonSet(b, want, f.at()...)
	}
	if b, err = jsonSet(b, want.Command, f.at("command")...); err != nil || want.Args == nil {
		return b, err
	}
	return jsonSet(b, want.Args, f.at("args")...)
}

func (f jsonServers) remove(b []byte) ([]byte, error) { return jsonRemove(b, f.at()...) }

func (f jsonServers) snippet(exe string) string { return snippet(f.at(), f.entry(exe)) }

// ---- OpenCode ----

// openCode – bản 1 để server ngay dưới `mcp`, bản 2 dưới `mcp.servers`. File chưa có mục nào thì không biết máy đang chạy
// bản nào → không đoán, đưa đoạn dán tay.
type openCode struct{}

func (openCode) pick(b []byte) (jsonServers, error) {
	v1 := jsonServers{path: []string{"mcp"}, entry: func(exe string) entry { return openCodeEntry(exe, true) }}
	v2 := jsonServers{path: []string{"mcp", "servers"}, entry: func(exe string) entry { return openCodeEntry(exe, false) }}
	raw, err := jsonGet(b, "mcp")
	if err != nil {
		return v2, err
	}
	var mcp map[string]json.RawMessage
	if raw == nil || json.Unmarshal(raw, &mcp) != nil || len(mcp) == 0 {
		return v2, errUnknownVersion
	}
	var servers map[string]json.RawMessage
	if json.Unmarshal(mcp["servers"], &servers) == nil && servers["type"] == nil {
		return v2, nil
	}
	return v1, nil
}

func (o openCode) read(b []byte) (*target, error) {
	f, err := o.pick(b)
	if err == errUnknownVersion {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return f.read(b)
}

func (o openCode) set(b []byte, exe string) ([]byte, error) {
	f, err := o.pick(b)
	if err != nil {
		return nil, err
	}
	return f.set(b, exe)
}

func (o openCode) remove(b []byte) ([]byte, error) {
	f, err := o.pick(b)
	if err != nil {
		return nil, err
	}
	return f.remove(b)
}

func (o openCode) snippet(exe string) string {
	return snippet([]string{"mcp", "servers", ServerName}, openCodeEntry(exe, false))
}

// ---- Codex ----

type tomlFormat struct{}

func (tomlFormat) read(b []byte) (*target, error) {
	e, err := findTOML(b)
	if err != nil || e == nil {
		return nil, err
	}
	return &target{command: e.text(b, "command"), url: e.text(b, "url")}, nil
}

func (tomlFormat) set(b []byte, exe string) ([]byte, error) { return tomlSet(b, exe) }
func (tomlFormat) remove(b []byte) ([]byte, error)          { return tomlRemove(b) }
func (tomlFormat) snippet(exe string) string                { return tomlBlock(exe, "\n") }
