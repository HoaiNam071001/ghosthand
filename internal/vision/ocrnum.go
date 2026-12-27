package vision

import (
	"image"
	"strings"
	"unicode/utf16"

	"ghosthand/internal/model"
)

// Đọc lại con số (Windows, 2026-12-27). Gói vie của Tesseract kém về chữ số: trang 3120 con số đọc đúng 73 %, sai lặng lẽ 18 %
// (3→5, 0→9, 8→6). Cắt riêng từng con số, đưa về chữ đen nền trắng cùng một cỡ rồi đọc bằng gói eng: đúng 93 %, sai 2 %. Chữ tiếng Việt
// vẫn lấy từ lượt vie; file này chọn con số cần đọc lại và ghép kết quả, cắt ảnh ở ocrnumcrop.go, phần gọi Tesseract ở device/ocr_tess_windows.go.

// maxNumRun – trần số miếng đọc lại mỗi ảnh, để màn đầy số không làm chậm hẳn.
const maxNumRun = 150

// numRun – các từ liền nhau có chữ số của một dòng: words[from:to] của lines[line].
type numRun struct {
	line, from, to int
	box            model.Rect
}

// FixNumbers đọc lại mọi con số của base bằng read (trả một dòng cho mỗi miếng, khung theo px miếng đã bỏ tỷ lệ và lề). passes: các
// lượt phụ – con số chỉ lượt phụ thấy thì thêm vào khi read đọc ra gần giống.
func FixNumbers(src image.Image, base []TextLine, passes [][]TextLine, read func([]NumCrop) []TextLine) []TextLine {
	lines := append([]TextLine(nil), base...)
	for _, p := range passes {
		for _, l := range p {
			if digitCount(l.Text) >= 2 && !anyOverlap(lines, l) {
				lines = append(lines, l)
			}
		}
	}
	var runs []numRun
	for i, l := range lines {
		runs = append(runs, numRuns(i, l)...)
	}
	runs = runs[:min(len(runs), maxNumRun)]
	g := gray8(src)
	crops := make([]NumCrop, len(runs))
	for i := range runs {
		crops[i], runs[i].box = cropNumber(g, runs[i].box)
	}
	got := read(crops)
	fixed := make([]bool, len(lines))
	for i := len(runs) - 1; i >= 0; i-- { // từ phải sang để vị trí từ của lượt trước còn đúng
		r := runs[i]
		n := moveLine(got[i], crops[i].X, crops[i].Y)
		if r.line < len(base) || similarNumber(runText(lines[r.line], r), n.Text) {
			if l, ok := putNumber(lines[r.line], r, n); ok {
				lines[r.line], fixed[r.line] = l, true
			}
		}
	}
	out := make([]TextLine, 0, len(lines))
	for i, l := range lines {
		if (i < len(base) || fixed[i]) && !insideFixed(lines, fixed, i) {
			out = append(out, l)
		}
	}
	return out
}

func digitCount(s string) int {
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	return n
}

// digitLike – đếm chữ số, kể cả chữ mà lượt vie hay đọc nhầm từ số: 6 → ó, 0 → O, 1 → I.
func digitLike(s string) int {
	n := digitCount(s)
	for _, r := range s {
		if strings.ContainsRune("óÓéoOIl", r) {
			n++
		}
	}
	return n
}

// numRuns – chỗ cần đọc lại trong dòng: từ có ít nhất một nửa là chữ số. Ít hơn (“Số1”, “Bước2”) là chữ, gói eng đọc sẽ hỏng.
func numRuns(line int, l TextLine) []numRun {
	var out []numRun
	for i, w := range l.Words {
		t := wordText(l, w)
		if digitCount(t) == 0 || digitLike(t)*2 < alnumCount(t) {
			continue
		}
		// cách nhau quá một chữ là hai con số ở hai cột (lượt vie hay gộp cả hàng thành một dòng)
		if k := len(out) - 1; k >= 0 && out[k].to == i && w.Box.X-out[k].box.X-out[k].box.W <= max(w.Box.H, out[k].box.H) {
			out[k].to, out[k].box = i+1, Union(out[k].box, w.Box)
			continue
		}
		out = append(out, numRun{line: line, from: i, to: i + 1, box: w.Box})
	}
	return out
}

