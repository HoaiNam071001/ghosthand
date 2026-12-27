package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ghosthand/internal/mcphost"
)

func TestParseConnect(t *testing.T) {
	for in, want := range map[string]connectArgs{
		"connect codex":           {app: "codex"},
		"connect codex --replace": {app: "codex", replace: true},
		"connect --list":          {list: true},
		"disconnect codex":        {app: "codex", remove: true},
	} {
		if got, err := parseConnect(strings.Fields(in)); err != nil || got != want {
			t.Errorf("%s: %+v, %v", in, got, err)
		}
	}
	for _, in := range []string{"connect", "disconnect", "disconnect --list", "connect a b", "connect a --lạ"} {
		if _, err := parseConnect(strings.Fields(in)); err == nil || errors.Is(err, errHelp) {
			t.Errorf("%s: phải báo sai lệnh, nhận %v", in, err)
		}
	}
	if !IsCommand([]string{"connect"}) || !IsCommand([]string{"disconnect"}) {
		t.Error("IsCommand thiếu connect / disconnect")
	}
}

func TestConnectCommand(t *testing.T) {
	home := t.TempDir()
	env := mcphost.Env{Home: home, ConfigDir: filepath.Join(home, "cfg"), Getenv: func(string) string { return "" }}
	os.MkdirAll(filepath.Join(home, ".cursor"), 0o755)
	run := func(a connectArgs) (int, string) {
		var out, errOut bytes.Buffer
		code := connectIn(env, "/app/ghosthand", a, &out, &errOut)
		return code, out.String() + errOut.String()
	}
	if code, s := run(connectArgs{app: "cursor"}); code != ExitOK || !strings.Contains(s, "đã nối") {
		t.Errorf("nối: %d %s", code, s)
	}
	if code, s := run(connectArgs{list: true}); code != ExitOK || strings.Count(s, "\n") < 7 || !strings.Contains(s, "đã nối") || !strings.Contains(s, "không thấy") {
		t.Errorf("danh sách: %d %s", code, s)
	}
	if code, s := run(connectArgs{app: "cursor", remove: true}); code != ExitOK || !strings.Contains(s, "chưa nối") {
		t.Errorf("gỡ: %d %s", code, s)
	}
	if code, _ := run(connectArgs{app: "codex"}); code != ExitFail {
		t.Errorf("app chưa cài phải trả mã %d, nhận %d", ExitFail, code)
	}
}
