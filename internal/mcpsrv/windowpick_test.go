package mcpsrv

import (
	"strings"
	"testing"

	"ghosthand/internal/model"
)

// manyWindows – backend giả có nhiều cửa sổ dễ nhầm tên.
type manyWindows struct{ Backend }

func (manyWindows) Windows() ([]model.WindowInfo, error) {
	return []model.WindowInfo{
		{ID: 1, App: "Chrome", Title: "Hộp thư", Box: model.Rect{X: 1, W: 10, H: 10}},
		{ID: 2, App: "Chrome", Title: "Lịch", Box: model.Rect{X: 2, W: 10, H: 10}},
		{ID: 3, App: "Mail", Title: "Hộp thư đến", Box: model.Rect{X: 3, W: 10, H: 10}},
	}, nil
}

// Tên khớp nhiều cửa sổ thì hỏi lại, không lấy đại cái trên cùng (69 C7).
func TestWindowNameAmbiguous(t *testing.T) {
	s := &Server{back: manyWindows{}}
	if _, err := s.area(areaIn{Window: "chrome"}); err == nil || !strings.Contains(err.Error(), "#1") || !strings.Contains(err.Error(), "#2") {
		t.Errorf("phải liệt kê hai cửa sổ: %v", err)
	}
	for q, x := range map[string]int{"#2": 2, "lịch": 2, "hộp thư": 1} {
		if r, err := s.area(areaIn{Window: q}); err != nil || r.X != x {
			t.Errorf("%q: %+v %v", q, r, err)
		}
	}
	if app, err := s.appFor("chrome", ""); app != "Chrome" || err != nil { // hai cửa sổ cùng app: vẫn là app đó
		t.Errorf("%q %v", app, err)
	}
	if _, err := s.appFor("hộp", ""); err == nil {
		t.Error("hai app khác nhau cùng khớp phải hỏi lại")
	}
}
