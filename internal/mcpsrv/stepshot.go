package mcpsrv

import (
	"slices"

	"ghosthand/internal/model"
)

// Ảnh sau run_step (71 C6): chỉ gửi cửa sổ vừa thao tác khi chắc là đủ – nhỏ hơn thì AI tốn ít hơn và chữ đỡ bị thu nhỏ. Không chắc
// (cửa sổ mới hiện ra, chỗ bấm nằm ngoài cửa sổ trước) thì gửi cả màn hình: thiếu mất hộp thoại còn tệ hơn tốn ảnh.
const (
	winMargin   = 24  // menu xổ ra thường lấn khỏi mép cửa sổ một ít
	winMinW     = 320 // cửa sổ quá nhỏ: AI cần thấy xung quanh
	winMinH     = 200
	winMaxShare = 0.75 // chiếm quá nhiều màn hình thì cắt không lợi gì
)

// shotArea – vùng cần chụp sau các node vừa chạy + tên vùng cho AI.
func (s *Server) shotArea(res []model.StepResult) (model.Rect, string) {
	wins, _ := s.back.Windows() // không đọc được thì chụp cả màn
	return pickShot(s.back.Displays(), wins, res)
}

func pickShot(displays []Display, wins []model.WindowInfo, res []model.StepResult) (model.Rect, string) {
	var last model.StepResult
	if len(res) > 0 {
		last = res[len(res)-1]
	}
	x, okX := last.Output["x"].(int)
	y, okY := last.Output["y"].(int)
	at := okX && okY
	screen, front := model.Rect{}, model.Rect{}
	for _, w := range wins {
		if w.Front && !w.Minimized && w.Box.W >= winMinW && w.Box.H >= winMinH && (!at || inside(w.Box, x, y)) {
			front = w.Box
			break
		}
	}
	for _, d := range displays {
		switch {
		case at && inside(d.Rect, x, y), !at && front.W > 0 && inside(d.Rect, front.X+front.W/2, front.Y+front.H/2):
			screen = d.Rect
		case d.Main && screen.W == 0:
			screen = d.Rect
		}
	}
	const all = "cả màn hình"
	if front.W == 0 || last.Effect != nil && slices.Contains(last.Effect.By, "window") {
		return screen, all
	}
	crop := overlap(model.Rect{X: front.X - winMargin, Y: front.Y - winMargin, W: front.W + 2*winMargin, H: front.H + 2*winMargin}, screen)
	if crop.W <= 0 || crop.H <= 0 || float64(crop.W)*float64(crop.H) > winMaxShare*float64(screen.W)*float64(screen.H) {
		return screen, all
	}
	return crop, "chỉ cửa sổ vừa thao tác (cần cả màn hình thì gọi screenshot)"
}

func inside(r model.Rect, x, y int) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

func overlap(a, b model.Rect) model.Rect {
	x, y := max(a.X, b.X), max(a.Y, b.Y)
	return model.Rect{X: x, Y: y, W: min(a.X+a.W, b.X+b.W) - x, H: min(a.Y+a.H, b.Y+b.H) - y}
}

// stepShot – PNG vùng r; nil nếu không chụp được.
func (s *Server) stepShot(r model.Rect) []byte {
	if r.W <= 0 || r.H <= 0 {
		return nil
	}
	img, _, err := s.back.Capture(r)
	if err != nil {
		return nil
	}
	s.back.NoteCapture()
	if c, _ := pngContent(img); c != nil {
		return c.Data
	}
	return nil
}
