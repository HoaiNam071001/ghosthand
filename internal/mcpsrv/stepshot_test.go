package mcpsrv

import (
	"strings"
	"testing"

	"ghosthand/internal/model"
)

func TestPickShot(t *testing.T) {
	displays := []Display{{Rect: model.Rect{W: 1920, H: 1080}, Main: true}, {Rect: model.Rect{X: 1920, W: 1600, H: 900}}}
	all0, all1 := displays[0].Rect, displays[1].Rect
	front := func(r model.Rect) []model.WindowInfo {
		return []model.WindowInfo{{App: "khác", Box: model.Rect{W: 1900, H: 1000}}, {App: "Notes", Box: r, Front: true}}
	}
	at := func(x, y int, by ...string) []model.StepResult {
		return []model.StepResult{{Output: map[string]any{"x": x, "y": y}, Effect: &model.Effect{By: by}}}
	}
	notes := front(model.Rect{X: 100, Y: 100, W: 800, H: 600})
	crop := model.Rect{X: 76, Y: 76, W: 848, H: 648}
	cases := []struct {
		name string
		wins []model.WindowInfo
		res  []model.StepResult
		want model.Rect
	}{
		{"bấm trong cửa sổ trước", notes, at(200, 200, "pixels"), crop},
		{"gõ phím: không có toạ độ", notes, []model.StepResult{{Output: map[string]any{}}}, crop},
		{"vừa mở cửa sổ mới", notes, at(200, 200, "pixels", "window"), all0},
		{"bấm ngoài cửa sổ trước", notes, at(1500, 900), all0},
		{"cửa sổ gần kín màn", front(model.Rect{W: 1900, H: 1000}), at(5, 5), all0},
		{"hộp nhỏ", front(model.Rect{X: 100, Y: 100, W: 300, H: 150}), at(150, 150), all0},
		{"không đọc được cửa sổ, bấm ở màn phụ", nil, at(2000, 10), all1},
		{"gõ ở cửa sổ trên màn phụ, sát mép", front(model.Rect{X: 1920, Y: 0, W: 700, H: 500}), nil, model.Rect{X: 1920, W: 724, H: 524}},
	}
	for _, c := range cases {
		got, what := pickShot(displays, c.wins, c.res)
		if got != c.want || strings.Contains(what, "cả màn hình thì") != (got != all0 && got != all1) {
			t.Errorf("%s: %+v %q, muốn %+v", c.name, got, what, c.want)
		}
	}
	if got, _ := pickShot(nil, nil, nil); got.W != 0 {
		t.Errorf("không có màn hình: %+v", got)
	}
}
