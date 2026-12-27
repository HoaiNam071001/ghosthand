package model

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Canh màn hình (bước 76 C11): kích hoạt kịch bản khi một thứ hiện ra, thay cho giờ trong Schedule.

const (
	WatchText   = "text"   // chữ Text hiện trên màn hình chính
	WatchWindow = "window" // cửa sổ có tiêu đề chứa Text (của app App nếu có) mở ra
	WatchNode   = "node"   // thứ node StepID của kịch bản đang chờ: ảnh mẫu / chữ trong vùng / phần tử / cửa sổ

	minWatchRestS = 10
	defWatchRestS = 60
)

// Watch – canh thứ gì và làm gì khi thấy.
type Watch struct {
	Kind   string `json:"kind"`
	Text   string `json:"text"`
	App    string `json:"app"`
	StepID string `json:"stepId"`
	Run    bool   `json:"run"`   // chạy kịch bản; false = chỉ báo
	RestS  int    `json:"restS"` // nghỉ tối thiểu giữa hai lần kích hoạt, giây (0 = 60)
}

// Rest – khoảng nghỉ đã điền mặc định.
func (w Watch) Rest() time.Duration {
	if w.RestS == 0 {
		return defWatchRestS * time.Second
	}
	return time.Duration(w.RestS) * time.Second
}

func (w *Watch) Check() error {
	switch w.Kind {
	case WatchText:
		if len([]rune(strings.TrimSpace(w.Text))) < 2 {
			return errors.New("nhập chữ cần canh (ít nhất 2 ký tự)")
		}
	case WatchWindow:
		if strings.TrimSpace(w.Text) == "" && strings.TrimSpace(w.App) == "" {
			return errors.New("nhập tiêu đề cửa sổ hoặc tên app cần canh")
		}
	case WatchNode:
		if w.StepID == "" {
			return errors.New("chọn node chờ cần canh")
		}
	default:
		return fmt.Errorf("kiểu canh %q không hợp lệ", w.Kind)
	}
	if w.RestS != 0 && w.RestS < minWatchRestS {
		return fmt.Errorf("khoảng nghỉ ít nhất %d giây", minWatchRestS)
	}
	return nil
}

// Watchable – node chờ này canh được: tìm một thứ trên màn hình, không tốn tiền mỗi lần nhìn (AI vision).
func Watchable(s Step) bool {
	switch s.Type {
	case StepWaitImage:
		return s.FindBy != FindByAI
	case StepWindow:
		return s.WinOp == WinWaitOpen || s.WinOp == WinFocus
	}
	return false
}

// Step – node tương ứng để engine tìm; steps là các node của kịch bản.
func (w Watch) Step(steps []Step) (Step, error) {
	switch w.Kind {
	case WatchText:
		s, err := NewStep(StepWaitImage)
		s.FindBy, s.FindText, s.SearchArea = FindByText, strings.TrimSpace(w.Text), "screen"
		return s, err
	case WatchWindow:
		s, err := NewStep(StepWindow)
		s.WinOp, s.WinTitle, s.WinApp = WinWaitOpen, strings.TrimSpace(w.Text), strings.TrimSpace(w.App)
		return s, err
	}
	for _, s := range steps {
		if s.ID == w.StepID {
			if !Watchable(s) {
				return Step{}, fmt.Errorf("node %s không canh được – chọn node chờ ảnh / chữ / phần tử hoặc chờ cửa sổ", s.Ref)
			}
			return s, nil
		}
	}
	return Step{}, errors.New("node cần canh không còn trong kịch bản – chọn lại trong hộp Hẹn giờ")
}
