package script_test

import (
	"strings"
	"testing"

	"ghosthand/internal/model"
	"ghosthand/internal/model/modeltest"
	"ghosthand/internal/script"
	"ghosthand/internal/script/scripttest"
)

func TestValidateGuide(t *testing.T) {
	ok := func(s *model.Step) { s.Message, s.FindText = "Bấm đây", "CC" }
	for want, mod := range map[string]func(*model.Step){
		"":                      func(*model.Step) {},
		"chưa nhập lời":         func(s *model.Step) { s.Message = " " },
		"không đưa bí mật":      func(s *model.Step) { s.Message = "{{secret.a}}" },
		"chưa nhập chữ cần chờ": func(s *model.Step) { s.GuideUntil = model.GuideText },
		"cần 1 điểm":            func(s *model.Step) { s.ImageSource = model.ImageFromPoint },
		"chưa nhập chữ cần tìm": func(s *model.Step) { s.FindText = "" },
	} {
		s := modeltest.Step(model.StepGuide, func(s *model.Step) { ok(s); mod(s) })
		err := script.ValidateScript(scripttest.Linear(model.Script{Loops: 1, Steps: []model.Step{s}}), model.Rect{})
		if (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("muốn lỗi chứa %q, nhận %v", want, err)
		}
	}
}
