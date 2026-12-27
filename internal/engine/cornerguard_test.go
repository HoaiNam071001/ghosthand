package engine

import (
	"context"
	"testing"

	"ghosthand/internal/device/devicetest"
	"ghosthand/internal/model"
)

// Điểm ở góc dừng khẩn cấp: lượt AI bị từ chối trước khi chuột nhúc nhích; lượt người dùng vẫn bấm.
func TestAvoidCorners(t *testing.T) {
	screens := []model.Rect{{W: 1920, H: 1080}}
	pt := func(xy ...int) (out []model.Point) {
		for i := 0; i < len(xy); i += 2 {
			out = append(out, model.Point{X: xy[i], Y: xy[i+1]})
		}
		return out
	}
	cases := []struct {
		name  string
		step  model.Step
		avoid bool
		bad   bool
	}{
		{"click góc trên trái", model.Step{Type: "click", Points: pt(0, 0)}, true, true},
		{"click góc dưới phải", model.Step{Type: "click", Points: pt(1919, 1079)}, true, true},
		{"mép trên, không phải góc", model.Step{Type: "click", Points: pt(400, 0)}, true, false},
		{"cách góc đủ xa", model.Step{Type: "click", Points: pt(3, 3)}, true, false},
		{"kéo tới góc", model.Step{Type: "drag", Points: pt(300, 300, 0, 0)}, true, true},
		{"vẽ qua góc", model.Step{Type: "path", DragMs: 1, Points: pt(300, 300, 0, 0, 200, 200)}, true, true},
		{"người dùng chạy", model.Step{Type: "click", Points: pt(0, 0)}, false, false},
	}
	for _, c := range cases {
		in := &devicetest.FakeInput{}
		e := newEngine(in, model.Script{}, nil)
		e.screen, e.displays, e.avoidCorners = screens[0], screens, c.avoid
		c.step.Button = "left"
		_, err := e.runStep(context.Background(), c.step, 0)
		if (err != nil) != c.bad {
			t.Errorf("%s: lỗi %v", c.name, err)
		}
		if c.bad && (errCode(err) != model.ErrFailsafeZone || len(in.Lines()) != 0) {
			t.Errorf("%s: mã %q, thao tác %v – muốn failsafe_zone và chưa đụng chuột", c.name, errCode(err), in.Lines())
		}
	}
}
