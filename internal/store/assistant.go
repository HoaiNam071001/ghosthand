package store

import (
	"fmt"
	"slices"
	"strings"

	"ghosthand/internal/instant"
)

// AssistantSettings – trợ lý trong app (bước 74): mượn app AI dòng lệnh đã cài.
type AssistantSettings struct {
	Agent   string          `json:"agent,omitempty"`   // claude | codex; "" = app đầu tiên tìm thấy
	Path    string          `json:"path,omitempty"`    // file chạy chọn tay; "" = tự dò
	Auto    bool            `json:"auto,omitempty"`    // true = tự làm hết việc, không hỏi từng bước (Giới hạn AI vẫn hỏi)
	Agreed  string          `json:"agreed,omitempty"`  // app AI mà người dùng đã đồng ý gửi nội dung màn hình tới
	Aliases []instant.Alias `json:"aliases,omitempty"` // tên tắt cho lệnh tức thì
}

const aliasMax = 50

// Clean bỏ dòng trống, báo tên trùng.
func (s AssistantSettings) Clean() (AssistantSettings, error) {
	if !slices.Contains([]string{"", "claude", "codex"}, s.Agent) {
		return s, fmt.Errorf("app AI không hợp lệ: %q", s.Agent)
	}
	s.Path = strings.TrimSpace(s.Path)
	out, seen := []instant.Alias{}, map[string]bool{}
	for _, a := range s.Aliases {
		a.Name, a.Target = strings.TrimSpace(a.Name), strings.TrimSpace(a.Target)
		if a.Name == "" && a.Target == "" {
			continue
		}
		key := strings.ToLower(a.Name)
		switch {
		case a.Name == "" || a.Target == "":
			return s, fmt.Errorf("tên tắt cần cả tên lẫn nơi mở")
		case seen[key]:
			return s, fmt.Errorf("tên tắt “%s” bị trùng", a.Name)
		}
		seen[key] = true
		out = append(out, a)
	}
	if len(out) > aliasMax {
		return s, fmt.Errorf("tối đa %d tên tắt", aliasMax)
	}
	s.Aliases = out
	return s, nil
}

// SetAssistant lưu cài đặt trợ lý.
func SetAssistant(v AssistantSettings) (AssistantSettings, error) {
	v, err := v.Clean()
	if err != nil {
		return v, err
	}
	settingsMu.Lock()
	defer settingsMu.Unlock()
	dir, err := ConfigDir()
	if err != nil {
		return v, err
	}
	s := loadSettings(dir)
	s.Assistant = v
	return v, saveSettings(dir, s)
}
