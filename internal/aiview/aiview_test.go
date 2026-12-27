package aiview

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"testing"

	"ghosthand/internal/device/devicetest"
	"ghosthand/internal/element"
	"ghosthand/internal/model"
	"ghosthand/internal/policy"
)

type flat struct{}

func (flat) Capture(r model.Rect) (image.Image, error) {
	img := image.NewRGBA(image.Rect(0, 0, r.W, r.H))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	return img, nil
}
func (flat) Pixel(int, int) (color.RGBA, error) { return color.RGBA{255, 255, 255, 255}, nil }
func (flat) DPIScale(model.Rect) float64        { return 1 }

var (
	notes = model.WindowInfo{ID: 1, PID: 11, App: "Ghi chú", AppID: "com.apple.Notes", Title: "Lương", Box: model.Rect{X: 10, Y: 10, W: 40, H: 40}}
	front = model.WindowInfo{ID: 2, PID: 12, App: "Safari", AppID: "com.apple.Safari", Title: "Web", Box: model.Rect{X: 10, Y: 10, W: 20, H: 40}}
)

func fake(hide ...policy.App) (View, *[]int) {
	var skipped []int
	return View{Rules: func() policy.Rules { return policy.Rules{HideApps: hide} }, Screen: flat{},
		Windows: &devicetest.FakeWindows{Wins: []model.WindowInfo{front, notes}},
		Apps:    &devicetest.FakeApps{Apps: []model.AppInfo{{Name: "Ghi chú", ID: "com.apple.Notes", PID: 11}, {Name: "Safari", PID: 12}}},
		Elems:   &devicetest.FakeElements{Frames: [][]element.Node{{{Role: "button"}}}},
		Shot: func(r model.Rect, pids []int) (image.Image, error) {
			skipped = pids
			return flat{}.Capture(r)
		}}, &skipped
}

func black(img image.Image, x, y int) bool {
	r, g, b, _ := img.At(x, y).RGBA()
	return r+g+b == 0
}

func TestCaptureMasksOnlyVisiblePart(t *testing.T) {
	v, skipped := fake(policy.App{ID: "com.apple.Notes"})
	img, masked, err := v.Capture(model.Rect{W: 60, H: 60})
	if err != nil || !masked || len(*skipped) != 1 || (*skipped)[0] != 11 {
		t.Fatalf("%v %v %v", masked, *skipped, err)
	}
	for _, p := range []struct {
		x, y int
		want bool
	}{{40, 30, true}, {31, 11, true}, {20, 30, false}, {5, 5, false}, {55, 30, false}} { // (20, 30): Safari đè lên
		if black(img, p.x, p.y) != p.want {
			t.Errorf("(%d, %d) đen = %v", p.x, p.y, !p.want)
		}
	}
	if c, _ := v.AsScreen().Pixel(40, 30); c != (color.RGBA{A: 255}) {
		t.Errorf("Pixel lộ màu: %v", c)
	}
	if c, _ := v.AsScreen().Pixel(20, 30); c.R != 255 {
		t.Errorf("Pixel ngoài vùng che: %v", c)
	}
	open, _ := fake()
	if img, masked, _ := open.Capture(model.Rect{W: 60, H: 60}); masked || black(img, 40, 30) {
		t.Error("không ẩn app nào thì ảnh giữ nguyên")
	}
}

type broken struct{ *devicetest.FakeWindows }

func (broken) List() ([]model.WindowInfo, error) { return nil, errors.New("hỏng") }

func TestCaptureFailsClosed(t *testing.T) {
	v, _ := fake(policy.App{Name: "Ghi chú"})
	v.Windows = broken{&devicetest.FakeWindows{}}
	if img, _, err := v.Capture(model.Rect{W: 60, H: 60}); err == nil || img != nil {
		t.Error("không biết che chỗ nào thì không được chụp")
	}
}

func TestWindowsAndElements(t *testing.T) {
	v, _ := fake(policy.App{Name: "Ghi chú"})
	wins, _ := v.AsWindows().List()
	if wins[0].Title != "Web" || wins[1].Title != HiddenTitle || wins[1].App != "Ghi chú" {
		t.Errorf("%+v", wins)
	}
	els := v.AsElements()
	var hidden *HiddenErr
	for _, app := range []string{"Ghi chú", "com.apple.notes", "Lương"} {
		if _, err := els.Elements(app); !errors.As(err, &hidden) {
			t.Errorf("%q: %v", app, err)
		}
	}
	if err := els.Act("Ghi chú", 0, "press", ""); !errors.As(err, &hidden) {
		t.Errorf("%v", err)
	}
	if n, err := els.Elements(""); err != nil || len(n) != 1 { // Safari trên cùng
		t.Errorf("%v %v", n, err)
	}
}

func TestVisible(t *testing.T) {
	box := model.Rect{X: 0, Y: 0, W: 10, H: 10}
	area := func(rs []model.Rect) (n int) {
		for _, r := range rs {
			n += r.W * r.H
		}
		return n
	}
	for name, c := range map[string]struct {
		above []model.Rect
		want  int
	}{
		"không ai che":  {nil, 100},
		"che hết":       {[]model.Rect{{X: -1, Y: -1, W: 20, H: 20}}, 0},
		"giữa":          {[]model.Rect{{X: 4, Y: 4, W: 2, H: 2}}, 96},
		"hai cửa sổ":    {[]model.Rect{{W: 5, H: 10}, {X: 3, W: 4, H: 10}}, 30},
		"nằm ngoài":     {[]model.Rect{{X: 20, Y: 0, W: 5, H: 5}}, 100},
		"góc dưới phải": {[]model.Rect{{X: 8, Y: 8, W: 9, H: 9}}, 96},
	} {
		if got := area(visible(box, c.above)); got != c.want {
			t.Errorf("%s: %d, cần %d", name, got, c.want)
		}
	}
}

func TestHiddenPIDs(t *testing.T) {
	v, _ := fake(policy.App{ID: "com.apple.Notes"})
	if got, err := v.HiddenPIDs(); err != nil || len(got) != 1 || got[0] != 11 {
		t.Fatalf("%v %v", got, err)
	}
	v.Windows = broken{&devicetest.FakeWindows{}}
	if _, err := v.HiddenPIDs(); err == nil {
		t.Error("không đọc được cửa sổ thì phải báo để tô đen")
	}
	open, _ := fake()
	if got, _ := open.HiddenPIDs(); got != nil {
		t.Errorf("không ẩn app nào: %v", got)
	}
}
