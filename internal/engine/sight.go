package engine

import (
	"errors"
	"image"

	"ghosthand/internal/aiview"
	"ghosthand/internal/device"
	"ghosthand/internal/model"
	"ghosthand/internal/vision"
)

// Canh màn hình (76 C11): nhìn đi nhìn lại một thứ, không bấm gì.

// ErrDark – ảnh chụp đen hoàn toàn (khoá máy, màn hình tắt): không biết thứ đó còn hay mất.
var ErrDark = errors.New("màn hình đang tắt hoặc bị khoá")

// Sight – thứ node s chờ, nhìn từng lần một.
type Sight struct {
	e    *Engine
	s    model.Step
	hash uint64 // ảnh lần trước: y hệt thì khỏi tìm lại
	seen bool
	have bool
}

// NewSight – e chỉ dùng cho việc canh này; s là node chờ ảnh / chữ / phần tử hoặc cửa sổ (model.Watchable), biến đã thay.
func (e *Engine) NewSight(s model.Step) *Sight { return &Sight{e: e, s: s} }

// Look – thứ đó có đang ở trên màn hình không. Lỗi = không biết.
func (w *Sight) Look() (bool, error) {
	if w.s.Type == model.StepWindow {
		_, ok, err := w.e.findWindow(w.s)
		return ok, err
	}
	if w.s.FindBy == model.FindByElement {
		res, err := w.e.findElementOnce(w.s)
		var hidden *aiview.HiddenErr
		if errors.Is(err, device.ErrNoWindow) || errors.Is(err, device.ErrAppNotFound) || errors.As(err, &hidden) { // app chưa mở, hoặc chính Ghosthand đang ở trước
			return false, nil
		}
		return res.Found, err
	}
	img, err := w.e.scr.Capture(w.e.searchArea(w.s))
	if err != nil {
		return false, err
	}
	if vision.AllBlack(img) {
		return false, ErrDark
	}
	h := vision.PixelHash(img)
	if w.have && h == w.hash {
		return w.seen, nil
	}
	real := w.e.scr
	w.e.scr = frozen{real, img}
	res, err := w.e.FindOnce(w.s)
	w.e.scr = real
	if err != nil {
		return false, err
	}
	w.hash, w.seen, w.have = h, res.Found, true
	return res.Found, nil
}

// frozen – màn hình đứng yên ở ảnh đã chụp: FindOnce tìm đúng ảnh vừa so, khỏi chụp lần hai.
type frozen struct {
	device.Screen
	img image.Image
}

func (s frozen) Capture(model.Rect) (image.Image, error) { return s.img, nil }
