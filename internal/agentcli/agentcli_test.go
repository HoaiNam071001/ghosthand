//go:build !windows

package agentcli

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// fake dựng một app AI giả: script sh in sẵn các dòng.
func fake(t *testing.T, id, body string) Agent {
	t.Helper()
	p := filepath.Join(t.TempDir(), id)
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	a, err := Pick(Env{}, id, p)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func job(t *testing.T) Job {
	return Job{Prompt: "mở báo cáo", MCP: "/x/ghosthand", Token: "ma-luot", WorkDir: t.TempDir()}
}

func TestClaude(t *testing.T) {
	a := fake(t, "claude", `got=$(cat)
[ "$got" = "mở báo cáo" ] && [ "$GHOSTHAND_RUN" = ma-luot ] || exit 9
cat <<'X'
{"type":"system","subtype":"init","session_id":"s1","tools":[],"mcp_servers":[{"name":"ghosthand","status":"connected"}]}
không phải json
{"type":"assistant","parent_tool_use_id":null,"message":{"content":[{"type":"text","text":"Để tôi xem màn hình."},{"type":"tool_use","name":"mcp__ghosthand__describe_screen","input":{}}]},"session_id":"s1"}
{"type":"user","message":{"content":"chuỗi"},"session_id":"s1"}
{"type":"result","subtype":"success","is_error":false,"result":"Đã mở báo cáo.","session_id":"s1","total_cost_usd":0.03}
X
`)
	var evs []Event
	r, err := a.Run(context.Background(), job(t), func(e Event) { evs = append(evs, e) })
	if err != nil || r != (Reply{Text: "Đã mở báo cáo.", Session: "s1", CostUSD: 0.03}) {
		t.Fatalf("%+v %v", r, err)
	}
	if !slices.Equal(evs, []Event{{Text: "Để tôi xem màn hình."}, {Tool: "describe_screen"}}) {
		t.Errorf("%+v", evs)
	}
}

func TestCodex(t *testing.T) {
	a := fake(t, "codex", `cat >/dev/null; cat <<'X'
{"type":"thread.started","thread_id":"t1"}
{"type":"error","message":"stream disconnected, retrying"}
{"type":"item.started","item":{"id":"1","type":"mcp_tool_call","server":"ghosthand","tool":"run_step","status":"in_progress"}}
{"type":"item.completed","item":{"id":"2","type":"agent_message","text":"Xong."}}
{"type":"turn.completed","usage":{"input_tokens":10,"output_tokens":2}}
X
`)
	var tools []string
	r, err := a.Run(context.Background(), job(t), func(e Event) {
		if e.Tool != "" {
			tools = append(tools, e.Tool)
		}
	})
	if err != nil || r.Text != "Xong." || r.Session != "t1" || !slices.Equal(tools, []string{"run_step"}) {
		t.Fatalf("%+v %v %v", r, err, tools)
	}
}

func TestErrors(t *testing.T) {
	cases := []struct{ name, id, body, want string }{
		{"claude chưa đăng nhập", "claude", `echo '{"type":"result","subtype":"success","is_error":true,"result":"Not logged in · Please run /login","session_id":"s"}'; exit 1`, ErrLogin.Error()},
		{"codex chưa đăng nhập", "codex", `echo "Error: Not logged in. Run codex login" >&2; exit 1`, ErrLogin.Error()},
		{"không nối được Ghosthand", "claude", `echo '{"type":"system","mcp_servers":[{"name":"ghosthand","status":"failed"}]}'; echo '{"type":"result","subtype":"success","result":"Tôi không có tool nào"}'`, "không nối được tới Ghosthand"},
		{"hết hạn mức", "codex", `echo '{"type":"turn.failed","error":{"message":"usage limit"}}'; exit 1`, "usage limit"},
		{"sập giữa chừng", "claude", `echo "boom" >&2; exit 3`, "boom"},
	}
	for _, c := range cases {
		_, err := fake(t, c.id, c.body).Run(context.Background(), job(t), func(Event) {})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

// Dừng giữa chừng: cả tiến trình con cũng chết, không ai còn điều khiển máy.
func TestStopKillsTree(t *testing.T) {
	j := job(t)
	pidFile := filepath.Join(j.WorkDir, "pid")
	a := fake(t, "claude", "sleep 60 &\necho $! > pid.tmp; mv pid.tmp pid\nwait\n")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, err := a.Run(ctx, j, func(Event) {}); done <- err }()
	var pid int
	for range 200 {
		if b, err := os.ReadFile(pidFile); err == nil {
			pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if pid == 0 {
		t.Fatal("tiến trình con chưa chạy")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("không dừng")
	}
	for range 100 {
		if syscall.Kill(pid, 0) != nil {
			return
		}
		if out, _ := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output(); strings.HasPrefix(strings.TrimSpace(string(out)), "Z") {
			return // đã chết, chờ init dọn
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("tiến trình con còn sống")
}

// Lời nhắc và mã lượt không nằm trong tham số (hiện trong danh sách tiến trình); file cấu hình chỉ mình đọc được, xong thì xoá.
func TestArgsPrivate(t *testing.T) {
	for _, k := range all {
		args, cleanup, err := k.kind.args(Job{Prompt: "bí mật của tôi", Token: "ma-luot", MCP: "/x/ghosthand", Resume: "phien-cu"})
		if err != nil {
			t.Fatal(err)
		}
		if s := strings.Join(args, " "); strings.Contains(s, "bí mật") || strings.Contains(s, "ma-luot") || !strings.Contains(s, "phien-cu") {
			t.Errorf("%s: %s", k.id, s)
		}
		if i := slices.Index(args, "--mcp-config"); i > 0 {
			if st, err := os.Stat(args[i+1]); err != nil || st.Mode().Perm() != 0o600 {
				t.Errorf("%v %v", st, err)
			}
			cleanup()
			if _, err := os.Stat(args[i+1]); err == nil {
				t.Error("chưa xoá file cấu hình")
			}
		}
	}
}

func TestFind(t *testing.T) {
	e := Env{Home: t.TempDir()}
	put := func(rel string) string {
		p := filepath.Join(e.Home, rel)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte("x"), 0o755)
		return p
	}
	if got := Find(e); len(got) != 0 {
		t.Fatalf("%v", got)
	}
	if _, err := Pick(e, "", ""); !errors.Is(err, ErrNotFound) {
		t.Error(err)
	}
	put(".vscode/extensions/anthropic.claude-code-2.1.1-darwin/resources/native-binary/claude")
	newer := put(".vscode/extensions/anthropic.claude-code-2.1.9-darwin/resources/native-binary/claude")
	cx := put(".local/bin/codex")
	if got := Find(e); len(got) != 2 || got[0].Path != newer || got[1].Path != cx {
		t.Errorf("%+v", got)
	}
	own := put(".local/bin/claude")
	if a, err := Pick(e, "claude", ""); err != nil || a.Path != own {
		t.Errorf("bản cài riêng phải được chọn trước bản của extension: %+v %v", a, err)
	}
	if a, err := Pick(e, "codex", ""); err != nil || a.Path != cx {
		t.Errorf("%+v %v", a, err)
	}
}
