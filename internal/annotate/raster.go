package annotate

import (
	"image"
	"image/color"
	"math"
	"strconv"

	"ghosthand/internal/model"
)

// Điểm ảnh của một hình (nét, nền nhãn, nền số thứ tự), dùng chung cho mọi hệ điều hành; chữ do hệ điều hành vẽ lên trên (Texts) –
// có sẵn phông tiếng Việt.

var (
	stroke = color.NRGBA{0x25, 0x63, 0xEB, 0xFF} // accent đậm + viền trắng ngoài: thấy được trên cả nền sáng lẫn tối
	halo   = color.NRGBA{0xFF, 0xFF, 0xFF, 0xE6}
	pill   = color.NRGBA{0x0F, 0x17, 0x2A, 0xFF}
)

const (
	strokeW = 4.0
	haloW   = 2.0
)

// Text – một dòng chữ trắng canh giữa trong Box.
type Text struct {
	S    string
	Box  model.Rect
	Size int
}

// Texts – mọi dòng chữ của hình.
func (p Placed) Texts() []Text {
	var out []Text
	for i, l := range p.Lines {
		h := px(lineH, p.Scale)
		out = append(out, Text{S: l, Size: px(fontSize, p.Scale), Box: model.Rect{X: p.Label.X, Y: p.Label.Y + px(labelPadY, p.Scale) + i*h, W: p.Label.W, H: h}})
	}
	if p.Step > 0 {
		out = append(out, Text{S: strconv.Itoa(p.Step), Size: px(13, p.Scale), Box: p.Badge})
	}
	return out
}

// Bounds – khung chứa hết hình (kể cả viền trắng), cắt theo màn.
func (p Placed) Bounds() model.Rect {
	b := image.Rect(p.Figure.X, p.Figure.Y, p.Figure.X+p.Figure.W, p.Figure.Y+p.Figure.H)
	for _, r := range []model.Rect{p.Label, p.Badge} {
		b = b.Union(image.Rect(r.X, r.Y, r.X+r.W, r.Y+r.H))
	}
	m := px(int(haloW)+2, p.Scale)
	b = b.Inset(-m).Intersect(image.Rect(p.Screen.X, p.Screen.Y, p.Screen.X+p.Screen.W, p.Screen.Y+p.Screen.H))
	return model.Rect{X: b.Min.X, Y: b.Min.Y, W: b.Dx(), H: b.Dy()}
}

// Render vẽ phần không phải chữ của hình trong Bounds, k điểm ảnh mỗi đơn vị toạ độ (màu đã nhân alpha).
func (p Placed) Render(k int) *image.RGBA {
	b := p.Bounds()
	img := image.NewRGBA(image.Rect(0, 0, b.W*k, b.H*k))
	in := func(r model.Rect) (cx, cy, hw, hh float64) { // tâm + nửa cạnh theo điểm ảnh của img
		s := float64(k)
		return (float64(r.X-b.X) + float64(r.W)/2) * s, (float64(r.Y-b.Y) + float64(r.H)/2) * s, float64(r.W) * s / 2, float64(r.H) * s / 2
	}
	unit := float64(k) * p.Scale
	half := strokeW * unit / 2
	cx, cy, hw, hh := in(p.Figure)
	figure := func(x, y float64) float64 { return roundBox(x-cx, y-cy, hw-half, hh-half, 10*unit) }
	if p.Kind == Circle {
		figure = func(x, y float64) float64 { return ellipse(x-cx, y-cy, hw-half, hh-half) }
	}
	line := func(w float64) func(x, y float64) float64 {
		return func(x, y float64) float64 { return math.Abs(figure(x, y)) - w }
	}
	paint(img, halo, line(half+haloW*unit))
	paint(img, stroke, line(half))
	if len(p.Lines) > 0 {
		x0, y0, w, h := in(p.Label)
		paint(img, halo, func(x, y float64) float64 { return roundBox(x-x0, y-y0, w, h, 9*unit) - unit })
		paint(img, pill, func(x, y float64) float64 { return roundBox(x-x0, y-y0, w, h, 9*unit) })
	}
	if p.Step > 0 {
		x0, y0, r, _ := in(p.Badge)
		paint(img, halo, func(x, y float64) float64 { return math.Hypot(x-x0, y-y0) - r })
		paint(img, stroke, func(x, y float64) float64 { return math.Hypot(x-x0, y-y0) - r + haloW*unit })
	}
	return img
}

// paint tô c vào chỗ dist < 0 (khoảng cách tới mép, điểm ảnh), mép làm mượt một điểm ảnh.
func paint(img *image.RGBA, c color.NRGBA, dist func(x, y float64) float64) {
	for y := range img.Rect.Dy() {
		row := img.Pix[y*img.Stride:]
		for x := range img.Rect.Dx() {
			a := min(max(0.5-dist(float64(x)+0.5, float64(y)+0.5), 0), 1) * float64(c.A) / 255
			if a == 0 {
				continue
			}
			for i, v := range [4]uint8{c.R, c.G, c.B, 0xFF} {
				d := &row[x*4+i]
				*d = uint8(float64(v)*a + float64(*d)*(1-a) + 0.5)
			}
		}
	}
}

func roundBox(x, y, hw, hh, r float64) float64 {
	r = min(r, hw, hh)
	qx, qy := math.Abs(x)-hw+r, math.Abs(y)-hh+r
	return math.Hypot(max(qx, 0), max(qy, 0)) + min(max(qx, qy), 0) - r
}

// ellipse – khoảng cách gần đúng tới đường bầu dục bán trục a, b (đủ chính xác quanh nét vẽ).
func ellipse(x, y, a, b float64) float64 {
	k0, k1 := math.Hypot(x/a, y/b), math.Hypot(x/(a*a), y/(b*b))
	if k1 == 0 {
		return -min(a, b)
	}
	return k0 * (k0 - 1) / k1
}
