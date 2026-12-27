package engine

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"testing"

	"ghosthand/internal/device/devicetest"
	"ghosthand/internal/model"
	"ghosthand/internal/model/modeltest"
	"ghosthand/internal/vision"
)

// paintScreen – màn hình một màu, đổi được giữa hai lần chụp.
type paintScreen struct {
	fakeScreen
	c     color.Color
	shots int
}

func (p *paintScreen) Capture(r model.Rect) (image.Image, error) {
	p.shots++
	img := image.NewRGBA(image.Rect(0, 0, r.W, r.H))
	draw.Draw(img, img.Bounds(), image.NewUniform(p.c), image.Point{}, draw.Src)
	return img, nil
}

func TestSightText(t *testing.T) {
	scr := &paintScreen{c: color.White}
	ocr := &fakeOCR{reads: [][]vision.TextLine{{line("Đang tải", 0, 0, 90, 20)}, {line("Có đơn mới", 0, 0, 90, 20)}}}
	e := New(nil, model.Script{}, Options{Screen: fxScreen, Displays: []model.Rect{fxScreen}})
	e.scr, e.ocr = scr, ocr
	s, err := model.Watch{Kind: model.WatchText, Text: "don moi"}.Step(nil)
	if err != nil {
		t.Fatal(err)
	}
	w := e.NewSight(s)
	look := func(want bool, reads int) {
		t.Helper()
		if ok, err := w.Look(); err != nil || ok != want || ocr.n != reads {
			t.Fatalf("thấy %v (%v), đọc chữ %d lần; cần %v, %d", ok, err, ocr.n, want, reads)
		}
	}
	look(false, 1)
	look(false, 1) // màn hình y hệt: không đọc lại
	scr.c = color.RGBA{250, 250, 250, 255}
	look(true, 2)
	look(true, 2)
	if scr.shots != 4 {
		t.Errorf("chụp %d lần cho 4 lần nhìn", scr.shots)
	}
	scr.c = color.Black
	if _, err := w.Look(); !errors.Is(err, ErrDark) {
		t.Errorf("màn hình tắt: %v", err)
	}
}

func TestSightWindow(t *testing.T) {
	wins := &devicetest.FakeWindows{Wins: []model.WindowInfo{{ID: 1, Title: "Hộp thư", App: "Mail"}}}
	e := New(nil, model.Script{}, Options{})
	e.wins = wins
	s, _ := model.Watch{Kind: model.WatchWindow, Text: "cuộc gọi"}.Step(nil)
	w := e.NewSight(s)
	if ok, err := w.Look(); ok || err != nil {
		t.Fatal(ok, err)
	}
	wins.Wins = append(wins.Wins, model.WindowInfo{ID: 2, Title: "Cuộc gọi đến – Lan", App: "Zalo"})
	if ok, err := w.Look(); !ok || err != nil {
		t.Fatal(ok, err)
	}
}

func TestWatchStep(t *testing.T) {
	wait := modeltest.Step(model.StepWaitImage, func(s *model.Step) { s.ID, s.Ref = "a", "n1" })
	ai := modeltest.Step(model.StepWaitImage, func(s *model.Step) { s.ID, s.FindBy = "b", model.FindByAI })
	steps := []model.Step{wait, ai}
	if s, err := (model.Watch{Kind: model.WatchNode, StepID: "a"}).Step(steps); err != nil || s.ID != "a" {
		t.Errorf("%v %v", s.ID, err)
	}
	for _, id := range []string{"b", "mat"} { // AI vision tốn tiền mỗi lần nhìn; node đã xoá
		if _, err := (model.Watch{Kind: model.WatchNode, StepID: id}).Step(steps); err == nil {
			t.Errorf("%s phải lỗi", id)
		}
	}
}
