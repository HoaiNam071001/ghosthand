// Package annotate – vẽ chỉ dẫn lên màn hình (73): khoanh chỗ cần bấm kèm lời, chuột bấm xuyên qua, không lọt vào ảnh chụp. File này
// là phần thuần: xếp hình và nhãn; vẽ điểm ảnh ở raster.go, cửa sổ ở overlay_*.go.
package annotate

import (
	"fmt"
	"strings"
	"unicode"

	"ghosthand/internal/model"
)

// Title – tên cửa sổ lớp vẽ; tiền tố device.OverlayPrefix để chụp màn hình / dò cửa sổ bỏ qua nó.
const Title = "ghosthand-annotate"

// Kiểu hình.
const (
	Circle = "circle" // khoanh quanh chỗ người dùng cần bấm
	Box    = "box"    // khung quanh chỗ AI sắp bấm
)

const (
	MaxShapes = 16
	maxText   = 80
	lineChars = 30
)

// Shape – một hình cần vẽ; Box theo toạ độ chuột tuyệt đối.
type Shape struct {
	Kind string
	Box  model.Rect
	Text string // lời cạnh hình ("" = không)
	Step int    // số thứ tự ở góc hình (0 = không)
}

// Display – một màn hình; Scale = tỷ lệ giao diện (Windows 125 % → 1,25; macOS 1 vì toạ độ đã theo điểm).
type Display struct {
	model.Rect
	Scale float64
}

// Placed – hình đã xếp xong trên màn Screen.
type Placed struct {
	Kind   string
	Screen model.Rect
	Scale  float64
	Figure model.Rect // khung ngoài của nét vẽ
	Step   int
	Badge  model.Rect // chỗ số thứ tự (Step > 0)
	Label  model.Rect // chỗ nhãn (Lines có chữ)
	Lines  []string
}

// Kích thước ở tỷ lệ 1.
const (
	fontSize  = 15
	lineH     = 21
	labelPadX = 12
	labelPadY = 8
	labelGap  = 12
	badgeSize = 24
	minFigure = 44
	edge      = 6 // nhãn cách mép màn ít nhất
)

// Layout xếp hình vào từng màn, đặt nhãn cạnh hình (dưới, trên, phải, trái) sao cho không tràn mép, không đè hình / nhãn khác.
func Layout(shapes []Shape, displays []Display) ([]Placed, error) {
	if len(shapes) > MaxShapes {
		return nil, fmt.Errorf("%d hình, tối đa %d", len(shapes), MaxShapes)
	}
	out := make([]Placed, len(shapes))
	var busy []model.Rect
	for i, s := range shapes {
		d, ok := displayOf(s.Box, displays)
		if !ok {
			return nil, fmt.Errorf("hình %d nằm ngoài mọi màn hình (%d, %d)", i+1, s.Box.X, s.Box.Y)
		}
		out[i] = Placed{Kind: s.Kind, Screen: d.Rect, Scale: d.Scale, Figure: figureOf(s, d.Scale), Step: s.Step}
		if s.Step > 0 {
			n := px(badgeSize, d.Scale)
			f := out[i].Figure
			out[i].Badge = inside(model.Rect{X: f.X - n/3, Y: f.Y - n/3, W: n, H: n}, d.Rect, 0)
		}
		busy = append(busy, out[i].Figure)
	}
	for i, s := range shapes {
		p := &out[i]
		if p.Lines = wrap(clean(s.Text)); len(p.Lines) == 0 {
			continue
		}
		p.Label = placeLabel(*p, busy)
		busy = append(busy, p.Label)
	}
	return out, nil
}

func px(n int, scale float64) int { return int(float64(n)*scale + 0.5) }

func displayOf(b model.Rect, displays []Display) (Display, bool) {
	x, y := b.X+b.W/2, b.Y+b.H/2
	for _, d := range displays {
		if x >= d.X && x < d.X+d.W && y >= d.Y && y < d.Y+d.H {
			if d.Scale <= 0 {
				d.Scale = 1
			}
			return d, true
		}
	}
	return Display{}, false
}

// figureOf – khung nét vẽ bao quanh s.Box: khoanh là hình bầu nên phải rộng hơn để không cắt vào góc nút.
func figureOf(s Shape, scale float64) model.Rect {
	w, h := s.Box.W+px(16, scale), s.Box.H+px(16, scale)
	if s.Kind == Circle {
		w, h = s.Box.W*5/4+px(20, scale), s.Box.H*7/5+px(20, scale)
	}
	w, h = max(w, px(minFigure, scale)), max(h, px(minFigure, scale))
	return model.Rect{X: s.Box.X + s.Box.W/2 - w/2, Y: s.Box.Y + s.Box.H/2 - h/2, W: w, H: h}
}

func placeLabel(p Placed, busy []model.Rect) model.Rect {
	longest := 0
	for _, l := range p.Lines {
		longest = max(longest, textWidth(l))
	}
	w := px(longest*fontSize/100+2*labelPadX, p.Scale)
	h := px(len(p.Lines)*lineH+2*labelPadY, p.Scale)
	f, gap := p.Figure, px(labelGap, p.Scale)
	cx, cy := f.X+f.W/2-w/2, f.Y+f.H/2-h/2
	var best model.Rect
	least := -1
	for _, at := range []model.Rect{{X: cx, Y: f.Y + f.H + gap}, {X: cx, Y: f.Y - gap - h}, {X: f.X + f.W + gap, Y: cy}, {X: f.X - gap - w, Y: cy}} {
		at.W, at.H = w, h
		at = inside(at, p.Screen, px(edge, p.Scale))
		over := 0
		for _, b := range busy {
			over += overlap(at, b)
		}
		if least < 0 || over < least {
			best, least = at, over
		}
	}
	return best
}

// inside dời r vào trong màn s, cách mép m.
func inside(r, s model.Rect, m int) model.Rect {
	r.X = max(s.X+m, min(r.X, s.X+s.W-m-r.W))
	r.Y = max(s.Y+m, min(r.Y, s.Y+s.H-m-r.H))
	return r
}

func overlap(a, b model.Rect) int {
	w := min(a.X+a.W, b.X+b.W) - max(a.X, b.X)
	h := min(a.Y+a.H, b.Y+b.H) - max(a.Y, b.Y)
	return max(w, 0) * max(h, 0)
}

// textWidth – bề rộng ước lượng, % của cỡ chữ: chữ Latin đậm ~0,6, chữ Hán / Kana 1.
func textWidth(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x2E80 {
			n += 100
		} else if !unicode.Is(unicode.Mn, r) {
			n += 60
		}
	}
	return n
}

// clean – một dòng chữ thường, tối đa maxText ký tự.
func clean(s string) string {
	s = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)), " ")
	if r := []rune(s); len(r) > maxText {
		return strings.TrimSpace(string(r[:maxText-1])) + "…"
	}
	return s
}

// wrap ngắt dòng theo từ; từ dài hơn một dòng thì cắt ngang.
func wrap(s string) (lines []string) {
	line := []rune{}
	for _, word := range strings.Fields(s) {
		w := []rune(word)
		if len(line) > 0 && len(line)+1+len(w) > lineChars {
			lines, line = append(lines, string(line)), nil
		}
		if len(line) > 0 {
			line = append(line, ' ')
		}
		for line = append(line, w...); len(line) > lineChars; line = line[lineChars:] {
			lines = append(lines, string(line[:lineChars]))
		}
	}
	if len(line) > 0 {
		lines = append(lines, string(line))
	}
	return lines
}
