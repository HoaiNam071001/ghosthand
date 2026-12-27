package agentcli

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// Agent – một app AI dòng lệnh dùng được.
type Agent struct {
	ID   string `json:"id"` // claude | codex
	Name string `json:"name"`
	Path string `json:"path"`
	kind kind
}

// kind – cách gọi một loại app.
type kind interface {
	args(j Job) (args []string, cleanup func(), err error)
	parser() parser
}

type known struct {
	id, name string
	kind     kind
	extras   []string // chỗ khác, dạng glob dưới thư mục nhà (bản đi kèm extension VS Code – mới nhất xếp cuối)
}

var all = []known{
	{"claude", "Claude Code", claude{}, []string{".claude/local/claude", ".vscode/extensions/anthropic.claude-code-*/resources/native-binary/claude", ".cursor/extensions/anthropic.claude-code-*/resources/native-binary/claude"}},
	{"codex", "Codex", codex{}, []string{".vscode/extensions/openai.chatgpt-*/bin/*/codex", ".cursor/extensions/openai.chatgpt-*/bin/*/codex"}},
}

// Env – nơi dò (test thay bằng thư mục tạm).
type Env struct {
	Home, Path, AppData string
	Windows             bool
	Shared              []string // thư mục lệnh chung của máy
}

// System – môi trường thật.
func System() Env {
	home, _ := os.UserHomeDir()
	e := Env{Home: home, Path: os.Getenv("PATH"), AppData: os.Getenv("APPDATA"), Windows: runtime.GOOS == "windows"}
	if !e.Windows {
		e.Shared = []string{"/opt/homebrew/bin", "/usr/local/bin"}
	}
	return e
}

// binDirs – app mở từ Finder không có PATH của terminal nên dò thêm các chỗ hay cài.
func binDirs(e Env) []string {
	dirs := append([]string{filepath.Join(e.Home, ".local", "bin"), filepath.Join(e.Home, ".npm-global", "bin"), filepath.Join(e.Home, ".bun", "bin")}, e.Shared...)
	if e.AppData != "" {
		dirs = append(dirs, filepath.Join(e.AppData, "npm"))
	}
	node, _ := filepath.Glob(filepath.Join(e.Home, ".nvm", "versions", "node", "*", "bin"))
	slices.Reverse(node)
	return append(dirs, node...)
}

// Find – các app AI tìm thấy, theo thứ tự nên dùng.
func Find(e Env) []Agent {
	out := []Agent{}
	dirs := append(filepath.SplitList(e.Path), binDirs(e)...)
	for _, k := range all {
		if p := k.find(e, dirs); p != "" {
			out = append(out, Agent{ID: k.id, Name: k.name, Path: p, kind: k.kind})
		}
	}
	return out
}

func (k known) find(e Env, dirs []string) string {
	exts := []string{""}
	if e.Windows {
		exts = []string{".exe", ".cmd"}
	}
	for _, d := range dirs {
		for _, x := range exts {
			if p := filepath.Join(d, k.id+x); d != "" && runnable(p, e.Windows) {
				return p
			}
		}
	}
	for _, g := range k.extras {
		for _, x := range exts {
			found, _ := filepath.Glob(filepath.Join(e.Home, filepath.FromSlash(g)+x))
			for _, p := range slices.Backward(found) {
				if runnable(p, e.Windows) {
					return p
				}
			}
		}
	}
	return ""
}

func runnable(p string, windows bool) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir() && (windows || st.Mode()&0o111 != 0)
}

// Pick chọn app theo Cài đặt: id ("" = app đầu tiên tìm thấy), path (chọn tay, "" = tự dò).
func Pick(e Env, id, path string) (Agent, error) {
	if path != "" {
		if !runnable(path, e.Windows) {
			return Agent{}, ErrNotFound
		}
		if id == "" && strings.Contains(strings.ToLower(filepath.Base(path)), "codex") {
			id = "codex"
		}
		for _, k := range all {
			if k.id == id || id == "" {
				return Agent{ID: k.id, Name: k.name, Path: path, kind: k.kind}, nil
			}
		}
	}
	for _, a := range Find(e) {
		if id == "" || a.ID == id {
			return a, nil
		}
	}
	return Agent{}, ErrNotFound
}
