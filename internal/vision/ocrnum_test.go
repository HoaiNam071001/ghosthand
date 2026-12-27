package vision

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"ghosthand/internal/model"
)

// numPage – nền trắng, mỗi “chữ số” là một thanh đặc 4×12 px cách nhau 2 px bắt đầu từ (x, y).
func numPage(ink, bg color.Color, n, x, y int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 300, 100))
	draw.Draw(img, img.Rect, image.NewUniform(color.White), image.Point{}, draw.Src)
	w := n*6 - 2
	if bg != color.White { // nút: lề 8 px quanh chữ
		draw.Draw(img, image.Rect(x-8, y-8, x+w+8, y+20), image.NewUniform(bg), image.Point{}, draw.Src)
	}
	for i := range n {
		draw.Draw(img, image.Rect(x+i*6, y, x+i*6+4, y+12), image.NewUniform(ink), image.Point{}, draw.Src)
	}
	return img
}

func numLine(parts ...any) TextLine { // chữ, khung, chữ, khung…
	var l TextLine
	for i := 0; i < len(parts); i += 2 {
		s, b := parts[i].(string), parts[i+1].(model.Rect)
		if l.Text != "" {
			l.Text += " "
		}
		l.Words = append(l.Words, TextWord{Start: len([]rune(l.Text)), Len: len([]rune(s)), Box: b})
		l.Text, l.Box = l.Text+s, Union(l.Box, b)
	}
	return l
}

// readAs – bộ đọc giả: miếng nào cũng ra chữ s, khung phủ cả miếng (tính từ mép đã bỏ lề).
func readAs(s string, seen *[]NumCrop) func([]NumCrop) []TextLine {
	return func(cs []NumCrop) []TextLine {
		*seen = append(*seen, cs...)
		out := make([]TextLine, len(cs))
		for i, c := range cs {
			if s != "" {
				b := c.Img.Rect
				out[i] = numLine(s, model.Rect{W: int(float64(b.Dx()-2*c.Pad)/c.Scale + 0.5), H: int(float64(b.Dy()-2*c.Pad)/c.Scale + 0.5)})
			}
		}
		return out
	}
}

func TestFixNumbersReplacesWord(t *testing.T) {
	blue := color.RGBA{37, 99, 235, 255}
	full := model.Rect{X: 100, Y: 40, W: 22, H: 12}
	for name, c := range map[string]struct {
		img *image.RGBA
		box model.Rect // khung lượt vie báo
	}{
		"vừa khít":              {numPage(color.Black, color.White, 4, 100, 40), full},
		"cắt lẹm hai đầu":       {numPage(color.Black, color.White, 4, 100, 40), model.Rect{X: 106, Y: 40, W: 10, H: 12}},
		"nút chữ trắng":         {numPage(color.White, blue, 4, 100, 40), full},
		"khung phủ tới góc nút": {numPage(color.White, blue, 4, 100, 40), model.Rect{X: 91, Y: 31, W: 41, H: 30}},
		"nét đậm hơn nửa khung": {numPage(color.White, blue, 4, 100, 40), model.Rect{X: 100, Y: 41, W: 19, H: 10}},
	} {
		var seen []NumCrop
		base := []TextLine{numLine("Đơn", model.Rect{X: 40, Y: 40, W: 40, H: 12}, "3856", c.box)}
		got := FixNumbers(c.img, base, nil, readAs("8866", &seen))
		if len(got) != 1 || got[0].Text != "Đơn 8866" || got[0].Words[1].Start != 4 {
			t.Errorf("%s: %+v", name, got)
			continue
		}
		if b := got[0].Words[1].Box; b != full {
			t.Errorf("%s: khung %v, cần %v", name, b, full)
		}
		if g := seen[0].Img; g.GrayAt(0, 0).Y != 255 || g.GrayAt(NumPad+6, NumPad+numHeight/2).Y > 60 {
			t.Errorf("%s: miếng cắt phải là chữ đen nền trắng", name)
		}
		if base[0].Text != "Đơn 3856" {
			t.Errorf("%s: đã sửa danh sách gốc", name)
		}
	}
}

