// Package speech đổi tiếng nói thành chữ và đọc chữ thành tiếng (bước 75 C1, C6).
package speech

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// STT nhận một đoạn âm 16 kHz một kênh, trả chữ ("" = không nghe ra lời nào).
type STT interface {
	Transcribe(ctx context.Context, pcm []int16) (string, error)
}

// Speaker đọc một câu bằng giọng của hệ điều hành. Say chờ đọc xong; huỷ ctx là im ngay.
type Speaker interface {
	Say(ctx context.Context, text string) error
}

var (
	ErrUnsupported = errors.New("máy này chưa có bộ nhận giọng nói – chọn cách gọi qua API")
	ErrDenied      = errors.New("chưa được phép nhận giọng nói")
)

// noise – chữ whisper hay bịa ra khi chỉ có tiếng ồn: "[âm nhạc]", "(tiếng gõ phím)", "♪".
var noise = regexp.MustCompile(`\[[^\]]*\]|\([^)]*\)|[♪♫]`)

// Clean bỏ chú thích tiếng ồn và khoảng trắng thừa; không còn chữ nào thì "".
func Clean(s string) string {
	s = strings.Join(strings.Fields(noise.ReplaceAllString(s, " ")), " ")
	if !strings.ContainsFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
		return ""
	}
	return s
}

func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(norm.NFC.String(s)), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// IsStop – câu ngắn chỉ gồm lời bảo dừng. Câu dài có chữ "dừng" ở giữa thì không tính: có thể là tiếng nhạc hay người khác nói.
func IsStop(s string) bool {
	w := words(s)
	if len(w) == 0 || len(w) > 4 {
		return false
	}
	for i := 0; i < len(w); {
		switch {
		case i+1 < len(w) && w[i] == "dừng" && w[i+1] == "lại":
			i += 2
		case w[i] == "dừng" || w[i] == "thôi" || w[i] == "stop":
			i++
		default:
			return false
		}
	}
	return true
}

// IsWake – có tiếng gọi "Ghosthand" (bộ nhận hay tách đôi hoặc nghe lệch chữ đầu).
func IsWake(s string) bool {
	flat := strings.Join(words(s), "")
	for _, w := range []string{"ghosthand", "ghosthan", "gosthand", "goshand", "ghosthen"} {
		if strings.Contains(flat, w) {
			return true
		}
	}
	return false
}
