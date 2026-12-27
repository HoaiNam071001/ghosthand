package mcphost

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeHome – máy có Claude Code (~/.claude.json) và Codex; exe thật là một file tạm.
func fakeHome(t *testing.T) (Env, string) {
	t.Helper()
	home := t.TempDir()
	write(t, filepath.Join(home, "app", "ghosthand"), "exe")
	os.MkdirAll(filepath.Join(home, ".codex"), 0o755)
	return Env{Home: home, ConfigDir: filepath.Join(home, "cfg"), Getenv: func(string) string { return "" }}, filepath.Join(home, "app", "ghosthand")
}

func write(t *testing.T, path, s string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
}

func text(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

func TestConnectDisconnect(t *testing.T) {
	env, exe := fakeHome(t)
	path := filepath.Join(env.Home, ".claude.json")
	src := "{\n  \"id\": 9007199254740993,\n  \"b\": 1\n}\n"
	write(t, path, src)
	in, err := Connect(env, "claude-code", exe, false)
	if err != nil || in.State != Connected {
		t.Fatalf("nối: %+v, %v", in, err)
	}
	if text(path+backupSuffix) != src {
		t.Error("thiếu bản sao lưu")
	}
	if st, _ := os.Stat(path); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("quyền file đổi thành %v", st.Mode())
	}
	if in, err = Disconnect(env, "claude-code", exe); err != nil || in.State != NotConnected || text(path) != src {
		t.Errorf("gỡ: %+v, %v\n%s", in, err, text(path))
	}
	if left, _ := filepath.Glob(filepath.Join(env.Home, "*.tmp")); len(left) > 0 {
		t.Errorf("còn file tạm: %v", left)
	}
	// Codex cài rồi mà chưa có config.toml → tạo mới
	if in, err = Connect(env, "codex", exe, false); err != nil || in.State != Connected {
		t.Errorf("codex: %+v, %v", in, err)
	}
	if in, err = Connect(env, "cursor", exe, false); err == nil || in.State != NotInstalled {
		t.Errorf("app chưa cài: %+v, %v", in, err)
	}
	if _, err = Connect(env, "lạ", exe, false); err == nil || !strings.Contains(err.Error(), "claude-code") {
		t.Errorf("id lạ: %v", err)
	}
}

func TestOtherAndMissing(t *testing.T) {
	env, exe := fakeHome(t)
	path := filepath.Join(env.Home, ".claude.json")
	other := filepath.Join(env.Home, "khac", "ghosthand")
	write(t, other, "exe khác")
	src := `{"mcpServers": {"ghosthand": {"command": ` + string(mustJSON(other)) + `}}}`
	write(t, path, src)
	var oe *OtherError
	if in, err := Connect(env, "claude-code", exe, false); !errors.As(err, &oe) || oe.Target != other || in.State != Other {
		t.Fatalf("trỏ bản khác phải hỏi: %+v, %v", in, err)
	}
	if _, err := Disconnect(env, "claude-code", exe); !errors.As(err, &oe) || text(path) != src {
		t.Errorf("không được gỡ mục của bản khác: %v", err)
	}
	os.Remove(other)
	if in := List(env, exe)[1]; in.State != Missing || in.Target != other {
		t.Errorf("exe đã mất: %+v", in)
	}
	if in, err := Connect(env, "claude-code", exe, false); err != nil || in.State != Connected { // exe cũ không còn → thay luôn
		t.Errorf("sửa mục hỏng: %+v, %v", in, err)
	}
	write(t, path, `{"mcpServers": {"ghosthand": {"url": "http://127.0.0.1:1/mcp"}}}`)
	if _, err := Connect(env, "claude-code", exe, true); err != nil || strings.Contains(text(path), "url") {
		t.Errorf("replace: %v %s", err, text(path))
	}
}

func TestManualFileUntouched(t *testing.T) {
	env, exe := fakeHome(t)
	path := filepath.Join(env.Home, ".claude.json")
	src := "{\n  // ghi chú\n  \"a\": 1\n}"
	write(t, path, src)
	in, err := Connect(env, "claude-code", exe, false)
	var me *ManualError
	if !errors.As(err, &me) || in.State != Manual || !strings.Contains(in.Snippet, "--mcp") || text(path) != src || exists(path+backupSuffix) {
		t.Errorf("%+v, %v", in, err)
	}
}

func TestConcurrentWrite(t *testing.T) {
	env, exe := fakeHome(t)
	path := filepath.Join(env.Home, ".claude.json")
	write(t, path, `{"n": 0}`)
	t.Cleanup(func() { beforeReplace = func() {} })
	n := 0
	beforeReplace = func() { // app AI ghi chen hai lần đầu
		if n++; n <= 2 {
			write(t, path, `{"n": `+string(rune('0'+n))+`}`)
		}
	}
	if _, err := Connect(env, "claude-code", exe, false); err != nil || !strings.Contains(text(path), `"n": 2`) || !strings.Contains(text(path), ServerName) {
		t.Errorf("mất phần người khác ghi: %v %s", err, text(path))
	}
	write(t, path, `{"n": 0}`)
	beforeReplace = func() { n++; write(t, path, `{"n": `+string(rune('0'+n%10))+`}`) }
	if _, err := Connect(env, "claude-code", exe, false); !errors.Is(err, errBusy) || strings.Contains(text(path), ServerName) {
		t.Errorf("ghi liên tục: %v %s", err, text(path))
	}
}

func TestSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("tạo symlink trên Windows cần quyền riêng")
	}
	env, exe := fakeHome(t)
	real, link := filepath.Join(env.Home, "dotfiles", "claude.json"), filepath.Join(env.Home, ".claude.json")
	write(t, real, `{"a": 1}`)
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Connect(env, "claude-code", exe, false); err != nil || !strings.Contains(text(real), ServerName) {
		t.Errorf("%v %s", err, text(real))
	}
	if st, _ := os.Lstat(link); st.Mode()&os.ModeSymlink == 0 {
		t.Error("liên kết bị thay bằng file thường")
	}
}
