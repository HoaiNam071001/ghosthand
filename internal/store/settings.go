// Package store – dữ liệu app lưu trên máy (không thuộc file kịch bản): cấu hình, file mở gần đây, giá trị input lần
// trước, lịch sử chạy. Mọi thứ trong ConfigDir().
package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"ghosthand/internal/policy"
)

// Cấu hình app (không thuộc kịch bản), lưu ở os.UserConfigDir()/ghosthand/settings.json.
// Bản nháp tự lưu (draft.json, storage.go ở root) nằm cùng thư mục.

const (
	ThemeLight  = "light"
	ThemeDark   = "dark"
	ThemeSystem = "system"
)

type Settings struct {
	Theme    string          `json:"theme"`            // light | dark | system
	Language string          `json:"language"`         // vi | en | system (bước 64; system = theo ngôn ngữ hệ điều hành, frontend tự chọn)
	Recent   []string        `json:"recent,omitempty"` // file kịch bản mở / lưu gần đây, mới nhất trước (storage.go)
	API      APISettings     `json:"api"`
	MCP      MCPSettings     `json:"mcp"`
	Storage  StorageSettings `json:"storage"`
	Overlay  OverlaySettings `json:"overlay"`
	AI       AISettings      `json:"ai"`
	// Assistant – trợ lý trong app (bước 74, assistant.go). Riêng từng máy.
	Assistant AssistantSettings `json:"assistant"`
	// Voice – ra lệnh bằng giọng nói (bước 75, voice.go). Riêng từng máy: micro và phím mỗi máy một khác.
	Voice VoiceSettings `json:"voice"`
	// MCPServers – MCP server ngoài app nối tới (bước 55, mcpservers.go)
	MCPServers []MCPServer `json:"mcpServers,omitempty"`
	// Sync – đồng bộ cloud (bước 54): phạm vi, lịch, tên máy. Riêng từng máy (không mang đi).
	Sync SyncSettings `json:"sync"`
	// Web – trình duyệt cho node web (bước 62, websettings.go). Riêng từng máy.
	Web WebSettings `json:"web"`
	// AIPolicy – app / trang AI không được đụng, việc phải hỏi (70, aipolicy.go). Riêng từng máy.
	AIPolicy policy.Rules `json:"aiPolicy"`
}

// MCPSettings – cho AI kết nối qua MCP (bước 31): bật mặc định; route /mcp chạy trên cùng cổng API local.
// Công tắc AI 5 mức (31b, 73): Enabled = false → Tắt; còn lại theo Run: edit (chỉ soạn) | guide (chỉ chỗ) | ask (chạy, hỏi trước – mặc định) | auto (tự chạy).
type MCPSettings struct {
	Enabled        bool                `json:"enabled"`
	Run            string              `json:"run,omitempty"`            // "" = ask
	MaxMinutes     int                 `json:"maxMinutes,omitempty"`     // trần thời gian mỗi lượt AI chạy; 0 = AIMaxMinutes
	OffTools       []string            `json:"offTools,omitempty"`       // tool tắt mặc định cho mọi AI (31b2)
	Clients        map[string][]string `json:"clients,omitempty"`        // tên loại AI → danh sách tool tắt riêng (thay hẳn mặc định)
	HideCaptureDot bool                `json:"hideCaptureDot,omitempty"` // true = không hiện chấm đỏ trên thanh mini khi AI chụp / đọc màn hình (31c)
	TouchResumeS   int                 `json:"touchResumeS,omitempty"`   // đụng chuột lúc AI chạy: chuột đứng yên bao giây thì tự chạy tiếp; 0 = TouchResumeDefault, < 0 = tắt (chờ bấm Tiếp tục)
	IgnoreKeys     bool                `json:"ignoreKeys,omitempty"`     // true = người dùng bấm phím giữa lượt AI không tính là chạm máy (67; Esc vẫn dừng)
	TrialDays      int                 `json:"trialDays,omitempty"`      // kịch bản AI thử (61 M5) không mở bao ngày thì vào Thùng rác; 0 = TrialDaysDefault, < 0 = không dọn
	RecordVideo    bool                `json:"recordVideo,omitempty"`    // quay lại màn hình lúc AI thao tác (76 C7, chỉ macOS); giữ trên máy 7 ngày
	NoImages       bool                `json:"noImages,omitempty"`       // true = không gửi ảnh cho AI (client không xem ảnh – bỏ ảnh ở screenshot, ảnh lỗi…; 56 C3)
}

// Mức chạy của AI (MCPSettings.Run).
const (
	AIRunEdit  = "edit"
	AIRunGuide = "guide" // chỉ khoanh chỗ cho người dùng tự bấm (73) – không hỏi trước vì không đụng gì
	AIRunAsk   = "ask"
	AIRunAuto  = "auto"
)

// AIMaxMinutes – trần mặc định mỗi lượt AI chạy.
const AIMaxMinutes = 300 // 5 giờ

// RunMode – mức chạy đã chuẩn hoá ("" / lạ → ask).
func (m MCPSettings) RunMode() string {
	if m.Run == AIRunEdit || m.Run == AIRunGuide || m.Run == AIRunAuto {
		return m.Run
	}
	return AIRunAsk
}

// Limit – trần phút mỗi lượt AI chạy.
func (m MCPSettings) Limit() int {
	if m.MaxMinutes > 0 {
		return m.MaxMinutes
	}
	return AIMaxMinutes
}

