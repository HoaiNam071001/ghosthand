package applog

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Giá trị trong kho bí mật không đọc ở đây (macOS sẽ hỏi mật khẩu Keychain mỗi lần ghi nhật ký): lời lỗi đã được engine che,
// và gói lỗi che thêm lần nữa bằng giá trị thật lúc xuất (store/runbundle.go).
var hidePatterns = []struct {
	re *regexp.Regexp
	to string
}{
	{regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=\-]{6,}`), "$1 •••"},
	{regexp.MustCompile(`\b(?:sk|pk|rk)[-_][A-Za-z0-9_\-]{12,}|\bgh[pousr]_[A-Za-z0-9]{20,}|\bgithub_pat_\w{20,}|\bxox[a-z]-[A-Za-z0-9\-]{10,}|\bAIza[\w\-]{30,}|\bAKIA[A-Z0-9]{16}\b|\beyJ[\w\-]{10,}\.[\w\-]+\.[\w\-]*`), "•••"},
	// key=…, "password": "…", token: … – che tới hết giá trị
	{regexp.MustCompile(`(?i)((?:api[_\-]?key|access[_\-]?token|refresh[_\-]?token|token|secret|password|passwd|mat[_\-]?khau|mật khẩu|authorization)["']?\s*[=:]\s*)("[^"]*"|'[^']*'|[^\s&,;"'•]+)`), "$1•••"},
	{regexp.MustCompile(`(://)[^/\s:@]+:[^/\s@]+@`), "$1•••@"}, // http://tên:mật-khẩu@máy
}

var home, _ = os.UserHomeDir()

// Redact che khoá, mật khẩu và thư mục nhà (có tên người dùng) trong một dòng nhật ký.
func Redact(s string) string { return redact(s, home) }

func redact(s, home string) string {
	for _, p := range hidePatterns {
		s = p.re.ReplaceAllString(s, p.to)
	}
	if len(home) > 3 { // không phải "/" hay "C:\"
		s = strings.ReplaceAll(s, home, "~")
		s = strings.ReplaceAll(s, strings.ReplaceAll(home, `\`, `\\`), "~") // đường dẫn Windows nằm trong JSON / %q
		s = strings.ReplaceAll(s, filepath.ToSlash(home), "~")
	}
	return s
}