func wordText(l TextLine, w TextWord) string {
	u := utf16.Encode([]rune(l.Text))
	return string(utf16.Decode(u[min(w.Start, len(u)):min(w.Start+w.Len, len(u))]))
}

func runText(l TextLine, r numRun) string {
	var ws []string
	for _, w := range l.Words[r.from:r.to] {
		ws = append(ws, wordText(l, w))
	}
	return strings.Join(ws, " ")
}

func moveLine(l TextLine, dx, dy int) TextLine {
	l.Box.X, l.Box.Y = l.Box.X+dx, l.Box.Y+dy
	l.Words = append([]TextWord(nil), l.Words...)
	for i := range l.Words {
		l.Words[i].Box.X += dx
		l.Words[i].Box.Y += dy
	}
	return l
}

// putNumber thay các từ của r (và mảnh vụn nằm lọt trong khung đã cắt) bằng n. false: n không ra một con số đáng tin.
func putNumber(l TextLine, r numRun, n TextLine) (TextLine, bool) {
	old := runText(l, r)
	d := digitCount(n.Text)
	if d == 0 || d*2 < alnumCount(n.Text) || d+1 < digitCount(old) {
		return l, false
	}
	type tok struct {
		s   string
		box model.Rect
	}
	for _, w := range l.Words {
		if t := wordText(l, w); (t == "đ" || t == "Đ") && mostlyInside(w.Box, r.box) {
			old += "đ" // đơn vị đứng sát nằm luôn trong miếng cắt
		}
	}
	var toks []tok
	for i, w := range l.Words {
		if i == r.from {
			for _, nw := range n.Words {
				toks = append(toks, tok{wordText(n, nw), nw.Box})
			}
			if k := len(toks) - 1; k >= 0 {
				toks[k].s = keepDong(toks[k].s, old, digitCount(n.Text))
			}
		}
		if (i < r.from || i >= r.to) && !mostlyInside(w.Box, r.box) {
			toks = append(toks, tok{wordText(l, w), w.Box})
		}
	}
	out := TextLine{Approx: l.Approx}
	var sb strings.Builder
	pos := 0
	for i, t := range toks {
		if i > 0 {
			sb.WriteByte(' ')
			pos++
		}
		k := len(utf16.Encode([]rune(t.s)))
		out.Words = append(out.Words, TextWord{Start: pos, Len: k, Box: t.box})
		out.Box = Union(out.Box, t.box)
		sb.WriteString(t.s)
		pos += k
	}
	out.Text = sb.String()
	return out, true
}

// keepDong (s: từ cuối vừa đọc, digits: số chữ số cả con số) – “15.000đ” viết liền: gói eng không có “đ”, đọc thành chữ d hoặc thêm một chữ số → trả lại “đ” như lượt vie đã thấy.
func keepDong(s, old string, digits int) string {
	if !strings.HasSuffix(old, "đ") || s == "" {
		return s
	}
	last := s[len(s)-1]
	if last == 'd' || last >= '0' && last <= '9' && digits > digitCount(old) {
		s = s[:len(s)-1]
	}
	return s + "đ"
}

// similarNumber – hai cách đọc cùng một con số: lệch không quá một phần ba số ký tự.
func similarNumber(a, b string) bool {
	x, _ := textKey(a, false)
	y, _ := textKey(b, false)
	return len(y) > 0 && editDistance(x, y)*3 <= max(len(x), len(y))
}

func mostlyInside(a, b model.Rect) bool {
	w, h := min(a.X+a.W, b.X+b.W)-max(a.X, b.X), min(a.Y+a.H, b.Y+b.H)-max(a.Y, b.Y)
	return w > 0 && h > 0 && w*h*10 >= a.W*a.H*6
}

// insideFixed – dòng i là mảnh vỡ của một con số mà dòng khác đã đọc lại trọn vẹn.
func insideFixed(lines []TextLine, fixed []bool, i int) bool {
	for j, l := range lines {
		if j != i && fixed[j] && mostlyInside(lines[i].Box, l.Box) && (!fixed[i] || lines[i].Box.W < l.Box.W || lines[i].Box.W == l.Box.W && j < i) {
			return true
		}
	}
	return false
}