// TouchResumeDefault – giây chuột đứng yên để lượt AI tự chạy tiếp sau khi người dùng đụng chuột (57 B4).
const TouchResumeDefault = 5

// TouchResume – chờ chuột đứng yên bao lâu thì tự chạy tiếp; 0 = tắt.
func (m MCPSettings) TouchResume() time.Duration {
	switch {
	case m.TouchResumeS < 0:
		return 0
	case m.TouchResumeS == 0:
		return TouchResumeDefault * time.Second
	}
	return time.Duration(m.TouchResumeS) * time.Second
}

// SetMCP lưu cài đặt MCP.
func SetMCP(m MCPSettings) error {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	dir, err := ConfigDir()
	if err != nil {
		return err
	}
	s := loadSettings(dir)
	s.MCP = m
	return saveSettings(dir, s)
}

// APISettings – API local cho chương trình khác (bước 22): tắt mặc định; kênh cho CLI luôn bật (api.json).
type APISettings struct {
	Enabled bool   `json:"enabled"`
	Port    int    `json:"port"`
	Token   string `json:"token,omitempty"`
}

// DefaultAPIPort – cổng mặc định của API cho chương trình khác.
const DefaultAPIPort = 47800

// SetAPI lưu cài đặt API; token trống thì tạo mới. Trả cài đặt đã lưu.
func SetAPI(a APISettings) (APISettings, error) {
	if a.Port <= 0 || a.Port > 65535 {
		a.Port = DefaultAPIPort
	}
	if a.Token == "" {
		a.Token = NewToken()
	}
	settingsMu.Lock()
	defer settingsMu.Unlock()
	dir, err := ConfigDir()
	if err != nil {
		return a, err
	}
	s := loadSettings(dir)
	s.API = a
	return a, saveSettings(dir, s)
}

func defaultSettings() Settings {
	return Settings{Theme: ThemeSystem, Language: "system", API: APISettings{Port: DefaultAPIPort}, MCP: MCPSettings{Enabled: true}}
}

const settingsFile = "settings.json"

// ConfigDir: thư mục cấu hình của app, tạo nếu chưa có.
// BrowserProfile – profile riêng của Chrome của app (node web, bước 25d): người dùng đăng nhập trang một lần, profile nhớ.
func BrowserProfile() (string, error) {
	base, err := ConfigDir()
	return filepath.Join(base, "browser-profile"), err
}

func ConfigDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "ghosthand")
	return dir, os.MkdirAll(dir, 0o755)
}

// loadSettings đọc cấu hình trong dir; chưa có file hoặc giá trị lạ → mặc định (không báo lỗi để app vẫn mở được).
func loadSettings(dir string) Settings {
	s := defaultSettings()
	b, err := os.ReadFile(filepath.Join(dir, settingsFile))
	if err != nil {
		return s
	}
	if json.Unmarshal(b, &s) != nil || !validTheme(s.Theme) {
		s.Theme = ThemeSystem
	}
	if !validLanguage(s.Language) {
		s.Language = "system"
	}
	return s
}

func saveSettings(dir string, s Settings) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(filepath.Join(dir, settingsFile), b)
}

// WriteFileAtomic ghi file tạm cạnh file đích rồi đổi tên – tắt app giữa chừng không làm hỏng file cũ.
func WriteFileAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func validLanguage(l string) bool { return l == "vi" || l == "en" || l == "system" }

func validTheme(t string) bool { return t == ThemeLight || t == ThemeDark || t == ThemeSystem }

// CurrentSettings trả cấu hình đã lưu (mặc định nếu chưa có / không đọc được thư mục cấu hình).
func CurrentSettings() Settings {
	dir, err := ConfigDir()
	if err != nil {
		return defaultSettings()
	}
	return loadSettings(dir)
}

// SetTheme lưu theme: light | dark | system.
func SetTheme(theme string) error {
	if !validTheme(theme) {
		return fmt.Errorf("theme không hợp lệ: %q", theme)
	}
	settingsMu.Lock()
	defer settingsMu.Unlock()
	dir, err := ConfigDir()
	if err != nil {
		return fmt.Errorf("không mở được thư mục cấu hình: %w", err)
	}
	s := loadSettings(dir)
	s.Theme = theme
	if err := saveSettings(dir, s); err != nil {
		return fmt.Errorf("không lưu được cấu hình: %w", err)
	}
	return nil
}

// SetLanguage lưu ngôn ngữ giao diện: vi | en | system.
func SetLanguage(lang string) error {
	if !validLanguage(lang) {
		return fmt.Errorf("ngôn ngữ không hợp lệ: %q", lang)
	}
	settingsMu.Lock()
	defer settingsMu.Unlock()
	dir, err := ConfigDir()
	if err != nil {
		return fmt.Errorf("không mở được thư mục cấu hình: %w", err)
	}
	s := loadSettings(dir)
	s.Language = lang
	if err := saveSettings(dir, s); err != nil {
		return fmt.Errorf("không lưu được cấu hình: %w", err)
	}
	return nil
}

// OffToolsFor – tool tắt cho loại AI client: ghi đè riêng nếu có, không thì mặc định chung.
func (m MCPSettings) OffToolsFor(client string) []string {
	if off, ok := m.Clients[client]; ok && client != "" {
		return off
	}
	return m.OffTools
}

// ToolAllowed – loại AI client được gọi tool này không.
func (m MCPSettings) ToolAllowed(client, tool string) bool {
	return !slices.Contains(m.OffToolsFor(client), tool)
}
