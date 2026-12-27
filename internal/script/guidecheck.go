package script

import (
	"strings"

	"ghosthand/internal/model"
)

// validateGuide – node Chỉ chỗ đủ dữ liệu để chạy; chỗ lấy từ node khác thì validateFlow kiểm.
func validateGuide(i int, s model.Step) *model.ScriptError {
	if strings.TrimSpace(s.Message) == "" {
		return stepErr(i, s, "message", "chưa nhập lời chỉ dẫn")
	}
	if strings.Contains(s.Message, "{{secret.") { // lời hiện to trên màn hình
		return stepErr(i, s, "message", "không đưa bí mật ({{secret.…}}) vào lời chỉ dẫn")
	}
	if s.GuideUntil == model.GuideText && strings.TrimSpace(s.GuideText) == "" {
		return stepErr(i, s, "guideText", "chưa nhập chữ cần chờ hiện ra")
	}
	if s.ImageSource == model.ImageFromSearch || s.ImageSource == "" {
		if err := checkImageStep(i, s); err != nil {
			if se, ok := err.(*model.ScriptError); ok {
				return se
			}
			return stepErr(i, s, "findBy", "%v", err)
		}
	}
	return nil
}
