package vision

import (
	"image"

	"golang.org/x/image/draw"

	"ghosthand/internal/model"
)

// Cắt một con số khỏi ảnh chụp và chuẩn hoá cho bộ đọc (dùng ở FixNumbers): nới hết con số, bỏ nền ngoài nút và dòng kề bên.

const (
	numHeight = 32  // cỡ chữ (px) đưa vào bộ đọc
	NumPad    = 12  // lề trắng quanh con số
	numMin    = 7   // chữ số thấp hơn (px) thì phóng lên cũng chỉ là đoán – giữ kết quả lượt vie
	numGap    = 0.3 // khe trắng (so với chiều cao chữ) coi là hết con số – hẹp hơn một dấu cách
	numReach  = 8   // nới mỗi bên tối đa mấy lần chiều cao chữ
)

// NumCrop – một con số đã cắt: ảnh đưa vào bộ đọc, và cách quy khung về px ảnh gốc (chia Scale sau khi bỏ lề Pad, rồi cộng X, Y).
type NumCrop struct {
	Img   *image.Gray
	Scale float64
	Pad   int
	X, Y  int
}

func gray8(src image.Image) *image.Gray {
	gs := ToGray(src)
	g := image.NewGray(image.Rect(0, 0, gs.w, gs.h))
	for i, v := range gs.p {
		g.Pix[i] = uint8(min(max(v+0.5, 0), 255))
	}
	return g
}

// cropNumber nới khung ra hết con số (lượt vie hay cắt lẹm chữ số đầu / cuối), rồi chuẩn hoá: chữ đen nền trắng, cao numHeight.
// Nền lấy chung cho cả miếng nên nét đậm không bị khoét rỗng như PrepOCR. Trả thêm khung đã nới (px ảnh gốc)
// và khung cụm chữ kề bên trái, cách không quá một dấu cách (rỗng = không có).
func cropNumber(g *image.Gray, b model.Rect) (NumCrop, model.Rect, image.Rectangle) {
	box := image.Rect(b.X, b.Y, b.X+b.W, b.Y+b.H).Intersect(g.Rect)
	if box.Dx() < 2 || box.Dy() < numMin/2 {
		return blankCrop(), b, image.Rectangle{}
	}
	// nền = màu của viền quanh khung. Khung to bằng cả nút thì viền đó đã ở ngoài nút (thấy gần như một mảng đặc, hoặc không thấy
	// nét nào) → lấy màu hay gặp nhất bên trong
	bg, span := inkRange(g, box, true)
	m, r := numberInk(g, box, bg, span)
	if solid := m.solid(r); solid || r.Dx()*10 < box.Dx()*6 {
		b2, s2 := inkRange(g, box, false)
		if m2, r2 := numberInk(g, box, b2, s2); r2.Dx() > r.Dx() || solid && !r2.Empty() && !m2.solid(r2) {
			bg, span, m, r = b2, s2, m2, r2
		}
	}
	if r.Dy() < numMin {
		return blankCrop(), b, image.Rectangle{}
	}
	part := image.NewGray(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := range r.Dy() {
		for x := range r.Dx() {
			d := 0
			if m.near(r.Min.X+x, r.Min.Y+y) {
				d = absDiff(g.GrayAt(r.Min.X+x, r.Min.Y+y).Y, bg)
			}
			part.Pix[y*part.Stride+x] = uint8(255 - min(255, max(0, d-8)*255/span))
		}
	}
	k := float64(numHeight) / float64(r.Dy())
	w := max(1, int(float64(r.Dx())*k+0.5))
	out := image.NewGray(image.Rect(0, 0, w+2*NumPad, numHeight+2*NumPad))
	for i := range out.Pix {
		out.Pix[i] = 255
	}
	draw.CatmullRom.Scale(out, image.Rect(NumPad, NumPad, NumPad+w, NumPad+numHeight), part, part.Rect, draw.Src, nil)
	return NumCrop{Img: out, Scale: k, Pad: NumPad, X: r.Min.X, Y: r.Min.Y}, model.Rect{X: r.Min.X, Y: r.Min.Y, W: r.Dx(), H: r.Dy()}, m.leftOf(r)
}

// blankCrop – miếng trống: bộ đọc không ra gì nên con số giữ nguyên như lượt vie.
func blankCrop() NumCrop {
	g := image.NewGray(image.Rect(0, 0, 2*NumPad, 2*NumPad))
	for i := range g.Pix {
		g.Pix[i] = 255
	}
	return NumCrop{Img: g, Scale: 1, Pad: NumPad}
}

// numberInk – nét chữ quanh box với nền bg, và khung sát nét của con số (rỗng = không thấy nét nào).
func numberInk(g *image.Gray, box image.Rectangle, bg, span int) (*inkMask, image.Rectangle) {
	h := box.Dy()
	m := newInkMask(g, image.Rect(box.Min.X-numReach*h, box.Min.Y-h*2/5-1, box.Max.X+numReach*h, box.Max.Y+h*2/5+1).Intersect(g.Rect), bg, span)
	m.dropOutside()
	return m, m.bounds(box)
}

func absDiff(a uint8, b int) int {
	if d := int(a) - b; d >= 0 {
		return d
	}
	return b - int(a)
}

// inkRange – nền (bậc hay gặp nhất trong r, hoặc chỉ ở viền 2 px quanh r) và độ lệch lớn nhất so với nền trong r.
func inkRange(g *image.Gray, r image.Rectangle, rim bool) (bg, span int) {
	var hist [32]int
	at := r
	if rim {
		at = r.Inset(-2).Intersect(g.Rect)
	}
	for y := at.Min.Y; y < at.Max.Y; y++ {
		for x := at.Min.X; x < at.Max.X; x++ {
			if !rim || !image.Pt(x, y).In(r) {
				hist[g.GrayAt(x, y).Y>>3]++
			}
		}
	}
	best := 0
	for k := range hist {
		if hist[k] > hist[best] {
			best = k
		}
	}
	bg, span = best*8+4, 24
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			span = max(span, absDiff(g.GrayAt(x, y).Y, bg))
		}
	}
	return bg, span
}

