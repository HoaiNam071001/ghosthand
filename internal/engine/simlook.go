package engine

import (
	"fmt"

	"ghosthand/internal/model"
	"ghosthand/internal/policy"
	"ghosthand/internal/script"
)

// Chạy khô có nhìn màn hình (Simulate.OnTarget, 70 C6): node vẫn không chạy, nhưng chỗ nó sẽ tìm / sẽ bấm được tìm thật một lần trên
// màn hình lúc này. Chỉ đúng với những gì đang hiện: chỗ sẽ xuất hiện sau một cú bấm thì chưa thấy.

// SimTarget – chỗ một node nhắm tới.
type SimTarget struct {
	Ref     string
	Press   bool // node sẽ đưa chuột tới đó
	Box     model.Rect
	Missing string // lý do chưa biết chỗ ("" = biết)
}

// look tìm chỗ node s nhắm tới, báo OnTarget; thấy thì ghi vào out như lúc chạy thật để node sau dùng chỗ đó.
func (e *Engine) look(s model.Step, out map[string]any) {
	t := SimTarget{Ref: s.Ref, Press: policy.OnPointer(s.Type) || s.Type == model.StepGuide}
	box, aims, err := e.lookAt(s)
	switch {
	case !aims:
		return
	case err != nil:
		t.Missing = err.Error()
	default:
		t.Box = box
		for k, v := range map[string]int{"x": box.X + box.W/2, "y": box.Y + box.H/2, "w": box.W, "h": box.H} {
			if _, given := out[k]; !given {
				out[k] = v
			}
		}
	}
	e.sim.OnTarget(t)
}

// lookAt – khung node s nhắm; aims = false: node không nhắm vào chỗ nào trên màn hình.
func (e *Engine) lookAt(s model.Step) (box model.Rect, aims bool, err error) {
	switch s.Type {
	case model.StepClick, model.StepDouble, model.StepHold, model.StepScroll, model.StepDrag, model.StepPath:
		if len(s.Points) == 0 {
			return box, false, nil
		}
		if s.CoordSpace == script.CoordWindow {
			return box, true, fmt.Errorf("toạ độ tính theo cửa sổ, chỉ biết lúc chạy")
		}
		p, err := e.pointAt(s, s.Points[0])
		return model.Rect{X: p.X, Y: p.Y}, true, err
	case model.StepWaitImage, model.StepClickImage, model.StepGuide:
	default:
		return box, false, nil
	}
	switch from := s.ImageSource; {
	case s.Type == model.StepGuide && from == model.ImageFromPoint:
		p, err := e.pointAt(s, s.Points[0])
		return model.Rect{X: p.X, Y: p.Y}, true, err
	case s.Type == model.StepClickImage && from != model.ImageFromSearch, s.Type == model.StepGuide && from == model.ImageFromNode:
		_, box, err := e.nodeBox(s.ImageFrom)
		return box, true, err
	case s.FindBy == model.FindByAI: // tốn tiền và gửi ảnh ra ngoài máy
		return box, true, fmt.Errorf("tìm bằng AI không thử lúc chạy khô")
	}
	r, err := e.FindOnce(s)
	if err == nil && !r.Found {
		err = fmt.Errorf("chưa thấy trên màn hình lúc này")
	}
	return model.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}, true, err
}
