package store

import (
	"fmt"
	"slices"
	"strings"

	"ghosthand/internal/instant"
)

// AgentAPI – không mượn app AI nào: gọi thẳng nhà cung cấp ở Cài đặt → Hỏi AI bằng key của người dùng, hoặc AI chạy trên máy.
const AgentAPI = "api"

// AssistantSettings – trợ lý trong app (bước 74).
type AssistantSettings struct {
	Agent   string          `json:"agent,omitempty"`   // claude | codex | AgentAPI; "" = app AI đầu tiên tìm thấy, không có thì AgentAPI
	Path    string          `json:"path,omitempty"`    // file chạy chọn tay; "" = tự dò
	Auto    bool            `json:"auto,omitempty"`    // true = tự làm hết việc, không hỏi từng bước (Giới hạn AI vẫn hỏi)
	Agreed  string          `json:"agreed,omitempty"`  // app AI mà người dùng đã đồng ý gửi nội dung màn hình tới
	Aliases []instant.Alias `json:"aliases,omitempty"` // tên tắt cho lệnh tức thì
	// Chỉ dùng với AgentAPI.
	Model     string  `json:"model,omitempty"`     // "" = model ở Hỏi AI, đó cũng trống thì model mặc định của trợ lý
	LookModel string  `json:"lookModel,omitempty"` // model rẻ để tìm chỗ trong ảnh; "" = không dùng
	Price     AIPrice `json:"price"`
	TaskUSD   float64 `json:"taskUsd,omitempty"` // trần tiền mỗi việc / mỗi ngày; 0 = không đặt
	DayUSD    float64 `json:"dayUsd,omitempty"`
}

const aliasMax = 50

// Clean bỏ dòng trống, báo tên trùng.
func (s AssistantSettings) Clean() (AssistantSettings, error) {
	if !slices.Contains([]string{"", "claude", "codex", AgentAPI}, s.Agent) {
		return s, fmt.Errorf("app AI không hợp lệ: %q", s.Agent)
	}
	s.Path, s.Model, s.LookModel = strings.TrimSpace(s.Path), strings.TrimSpace(s.Model), strings.TrimSpace(s.LookModel)
	for _, v := range []float64{s.Price.In, s.Price.Cached, s.Price.Out, s.TaskUSD, s.DayUSD} {
		if !(v >= 0 && v < 1e6) { // cả NaN
			return s, fmt.Errorf("giá và trần tiền phải là số từ 0 trở lên")
		}
	}
	if (s.TaskUSD > 0 || s.DayUSD > 0) && !s.Price.Known() {
		return s, fmt.Errorf("đặt trần tiền thì cần nhập giá vào và giá ra của model")
	}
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
