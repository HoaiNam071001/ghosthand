package store

import "ghosthand/internal/policy"

// Chính sách AI (70, Cài đặt → AI → Giới hạn AI) ở Settings.AIPolicy. Riêng máy này: cloud bị chiếm không được nới quyền AI. Tool MCP không
// đọc / sửa được luật.

// SetAIPolicy lưu luật (bỏ mục trống / trùng); trang hoặc loại thao tác ghi sai là lỗi. AI đang chạy thì áp ngay từ thao tác kế.
func SetAIPolicy(r policy.Rules) (policy.Rules, error) {
	r, err := r.Clean()
	if err != nil {
		return r, err
	}
	settingsMu.Lock()
	defer settingsMu.Unlock()
	dir, err := ConfigDir()
	if err != nil {
		return r, err
	}
	s := loadSettings(dir)
	s.AIPolicy = r
	return r, saveSettings(dir, s)
}