// inkMask – điểm nào là nét chữ trong vùng r quanh con số.
type inkMask struct {
	r  image.Rectangle
	on []bool
}

func newInkMask(g *image.Gray, r image.Rectangle, bg, span int) *inkMask {
	m := &inkMask{r: r, on: make([]bool, r.Dx()*r.Dy())}
	for i := range m.on {
		m.on[i] = absDiff(g.GrayAt(r.Min.X+i%r.Dx(), r.Min.Y+i/r.Dx()).Y, bg)*5 > span*2
	}
	return m
}

func (m *inkMask) at(x, y int) bool {
	return image.Pt(x, y).In(m.r) && m.on[(y-m.r.Min.Y)*m.r.Dx()+x-m.r.Min.X]
}

// solid – hơn ba phần tư r là mực: một mảng màu chứ không phải nét chữ.
func (m *inkMask) solid(r image.Rectangle) bool {
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if m.at(x, y) {
				n++
			}
		}
	}
	return n*4 > r.Dx()*r.Dy()*3
}

// near – trên nét hoặc sát nét (viền mờ của chữ đã khử răng cưa).
func (m *inkMask) near(x, y int) bool {
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			if m.at(x+dx, y+dy) {
				return true
			}
		}
	}
	return false
}

// dropOutside xoá mảng dính mép trên / dưới của vùng: nền ngoài nút, viền ô, dòng chữ kề bên – chữ số của mình không cao tới đó.
func (m *inkMask) dropOutside() {
	w, h := m.r.Dx(), m.r.Dy()
	var stack []int
	push := func(x, y int) {
		if i := y*w + x; x >= 0 && x < w && y >= 0 && y < h && m.on[i] {
			m.on[i] = false
			stack = append(stack, i)
		}
	}
	for x := range w {
		push(x, 0)
		push(x, h-1)
	}
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				push(i%w+dx, i/w+dy)
			}
		}
	}
}

// leftOf – cụm nét kề bên trái r, cách không quá một dấu cách và không cao hơn hẳn r.
func (m *inkMask) leftOf(r image.Rectangle) image.Rectangle {
	seed := m.ink(max(m.r.Min.X, r.Min.X-r.Dy()), r.Min.X)
	if seed.Empty() {
		return seed
	}
	o := m.bounds(seed)
	o.Max.X = min(o.Max.X, r.Min.X)
	if o.Dy() > r.Dy()*3/2 {
		return image.Rectangle{}
	}
	return o
}

// ink – khung sát nét trong các cột [x0, x1).
func (m *inkMask) ink(x0, x1 int) image.Rectangle {
	var o image.Rectangle
	for x := x0; x < x1; x++ {
		for y := m.r.Min.Y; y < m.r.Max.Y; y++ {
			if m.at(x, y) {
				o = o.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return o
}

// bounds – khung sát nét của con số: từ box nới hai bên tới khi gặp khe rộng hơn numGap.
func (m *inkMask) bounds(box image.Rectangle) image.Rectangle {
	r := m.ink(box.Min.X, box.Max.X)
	if r.Empty() {
		return r
	}
	gap := max(2, int(float64(r.Dy())*numGap))
	for {
		n := r.Union(m.ink(max(m.r.Min.X, r.Min.X-gap), r.Min.X)).Union(m.ink(r.Max.X, min(m.r.Max.X, r.Max.X+gap)))
		if n == r {
			return r
		}
		r = n
	}
}
