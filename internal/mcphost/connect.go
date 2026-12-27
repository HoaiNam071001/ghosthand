package mcphost

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// State – tình trạng nối của một app AI.
type State string

const (
	NotInstalled State = "absent"  // không thấy app trên máy
	NotConnected State = "none"    // chưa có mục ghosthand
	Connected    State = "ok"      // trỏ đúng bản đang chạy
	Other        State = "other"   // trỏ bản khác (còn tồn tại) hoặc URL
	Missing      State = "missing" // trỏ exe không còn (app đã dời chỗ)
	Manual       State = "manual"  // đọc được app nhưng không tự sửa file được
)

// Info – một dòng trong danh sách Kết nối.
type Info struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	State   State  `json:"state"`
	Target  string `json:"target,omitempty"`  // đang trỏ tới đâu (other / missing)
	Reason  string `json:"reason,omitempty"`  // vì sao phải làm tay
	Snippet string `json:"snippet,omitempty"` // đoạn dán tay
}

// ManualError – file không tự sửa được; người dùng dán Snippet.
type ManualError struct {
	Info Info
}

func (e *ManualError) Error() string {
	return fmt.Sprintf("%s: %s – Ghosthand không ghi vào file này, dán tay đoạn sau vào %s:\n%s", e.Info.Name, e.Info.Reason, e.Info.Path, e.Info.Snippet)
}

// OtherError – mục ghosthand đang trỏ nơi khác; muốn thay thì gọi lại với replace.
type OtherError struct {
	Name, Target string
}

func (e *OtherError) Error() string {
	return fmt.Sprintf("%s đang trỏ tới %s", e.Name, e.Target)
}

var errUnknownVersion = errors.New("chưa biết OpenCode đang ở bản 1 hay 2 (hai bản để server ở chỗ khác nhau)")

// List – mọi app biết cách nối, kể cả app chưa cài.
func List(env Env, exe string) []Info {
	var out []Info
	for _, h := range hosts() {
		out = append(out, h.info(env, exe))
	}
	return out
}

// Connect thêm mục ghosthand trỏ tới exe. Đang trỏ bản khác còn tồn tại mà không replace → *OtherError.
func Connect(env Env, id, exe string, replace bool) (Info, error) {
	h, err := find(id)
	if err != nil {
		return Info{}, err
	}
	in := h.info(env, exe)
	if temporaryExe(exe) {
		return in, errors.New("Ghosthand đang chạy từ chỗ tạm (file .dmg hoặc thư mục Tải về) – kéo vào Applications, mở lại rồi nối")
	}
	switch in.State {
	case NotInstalled:
		return in, fmt.Errorf("không thấy %s trên máy này (chưa có %s)", h.name, h.dir(env))
	case Other:
		if !replace {
			return in, &OtherError{h.name, in.Target}
		}
	}
	err = editFile(in.Path, func(b []byte) ([]byte, error) { return h.format.set(b, exe) })
	return h.result(env, exe, err)
}

// Disconnect bỏ mục ghosthand – chỉ khi nó trỏ tới chính exe này (mục người dùng tự viết để yên).
func Disconnect(env Env, id, exe string) (Info, error) {
	h, err := find(id)
	if err != nil {
		return Info{}, err
	}
	in := h.info(env, exe)
	switch in.State {
	case NotInstalled, NotConnected:
		return in, nil
	case Other, Missing:
		return in, fmt.Errorf("%w – không phải bản này nên Ghosthand để yên; muốn bỏ thì xoá tay trong %s", &OtherError{h.name, in.Target}, in.Path)
	}
	err = editFile(in.Path, h.format.remove)
	return h.result(env, exe, err)
}

func find(id string) (host, error) {
	var ids []string
	for _, h := range hosts() {
		if h.id == id {
			return h, nil
		}
		ids = append(ids, h.id)
	}
	return host{}, fmt.Errorf("không biết app %q – dùng một trong: %s", id, strings.Join(ids, ", "))
}

func (h host) result(env Env, exe string, err error) (Info, error) {
	in := h.info(env, exe)
	if isManual(err) {
		in.State, in.Reason, in.Snippet = Manual, err.Error(), h.format.snippet(exe)
		return in, &ManualError{in}
	}
	return in, err
}

func isManual(err error) bool {
	for _, e := range []error{errNotJSON, errNotObject, errTOMLBroken, errTOMLInline, errUnknownVersion} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

func (h host) info(env Env, exe string) Info {
	in := Info{ID: h.id, Name: h.name, Path: h.path(env), State: NotConnected}
	b, _, err := readConfig(in.Path)
	if b == nil && err == nil {
		if st, e := os.Stat(h.dir(env)); e != nil || !st.IsDir() {
			in.State = NotInstalled
			return in
		}
	}
	var t *target
	if err == nil {
		t, err = h.format.read(b)
	}
	switch {
	case err != nil:
		in.State, in.Reason, in.Snippet = Manual, err.Error(), h.format.snippet(exe)
	case t == nil:
	case t.command == "":
		in.State, in.Target = Other, cmp.Or(t.url, "một mục viết tay")
	case sameFile(t.command, exe):
		in.State = Connected
	case filepath.IsAbs(t.command) && !exists(t.command):
		in.State, in.Target = Missing, t.command
	default:
		in.State, in.Target = Other, t.command
	}
	return in
}

// temporaryExe – macOS chạy app chưa cài ở đường dẫn dùng một lần (AppTranslocation) hoặc ngay trong .dmg: ghi vào cấu
// hình thì lần sau app AI không mở được.
func temporaryExe(exe string) bool {
	return strings.Contains(exe, "/AppTranslocation/") || strings.HasPrefix(exe, "/Volumes/Ghosthand")
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func sameFile(a, b string) bool {
	if a == b || (runtime.GOOS == "windows" && strings.EqualFold(filepath.Clean(a), filepath.Clean(b))) {
		return true
	}
	sa, errA := os.Stat(a)
	sb, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(sa, sb)
}
