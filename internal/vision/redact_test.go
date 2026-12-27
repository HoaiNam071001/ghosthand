package vision

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"ghosthand/internal/model"
)

func TestRedact(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 200, 100)) // vùng 100×50 ở (10, 20), Retina ×2
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	area := model.Rect{X: 10, Y: 20, W: 100, H: 50}
	out, hit := Redact(img, area, []model.Rect{{X: 30, Y: 30, W: 20, H: 10}, {X: 500, Y: 500, W: 5, H: 5}})
	if !hit {
		t.Fatal("khung nằm trong ảnh mà báo không")
	}
	is := func(m image.Image, x, y int, want color.Color) bool {
		r, g, b, _ := m.At(x, y).RGBA()
		wr, wg, wb, _ := want.RGBA()
		return r == wr && g == wg && b == wb
	}
	if !is(out, 41, 21, color.Black) || !is(out, 79, 39, color.Black) || !is(out, 38, 21, color.White) || !is(out, 84, 21, color.White) {
		t.Error("tô sai chỗ")
	}
	if !is(img, 41, 21, color.White) {
		t.Error("ảnh gốc bị sửa")
	}
	if same, hit := Redact(img, area, []model.Rect{{X: 500, Y: 500, W: 5, H: 5}}); hit || same != image.Image(img) {
		t.Error("khung ngoài ảnh phải trả nguyên ảnh")
	}
}
