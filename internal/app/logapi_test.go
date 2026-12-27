package app

import (
	"bytes"
	"errors"
	"log"
	"strings"
	"testing"

	"ghosthand/internal/session"
)

// Nhật ký chỉ có id, nguồn, kết quả, mã lỗi – không tên kịch bản, không lời lỗi (có thể chứa chữ trên màn hình).
func TestLogRun(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(old) })
	logRun(session.Status{RunID: "r1", Source: session.SourceAI, State: session.StateFail, Script: "Lương tháng 12", Error: "không thấy chữ Nguyễn Văn A", DurationMs: 1500}, errors.New("không thấy chữ Nguyễn Văn A"))
	s := buf.String()
	if !strings.Contains(s, "lượt r1") || !strings.Contains(s, "1.5s") || strings.Contains(s, "Lương") || strings.Contains(s, "Nguyễn") {
		t.Errorf("%q", s)
	}
}
