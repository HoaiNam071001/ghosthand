package engine

import (
	"image"
	"image/draw"

	"ghosthand/internal/device"
	"ghosthand/internal/model"
)

// Ảnh nhỏ quanh chỗ AI bấm, trước và sau (76 C6) – cho dòng thời gian. Lấy từ hai lần chụp mà effect.go vốn đã làm, không chụp
// thêm. Chỉ node chuột: ảnh sau khi gõ sẽ lộ chữ vừa gõ. Đứng ở ô mật khẩu thì không lấy; app bị ẩn đã được che ở e.scr.

const clipW, clipH = 320, 200

// PressClip – At là chỗ bấm trong khung ảnh, theo điểm màn hình (khung Size).
type PressClip struct {
	Before, After image.Image // After nil: node lỗi / không kịp xem lại
	At            model.Point
	Size          model.Rect // chỉ dùng W, H
}

// PressClip – ảnh của node vừa chạy xong (gọi trong OnNode); nil = không có.
func (e *Engine) PressClip() *PressClip { return e.fx.clip }

func (e *Engine) clipBefore(img image.Image, b *effectShot) {
	if !e.pressClips || !mouseSteps[e.fx.step.Type] || b.entry.State == device.EntryProtected {
		return
	}
	area := clipRect(e.around(e.last, clipW, clipH), b.on)
	if area.W == 0 {
		return
	}
	b.clipArea = area
	e.fx.clip = &PressClip{Before: cropOf(img, b.on, area), At: model.Point{X: e.last.X - area.X, Y: e.last.Y - area.Y}, Size: model.Rect{W: area.W, H: area.H}}
}

func (e *Engine) clipAfter(img image.Image, b *effectShot, now device.Entry) {
	if e.fx.clip == nil || img == nil {
		return
	}
	if now.State == device.EntryProtected { // bấm vào ô mật khẩu: ảnh có thể thấy ô đó
		e.fx.clip = nil
		return
	}
	e.fx.clip.After = cropOf(img, b.on, b.clipArea)
}

// cropOf chép phần area của ảnh img chụp màn on – chép hẳn để không giữ cả ảnh màn hình trong bộ nhớ.
func cropOf(img image.Image, on, area model.Rect) image.Image {
	r := pixelsOf(img, on, area)
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(out, out.Rect, img, r.Min, draw.Src)
	return out
}
