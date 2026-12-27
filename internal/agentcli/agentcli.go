// Package agentcli – mượn app AI dòng lệnh người dùng đã cài (Claude Code, Codex) làm bộ não cho trợ lý (bước 74 đợt 0): gửi việc
// cần làm qua stdin, app đó gọi ngược lại các tool MCP của Ghosthand, mỗi dòng JSON ở stdout là một sự kiện.
//
// Tool riêng của app AI (chạy lệnh, sửa file, tìm web) bị tắt: chúng không đi qua các chốt nhường tay, ô mật khẩu, giới hạn AI.
// Cấu hình MCP chỉ dùng cho lần gọi đó, không đụng cấu hình của người dùng.
package agentcli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// RunEnv – biến môi trường mang mã của lượt trợ lý tới `ghosthand --mcp` (cli/mcp.go gửi tiếp trong header).
const RunEnv = "GHOSTHAND_RUN"

const serverName = "ghosthand"

var (
	ErrNotFound = errors.New("chưa thấy Claude Code hay Codex trên máy – cài một trong hai, hoặc chọn file chạy ở Cài đặt → AI → Trợ lý")
	ErrLogin    = errors.New("app AI chưa đăng nhập – mở Terminal, chạy lệnh đó và đăng nhập một lần rồi thử lại")
)

// Job – một lần gọi.
type Job struct {
	Prompt  string // đã ghép lời dặn cho app AI dòng lệnh
	Text    string // đúng câu người dùng gõ
	Resume  string // mã phiên lần trước để nói tiếp; "" = việc mới
	MCP     string // file chạy Ghosthand
	Token   string // mã lượt (RunEnv)
	WorkDir string // thư mục trống riêng
}

// Event – việc app AI đang làm.
type Event struct {
	Tool string // tên tool Ghosthand vừa gọi
	Text string // câu app AI vừa nói
	// Vòng tự gọi (assistant/loop.go) báo sau mỗi lần hỏi model: token và tiền của riêng lần đó.
	Tokens  int
	CostUSD float64
}

// Reply – kết thúc bình thường.
type Reply struct {
	Text    string
	Session string
	CostUSD float64 // app AI báo mới có; tài khoản trả theo tháng thì chỉ là quy đổi
}

// parser đọc từng dòng JSON của một loại app; done = đã có câu trả lời cuối.
type parser interface {
	line(b []byte, on func(Event))
	reply() (Reply, error)
}

// Run gọi app AI, chờ xong. ctx huỷ thì giết cả cây tiến trình.
func (a Agent) Run(ctx context.Context, j Job, on func(Event)) (Reply, error) {
	args, cleanup, err := a.kind.args(j)
	if err != nil {
		return Reply{}, err
	}
	defer cleanup()
	cmd := exec.Command(a.Path, args...)
	cmd.Dir, cmd.Stdin, cmd.Env = j.WorkDir, strings.NewReader(j.Prompt), childEnv(os.Environ(), a.Path, j.Token)
	var stderr tail
	cmd.Stderr = &stderr
	cmd.WaitDelay = 2 * time.Second // tiến trình cháu còn giữ stdout sau khi app AI đã thoát
	out, err := cmd.StdoutPipe()
	if err != nil {
		return Reply{}, err
	}
	kill, err := startTree(cmd)
	if err != nil {
		return Reply{}, fmt.Errorf("không chạy được %s: %w", a.Name, err)
	}
	stop := context.AfterFunc(ctx, kill)
	defer stop()
	p := a.kind.parser()
	read(out, func(b []byte) { p.line(b, on) })
	werr := cmd.Wait()
	kill() // app AI thoát rồi vẫn dọn tiến trình con còn sót
	if ctx.Err() != nil {
		return Reply{}, context.Cause(ctx)
	}
	r, err := p.reply()
	if err != nil {
		return r, err
	}
	if r.Text == "" && werr != nil {
		msg := stderr.last()
		if notLoggedIn(msg) {
			return r, ErrLogin
		}
		if msg == "" {
			msg = werr.Error()
		}
		return r, fmt.Errorf("%s dừng giữa chừng: %s", a.Name, msg)
	}
	return r, nil
}

// read đưa từng dòng cho f; dòng dài mấy cũng nhận (kết quả tool có ảnh).
func read(r io.Reader, f func([]byte)) {
	br := bufio.NewReaderSize(r, 64<<10)
	for {
		b, err := br.ReadBytes('\n')
		if len(b) > 1 {
			f(b)
		}
		if err != nil {
			return
		}
	}
}

func notLoggedIn(s string) bool {
	s = strings.ToLower(s)
	return strings.Contains(s, "not logged in") || strings.Contains(s, "please run /login") || strings.Contains(s, "codex login")
}

// childEnv – môi trường cho app AI: PATH có thêm chỗ hay cài (bản npm cần `node`), bỏ dấu "đang ở trong Claude Code".
func childEnv(env []string, exe, token string) []string {
	out := slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return k == "CLAUDECODE" || k == "CLAUDE_CODE_ENTRYPOINT" || k == RunEnv || strings.EqualFold(k, "PATH")
	})
	dirs := []string{filepath.Dir(exe)}
	for _, kv := range env {
		if k, v, _ := strings.Cut(kv, "="); strings.EqualFold(k, "PATH") {
			dirs = append(dirs, v)
		}
	}
	dirs = append(dirs, binDirs(System())...)
	return append(out, "PATH="+strings.Join(dirs, string(os.PathListSeparator)), RunEnv+"="+token)
}

// tail giữ đoạn cuối stderr.
type tail struct{ b []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if len(t.b) > 4096 {
		t.b = t.b[len(t.b)-4096:]
	}
	return len(p), nil
}

// last – dòng cuối có chữ.
func (t *tail) last() string {
	lines := strings.Split(strings.TrimSpace(string(t.b)), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
