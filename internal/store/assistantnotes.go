package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
)

// Điều người dùng bảo trợ lý nhớ (bước 74 C10), vd "Lan = lan@… trong Outlook". Chỉ người dùng ghi: model không có tool nào để tự ghi,
// chữ trên trang web có thể dụ nó nhớ bậy. Riêng từng máy, không đồng bộ.

const (
	notesMax  = 30
	noteRunes = 200
)

var (
	notesMu    sync.Mutex
	secretWord = regexp.MustCompile(`(?i)(mật khẩu|mat khau|password|passwd|passcode|api[ _-]?key|secret|token|mã pin|\botp\b)([^:=]{0,20}[:=]|\s*(là|is)\s)`)
	secretRun  = regexp.MustCompile(`[A-Za-z0-9_\-+/=]{20,}`)
)

// looksSecret – giống mật khẩu / khoá: có từ chỉ mật khẩu kèm giá trị, hoặc chuỗi dài lẫn chữ hoa, chữ thường và số.
func looksSecret(s string) bool {
	if secretWord.MatchString(s) {
		return true
	}
	for _, r := range secretRun.FindAllString(s, -1) {
		if strings.ContainsFunc(r, unicode.IsUpper) && strings.ContainsFunc(r, unicode.IsLower) && strings.ContainsFunc(r, unicode.IsDigit) || strings.HasPrefix(r, "sk-") {
			return true
		}
	}
	return false
}

func notesPath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "assistant", "notes.json"), nil
}

// AssistantNotes – theo thứ tự ghi.
func AssistantNotes() []string {
	notesMu.Lock()
	defer notesMu.Unlock()
	return loadNotes()
}

func loadNotes() []string {
	out := []string{}
	path, err := notesPath()
	if err != nil {
		return out
	}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	if out == nil {
		return []string{}
	}
	return out
}

func saveNotes(list []string) error {
	path, err := notesPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, b)
}

// AddAssistantNote thêm một điều, trả danh sách mới.
func AddAssistantNote(text string) ([]string, error) {
	text = strings.Join(strings.Fields(text), " ")
	notesMu.Lock()
	defer notesMu.Unlock()
	list := loadNotes()
	switch {
	case text == "":
		return list, errors.New("chưa ghi gì")
	case len([]rune(text)) > noteRunes:
		return list, fmt.Errorf("dài quá %d chữ – viết gọn lại", noteRunes)
	case looksSecret(text):
		return list, errors.New("trông giống mật khẩu hoặc khoá nên không ghi: điều nhớ được gửi cho AI. Cất ở Cài đặt → Bí mật rồi dùng {{secret.tên}}")
	case slices.Contains(list, text):
		return list, nil
	case len(list) >= notesMax:
		return list, fmt.Errorf("đã đủ %d điều – xoá bớt ở Cài đặt → AI → Trợ lý", notesMax)
	}
	list = append(list, text)
	return list, saveNotes(list)
}

// RemoveAssistantNote xoá một điều, trả danh sách mới.
func RemoveAssistantNote(text string) ([]string, error) {
	notesMu.Lock()
	defer notesMu.Unlock()
	list := slices.DeleteFunc(loadNotes(), func(s string) bool { return s == text })
	return list, saveNotes(list)
}
