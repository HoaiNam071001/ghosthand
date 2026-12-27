package applog

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRedact(t *testing.T) {
	for in, want := range map[string]string{
		"Authorization: Bearer abc.def-123":              "Authorization: ••• •••",
		"gọi bằng Bearer abcdef123456 xong":              "gọi bằng Bearer ••• xong",
		"khoá sk-ant-api03-abcdefghijkl lỗi":             "khoá ••• lỗi",
		"ghp_abcdefghijklmnopqrstuvwxyz0123":             "•••",
		"GET https://x.vn/a?token=abc123&page=2":         "GET https://x.vn/a?token=•••&page=2",
		`{"password": "a b c", "user": "an"}`:            `{"password": •••, "user": "an"}`,
		"https://an:mk@may.vn/x":                         "https://•••@may.vn/x",
		"mở /Users/an/Documents/a.json lỗi":              "mở ~/Documents/a.json lỗi",
		"lượt 20261227 nguồn ai: fail (element_missing)": "lượt 20261227 nguồn ai: fail (element_missing)",
		"tokenizer chạy 12 token":                        "tokenizer chạy 12 token",
	} {
		if got := redact(in, "/Users/an"); got != want {
			t.Errorf("%q\n  ra   %q\n  cần  %q", in, got, want)
		}
	}
	for _, in := range []string{`C:\Users\an\x`, `{"p":"C:\\Users\\an\\x"}`} {
		if got := redact(in, `C:\Users\an`); strings.Contains(got, "Users") {
			t.Errorf("thư mục nhà Windows còn lộ: %q", got)
		}
	}
}

func TestRotate(t *testing.T) {
	dir := t.TempDir()
	w := &writer{dir: dir, max: 100}
	if err := w.open(); err != nil {
		t.Fatal(err)
	}
	for i := range 60 {
		fmt.Fprintf(w, "dòng %02d\n", i) // 10 byte
	}
	w.f.Close()
	if got := Files(dir); !slices.Equal(got, []string{FileName, FileName + ".1", FileName + ".2"}) {
		t.Fatalf("%v", got)
	}
	var all string
	for _, n := range []string{".2", ".1", ""} {
		b, _ := os.ReadFile(filepath.Join(dir, FileName+n))
		if len(b) > 100 {
			t.Errorf("%s dài %d byte", n, len(b))
		}
		all += string(b)
	}
	if !strings.HasSuffix(all, "dòng 58\ndòng 59\n") || strings.Contains(all, "dòng 00") || strings.Count(all, "\n") < 20 {
		t.Errorf("mất dòng mới hoặc giữ dòng quá cũ:\n%s", all)
	}
}

func TestStart(t *testing.T) {
	dir := t.TempDir()
	out, flags := log.Writer(), log.Flags()
	t.Cleanup(func() { log.SetOutput(out); log.SetFlags(flags) })
	os.WriteFile(filepath.Join(dir, crashName), []byte("panic: x"), 0o600)
	if err := Start(dir); err != nil {
		t.Fatal(err)
	}
	log.Printf("lỗi token=abc\ngiả dòng khác")
	b, _ := os.ReadFile(filepath.Join(dir, FileName))
	if s := string(b); strings.Contains(s, "abc") || strings.Count(s, "\n") != 2 || !strings.Contains(s, "bị sập") {
		t.Errorf("%q", s)
	}
	if !slices.Contains(Files(dir), crashName+".1") {
		t.Error("vết sập lần trước phải được giữ")
	}
}

// exe Windows mở từ Explorer không có stderr – dòng nhật ký vẫn phải tới file.
func TestStartWithoutStderr(t *testing.T) {
	dir := t.TempDir()
	old, oldFlags := os.Stderr, log.Flags()
	r, broken, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	r.Close()
	broken.Close()
	os.Stderr = broken
	t.Cleanup(func() {
		os.Stderr = old
		log.SetOutput(old)
		log.SetFlags(oldFlags)
	})
	if err := Start(dir); err != nil {
		t.Fatal(err)
	}
	log.Print("vẫn phải có")
	b, _ := os.ReadFile(filepath.Join(dir, FileName))
	if !strings.Contains(string(b), "vẫn phải có") {
		t.Errorf("file nhật ký thiếu dòng: %q", b)
	}
}
