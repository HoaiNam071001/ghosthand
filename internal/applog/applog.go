// Package applog – nhật ký của app (bước 76 C8): logs/ghosthand.log xoay vòng, mọi dòng qua Redact. Ghi khởi động, lỗi, tự
// khám, kết quả từng lượt chạy; không ghi nội dung màn hình, chữ đã gõ, tên kịch bản. Ai cần ghi thì dùng gói log chuẩn.
package applog

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
)

const (
	FileName  = "ghosthand.log"
	crashName = "crash.log"
	maxSize   = 2 << 20
	keepFiles = 3 // file đang ghi + hai file cũ (.1 mới hơn .2)
)

// Start chuyển gói log chuẩn sang dir (vẫn in ra stderr) và cho Go ghi vết sập vào crash.log. Không mở được file thì app vẫn
// chạy, nhật ký chỉ ra stderr.
func Start(dir string) error {
	w := &writer{dir: dir, max: maxSize}
	if err := w.open(); err != nil {
		return err
	}
	log.SetFlags(log.Ldate | log.Ltime | log.Lmicroseconds)
	// file trước: exe Windows không có console, ghi stderr lỗi là MultiWriter dừng luôn ở đó
	log.SetOutput(redacting{io.MultiWriter(w, os.Stderr)})
	if keepCrash(dir) {
		log.Printf("lần chạy trước bị sập – vết ở %s.1", crashName)
	}
	f, err := os.OpenFile(filepath.Join(dir, crashName), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close() // SetCrashOutput giữ bản sao riêng
	return debug.SetCrashOutput(f, debug.CrashOptions{})
}

// keepCrash – crash.log có chữ = lần trước sập: cất sang .1 để lần này ghi vào file trống.
func keepCrash(dir string) bool {
	p := filepath.Join(dir, crashName)
	st, err := os.Stat(p)
	return err == nil && st.Size() > 0 && os.Rename(p, p+".1") == nil
}

// Files – tên các file nhật ký đang có, mới nhất trước.
func Files(dir string) []string {
	var out []string
	for _, n := range []string{FileName, FileName + ".1", FileName + ".2", crashName + ".1"} {
		if st, err := os.Stat(filepath.Join(dir, n)); err == nil && st.Size() > 0 {
			out = append(out, n)
		}
	}
	return out
}

// redacting – một lần Write của gói log là trọn một dòng nên che ngay ở đây.
type redacting struct{ w io.Writer }

func (r redacting) Write(p []byte) (int, error) {
	line := strings.TrimRight(string(p), "\n")
	line = strings.ReplaceAll(line, "\n", " ⏎ ") // chữ lạ có xuống dòng không được giả thành dòng nhật ký khác
	if _, err := io.WriteString(r.w, Redact(line)+"\n"); err != nil {
		return 0, err
	}
	return len(p), nil
}

type writer struct {
	mu   sync.Mutex
	dir  string
	max  int64
	f    *os.File
	size int64
}

func (w *writer) path(i int) string {
	p := filepath.Join(w.dir, FileName)
	if i > 0 {
		p += "." + string(rune('0'+i))
	}
	return p
}

func (w *writer) open() error {
	if err := os.MkdirAll(w.dir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(w.path(0), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	w.f = f
	if st, err := f.Stat(); err == nil {
		w.size = st.Size()
	}
	return nil
}

func (w *writer) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		return len(p), nil // xoay vòng hỏng trước đó – bỏ dòng, không làm hỏng việc đang chạy
	}
	if w.size > 0 && w.size+int64(len(p)) > w.max {
		w.rotate()
		if w.f == nil {
			return len(p), nil
		}
	}
	n, err := w.f.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *writer) rotate() {
	w.f.Close()
	w.f, w.size = nil, 0
	for i := keepFiles - 1; i > 0; i-- {
		_ = os.Rename(w.path(i-1), w.path(i)) // chưa có file cũ thì thôi
	}
	_ = w.open()
}