func TestFixNumbersKeepsBase(t *testing.T) {
	box := model.Rect{X: 100, Y: 40, W: 22, H: 12}
	img := numPage(color.Black, color.White, 4, 100, 40)
	for name, c := range map[string]struct {
		base, read string
		crops      int
	}{
		"đọc không ra gì":  {"3856", "", 1},
		"đọc ra chữ":       {"3856", "SBSG", 1},
		"mất chữ số":       {"3856", "38", 1},
		"chữ có số đi kèm": {"Bước2", "Buoc2", 0},
		"không có số":      {"Lưu", "123", 0},
	} {
		var seen []NumCrop
		got := FixNumbers(img, []TextLine{numLine(c.base, box)}, nil, readAs(c.read, &seen))
		if len(got) != 1 || got[0].Text != c.base || len(seen) != c.crops {
			t.Errorf("%s: %+v, %d miếng", name, got, len(seen))
		}
	}
	// chữ quá nhỏ: đưa miếng trống, không đoán
	var seen []NumCrop
	tiny := image.NewRGBA(image.Rect(0, 0, 60, 30))
	draw.Draw(tiny, tiny.Rect, image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(tiny, image.Rect(10, 10, 13, 15), image.NewUniform(color.Black), image.Point{}, draw.Src)
	FixNumbers(tiny, []TextLine{numLine("1", model.Rect{X: 10, Y: 10, W: 3, H: 5})}, nil, readAs("", &seen))
	for _, v := range seen[0].Img.Pix {
		if v != 255 {
			t.Fatal("chữ 5 px vẫn được đọc lại")
		}
	}
}

func TestFixNumbersDong(t *testing.T) {
	box := model.Rect{X: 100, Y: 40, W: 22, H: 12}
	img := numPage(color.Black, color.White, 4, 100, 40)
	for read, want := range map[string]string{"15.000d": "15.000đ", "15.0004": "15.000đ", "15.004": "15.004đ"} {
		base := "15.080đ"
		var seen []NumCrop
		if got := FixNumbers(img, []TextLine{numLine(base, box)}, nil, readAs(read, &seen)); got[0].Text != want {
			t.Errorf("%s: %q, cần %q", read, got[0].Text, want)
		}
	}
}

func TestFixNumbersFromPasses(t *testing.T) {
	img := numPage(color.Black, color.White, 4, 100, 40)
	box := model.Rect{X: 100, Y: 40, W: 22, H: 12}
	pass := [][]TextLine{{numLine("3866", box)}, {numLine("3888", box)}}
	var seen []NumCrop
	if got := FixNumbers(img, nil, pass, readAs("8866", &seen)); len(got) != 1 || got[0].Text != "8866" {
		t.Errorf("lượt phụ đọc gần giống phải thêm đúng một dòng: %+v", got)
	}
	if got := FixNumbers(img, nil, pass, readAs("7", &seen)); len(got) != 0 {
		t.Errorf("hai cách đọc khác hẳn nhau thì bỏ: %+v", got)
	}
	// lượt chính cắt vụn một con số thành hai dòng → còn một
	base := []TextLine{numLine("38", model.Rect{X: 100, Y: 40, W: 10, H: 12}), numLine("66", model.Rect{X: 112, Y: 40, W: 10, H: 12})}
	if got := FixNumbers(img, base, nil, readAs("8866", &seen)); len(got) != 1 || got[0].Text != "8866" {
		t.Errorf("mảnh vụn: %+v", got)
	}
}

func TestNumRunsSplitsColumns(t *testing.T) {
	l := numLine("0905", model.Rect{X: 0, W: 30, H: 10}, "332", model.Rect{X: 34, W: 22, H: 10}, "Đơn", model.Rect{X: 60, W: 22, H: 10}, "42", model.Rect{X: 86, W: 14, H: 10}, "77", model.Rect{X: 200, W: 14, H: 10})
	rs := numRuns(0, l)
	if len(rs) != 3 || runText(l, rs[0]) != "0905 332" || runText(l, rs[1]) != "42" || runText(l, rs[2]) != "77" {
		t.Errorf("%+v", rs)
	}
}

// Lượt vie bỏ sót chữ sát bên trái con số (“GO 3709” chỉ ra “3709”): đọc miếng rộng hơn, chỉ nhận khi con số vẫn y nguyên.
func TestFixNumbersRecoversPrefix(t *testing.T) {
	img := numPage(color.Black, color.White, 4, 100, 40)
	draw.Draw(img, image.Rect(82, 40, 86, 52), image.NewUniform(color.Black), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(88, 40, 92, 52), image.NewUniform(color.Black), image.Point{}, draw.Src)
	num := numLine("3709", model.Rect{X: 100, Y: 40, W: 22, H: 12})
	for wide, want := range map[string]string{"GO 3709": "GO 3709", "GO 3708": "3709", "@ 3709": "3709", "": "3709"} {
		read := func(cs []NumCrop) []TextLine {
			if len(cs) != 2 || cs[1].X != 82 {
				t.Fatalf("cần miếng hẹp và miếng lấy thêm bên trái: %+v", cs)
			}
			return []TextLine{numLine("3709", model.Rect{W: 22, H: 12}), numLine(wide, model.Rect{W: 40, H: 12})}
		}
		if got := FixNumbers(img, []TextLine{num}, nil, read); len(got) != 1 || got[0].Text != want {
			t.Errorf("%q: %+v, cần %q", wide, got, want)
		}
	}
	// chỗ đó đã có chữ đọc được thì không đọc thêm
	var seen []NumCrop
	FixNumbers(img, []TextLine{numLine("Số", model.Rect{X: 82, Y: 40, W: 10, H: 12}), num}, nil, readAs("3709", &seen))
	if len(seen) != 1 {
		t.Errorf("%d miếng, cần 1", len(seen))
	}
}
