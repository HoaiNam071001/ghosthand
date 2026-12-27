package selfcheck

import (
	"context"
	"errors"
	"testing"

	"ghosthand/internal/doctor"
	"ghosthand/internal/model"
	scriptpkg "ghosthand/internal/script"
)

func TestRun(t *testing.T) {
	ok := model.StepResult{Status: model.StatusSuccess}
	bad := model.StepResult{Status: model.StatusFail, Error: &model.StepError{Message: "không thấy"}}
	const O, F, S = doctor.OK, doctor.Fail, doctor.Skip
	cases := []struct {
		name    string
		show    error
		results []model.StepResult
		pressed bool
		err     error
		want    [4]doctor.State
	}{
		{"trọn vẹn", nil, []model.StepResult{ok, ok, ok}, true, nil, [4]doctor.State{O, O, O, O}},
		{"không mở được cửa sổ", errors.New("x"), nil, false, nil, [4]doctor.State{F, S, S, S}},
		{"không nhìn thấy", nil, []model.StepResult{bad}, false, errors.New("x"), [4]doctor.State{O, F, S, S}},
		{"bấm mà nút không nhận", nil, []model.StepResult{ok, ok, bad}, false, errors.New("x"), [4]doctor.State{O, O, F, S}},
		{"bấm trúng, không đọc ra chữ mới", nil, []model.StepResult{ok, ok, bad}, true, errors.New("x"), [4]doctor.State{O, O, O, F}},
		{"bị dừng giữa chừng", nil, []model.StepResult{ok}, false, context.Canceled, [4]doctor.State{O, O, F, S}},
	}
	for _, c := range cases {
		closed := false
		got := Run(context.Background(), Stage{
			Show: func(_ context.Context, tg Target) (model.Rect, error) {
				if tg.X < 15 || tg.X >= 85 || tg.Y < 25 || tg.Y >= 80 {
					t.Errorf("nút ngoài cửa sổ: %+v", tg)
				}
				return model.Rect{X: 10, Y: 20, W: 800, H: 600}, c.show
			},
			Pressed: func() bool { return c.pressed },
			Play: func(_ context.Context, sc model.Script, on func(model.StepResult)) error {
				if err := scriptpkg.ValidateScript(sc, model.Rect{W: 1920, H: 1080}); err != nil {
					t.Errorf("kịch bản: %v", err)
				}
				for _, r := range c.results {
					on(r)
				}
				return c.err
			},
			Close: func() { closed = true },
		})
		for i, w := range c.want {
			if got[i].State != w {
				t.Errorf("%s: dòng %s là %s, cần %s", c.name, got[i].ID, got[i].State, w)
			}
		}
		if !closed {
			t.Errorf("%s: chưa đóng cửa sổ mẫu", c.name)
		}
	}
}
