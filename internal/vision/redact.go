package vision

import (
	"image"
	"image/draw"

	"ghosthand/internal/model"
)

// Redact tô đen các khung boxes (toạ độ màn hình) trên ảnh img chụp vùng area; hit = có khung nào nằm trong ảnh. Không
// đụng ảnh gốc.
func Redact(img image.Image, area model.Rect, boxes []model.Rect) (out image.Image, hit bool) {
	k := ImageScale(img, area)
	b := img.Bounds()
	var dst *image.RGBA
	for _, r := range boxes {
		x, y := float64(r.X-area.X)*k, float64(r.Y-area.Y)*k
		px := image.Rect(b.Min.X+int(x), b.Min.Y+int(y), b.Min.X+int(x+float64(r.W)*k)+1, b.Min.Y+int(y+float64(r.H)*k)+1).Intersect(b)
		if px.Empty() {
			continue
		}
		if dst == nil {
			dst = image.NewRGBA(b)
			draw.Draw(dst, b, img, b.Min, draw.Src)
		}
		draw.Draw(dst, px, image.Black, image.Point{}, draw.Src)
	}
	if dst == nil {
		return img, false
	}
	return dst, true
}
