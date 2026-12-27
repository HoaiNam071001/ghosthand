package script

import (
	"strings"
	"testing"

	"ghosthand/internal/model"
	"ghosthand/internal/model/modeltest"
)

// coordSpace window (66 C4): phải chọn cửa sổ; điểm không kiểm theo vùng (khung cửa sổ chỉ biết lúc chạy); giá trị lạ là lỗi.
func TestValidateCoordSpaceWindow(t *testing.T) {
	screen := model.Rect{W: 1000, H: 800}
	check := func(mod func(*model.Step)) error {
		s := modeltest.Step(model.StepClick, func(s *model.Step) {
			s.ID, s.Ref = "s1", "n1"
			s.CoordSpace, s.WinApp, s.Points = CoordWindow, "Safari", []model.Point{{X: 1500, Y: 20}}
			mod(s)
		})
		return ValidateScript(model.Script{Loops: 1, Start: s.ID, Steps: []model.Step{s}}, screen)
	}
	if err := check(func(*model.Step) {}); err != nil {
		t.Error(err)
	}
	for want, mod := range map[string]func(*model.Step){
		"chưa chọn cửa sổ":       func(s *model.Step) { s.WinApp = "" },
		"cách so tên":            func(s *model.Step) { s.WinMatch = "x" },
		"hệ toạ độ không hợp lệ": func(s *model.Step) { s.CoordSpace = "cửa sổ" },
	} {
		if err := check(mod); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("cần lỗi %q: %v", want, err)
		}
	}
	s := model.Step{Type: model.StepClick, CoordSpace: CoordWindow, WinApp: "{{app}}"}
	found := false
	for _, f := range VarFields(&s) {
		found = found || f.Name == "winApp"
	}
	if !found {
		t.Error("winApp phải thay được biến")
	}
}
