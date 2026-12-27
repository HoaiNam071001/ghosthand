package store

import (
	"fmt"
	"slices"
	"strings"
)

// Cách nhận giọng nói (VoiceSettings.Engine).
const (
	VoiceApple = "apple" // bộ nhận có sẵn của macOS
	VoiceAPI   = "api"   // /audio/transcriptions kiểu OpenAI, kể cả máy chủ whisper trên máy
)

// VoiceSettings – ra lệnh bằng giọng nói (bước 75).
type VoiceSettings struct {
	Key       string `json:"key,omitempty"`    // phím giữ để nói (app/voicekeys.go); "" = tắt
	Engine    string `json:"engine,omitempty"` // VoiceApple | VoiceAPI; "" = macOS dùng apple, hệ khác dùng api
	Lang      string `json:"lang,omitempty"`   // vi | en; "" = theo tiếng của app
	BaseURL   string `json:"baseUrl,omitempty"`
	Model     string `json:"model,omitempty"`
	APIKey    string `json:"apiKey,omitempty"`    // {{secret.<tên>}}; "" + không ghi địa chỉ = key OpenAI ở Hỏi AI
	StopWord  bool   `json:"stopWord,omitempty"`  // nghe chữ "dừng" suốt lúc trợ lý làm việc
	Wake      bool   `json:"wake,omitempty"`      // nghe "Ghosthand ơi" suốt lúc app mở
	ReadAloud bool   `json:"readAloud,omitempty"` // đọc câu trả lời của trợ lý
}

// Clean kiểm và bỏ khoảng trắng thừa.
func (v VoiceSettings) Clean() (VoiceSettings, error) {
	v.BaseURL, v.Model, v.APIKey = strings.TrimSpace(v.BaseURL), strings.TrimSpace(v.Model), strings.TrimSpace(v.APIKey)
	if !slices.Contains([]string{"", VoiceApple, VoiceAPI}, v.Engine) {
		return v, fmt.Errorf("cách nhận giọng nói không hợp lệ: %q", v.Engine)
	}
	if !slices.Contains([]string{"", "vi", "en"}, v.Lang) {
		return v, fmt.Errorf("tiếng nói không hợp lệ: %q", v.Lang)
	}
	return v, AISettings{BaseURL: v.BaseURL, Key: v.APIKey}.Check()
}

// SetVoice lưu cài đặt giọng nói.
func SetVoice(v VoiceSettings) (VoiceSettings, error) {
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
	s.Voice = v
	return v, saveSettings(dir, s)
}
