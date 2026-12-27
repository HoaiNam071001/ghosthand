package engine

import (
	"context"
	"image"
	"reflect"
	"strings"
	"testing"

	"ghosthand/internal/model"
	"ghosthand/internal/model/modeltest"
	"ghosthand/internal/script"
	"ghosthand/internal/script/scripttest"
	"ghosthand/internal/vision"
)

// Chạy khô có nhìn màn hình: tìm thật chỗ từng node nhắm, node sau dùng được chỗ node trước thấy, không cần chuột (in = nil).
func TestSimulateLook(t *testing.T) {
	sc := scripttest.Linear(model.Script{Loops: 1, Steps: []model.Step{
		modeltest.Step(model.StepWaitImage, func(s *model.Step) { s.FindBy, s.FindText = model.FindByText, "Gửi" }),
		modeltest.Step(model.StepClickImage, nil),
		modeltest.Step(model.StepText, func(s *model.Step) { s.Text = "{{n1.output.x}}" }),
		modeltest.Step(model.StepClick, func(s *model.Step) { s.Points = []model.Point{{X: 5, Y: 6}} }),
		modeltest.Step(model.StepClickImage, func(s *model.Step) {
			s.ImageSource, s.FindBy, s.FindText = model.ImageFromSearch, model.FindByText, "Xong"
		}),
		modeltest.Step(model.StepClickImage, func(s *model.Step) {
			s.ImageSource, s.FindBy, s.FindText = model.ImageFromSearch, model.FindByAI, "nút xanh"
		}),
		modeltest.Step(model.StepClick, func(s *model.Step) {
			s.Points, s.CoordSpace, s.WinApp = []model.Point{{X: 1, Y: 1}}, script.CoordWindow, "Notes"
		}),
	}})
	sc.Steps[1].ImageFrom = sc.Steps[0].ID
	var got []SimTarget
	e := New(nil, sc, Options{Screen: model.Rect{W: 400, H: 300}, Simulate: &Simulate{OnTarget: func(t SimTarget) { got = append(got, t) }}})
	e.scr = &fakeScreen{frames: []image.Image{image.NewRGBA(image.Rect(0, 0, 400, 300))}}
	e.ocr = &fakeOCR{reads: [][]vision.TextLine{{line("Gửi", 100, 50, 60, 20)}}}
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"", "", "", "chưa thấy", "bằng AI", "cửa sổ"} {
		if want == "" != (got[i].Missing == "") || !strings.Contains(got[i].Missing, want) {
			t.Errorf("%d: %+v, muốn lý do %q", i, got[i], want)
		}
		got[i].Missing = ""
	}
	seen := model.Rect{X: 100, Y: 50, W: 60, H: 20}
	want := []SimTarget{{Ref: "n1", Box: seen}, {Ref: "n2", Press: true, Box: seen}, {Ref: "n4", Press: true, Box: model.Rect{X: 5, Y: 6}}}
	if !reflect.DeepEqual(got[:3], want) {
		t.Errorf("chỗ: %+v, muốn %+v", got[:3], want)
	}
}
