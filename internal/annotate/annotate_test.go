package annotate

import (
	"os"
	"strings"
	"testing"

	"ghosthand/internal/device"
	"ghosthand/internal/model"
	"ghosthand/internal/runborder"
)

var (
	left  = Display{model.Rect{W: 1440, H: 900}, 1}
	right = Display{model.Rect{X: 1440, Y: -200, W: 2560, H: 1440}, 1.5}
)

func within(r, s model.Rect) bool {
	return r.X >= s.X && r.Y >= s.Y && r.X+r.W <= s.X+s.W && r.Y+r.H <= s.Y+s.H
}

func TestLayoutLabels(t *testing.T) {
	const say = "Bấm vào nút này để bật phụ đề tiếng Việt"
	btn := func(x, y int) model.Rect { return model.Rect{X: x, Y: y, W: 80, H: 30} }
	for name, c := range map[string]struct {
		shapes []Shape
		screen model.Rect
	}{
		"giữa màn":         {[]Shape{{Kind: Circle, Box: btn(600, 400), Text: say}}, left.Rect},
		"góc trên trái":    {[]Shape{{Kind: Circle, Box: btn(0, 0), Text: say}}, left.Rect},
		"góc trên phải":    {[]Shape{{Kind: Circle, Box: btn(1360, 0), Text: say}}, left.Rect},
		"góc dưới trái":    {[]Shape{{Kind: Circle, Box: btn(0, 870), Text: say}}, left.Rect},
		"góc dưới phải":    {[]Shape{{Kind: Circle, Box: btn(1360, 870), Text: say}}, left.Rect},
		"màn phụ 150 %":    {[]Shape{{Kind: Circle, Box: btn(3900, 1200), Text: say}}, right.Rect},
		"hai nút sát nhau": {[]Shape{{Kind: Box, Box: btn(600, 400), Text: say, Step: 1}, {Kind: Box, Box: btn(600, 450), Text: say, Step: 2}}, left.Rect},
	} {
		got, err := Layout(c.shapes, []Display{left, right})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for i, p := range got {
			if !within(p.Label, c.screen) || p.Screen != c.screen || len(p.Lines) == 0 {
				t.Errorf("%s: nhãn %+v tràn màn %+v", name, p.Label, c.screen)
			}
			if p.Step > 0 && !within(p.Badge, c.screen) {
				t.Errorf("%s: số %+v tràn màn", name, p.Badge)
			}
			for j, q := range got {
				if overlap(p.Label, q.Figure) > 0 || i != j && overlap(p.Label, q.Label) > 0 {
					t.Errorf("%s: nhãn %d đè lên hình %d", name, i, j)
				}
			}
		}
	}
}

func TestLayoutScaleAndErrors(t *testing.T) {
	b := model.Rect{X: 100, Y: 100, W: 50, H: 20}
	far := model.Rect{X: 2000, Y: 300, W: 50, H: 20}
	got, err := Layout([]Shape{{Kind: Circle, Box: b, Text: "Bấm"}, {Kind: Circle, Box: far, Text: "Bấm"}}, []Display{left, right})
	if err != nil || got[1].Label.H <= got[0].Label.H || got[1].Texts()[0].Size != 23 {
		t.Fatalf("màn 150 %% phải vẽ to hơn: %+v %v", got, err)
	}
	if _, err := Layout(make([]Shape, MaxShapes+1), []Display{left}); err == nil {
		t.Error("quá số hình phải báo lỗi")
	}
	if _, err := Layout([]Shape{{Box: model.Rect{X: 9000, Y: 0, W: 5, H: 5}}}, []Display{left, right}); err == nil {
		t.Error("ngoài mọi màn phải báo lỗi")
	}
}

func TestCleanAndWrap(t *testing.T) {
	if s := clean(" a\x00\n\tb\u202e c "); s != "a b c" {
		t.Errorf("%q", s)
	}
	if s := clean(strings.Repeat("ă", 200)); len([]rune(s)) != maxText || !strings.HasSuffix(s, "…") {
		t.Errorf("%q", s)
	}
	for _, l := range wrap("ngắn " + strings.Repeat("x", 70) + " cuối") {
		if n := len([]rune(l)); n == 0 || n > lineChars {
			t.Errorf("dòng %d ký tự: %q", n, l)
		}
	}
}

func TestRender(t *testing.T) {
	got, err := Layout([]Shape{{Kind: Circle, Box: model.Rect{X: 600, Y: 400, W: 80, H: 30}, Text: "Bấm", Step: 3}}, []Display{left})
	if err != nil {
		t.Fatal(err)
	}
	p := got[0]
	b := p.Bounds()
	img := p.Render(2)
	at := func(x, y int) [4]uint8 {
		c := img.RGBAAt((x-b.X)*2, (y-b.Y)*2)
		return [4]uint8{c.R, c.G, c.B, c.A}
	}
	f := p.Figure
	if c := at(f.X+f.W/2, f.Y+f.H/2); c[3] != 0 {
		t.Errorf("giữa hình phải trong suốt: %v", c)
	}
	if c := at(f.X+f.W/2, f.Y+2); c != [4]uint8{stroke.R, stroke.G, stroke.B, 255} {
		t.Errorf("nét trên cùng: %v", c)
	}
	if c := at(p.Label.X+p.Label.W/2, p.Label.Y+3); c != [4]uint8{pill.R, pill.G, pill.B, 255} {
		t.Errorf("nền nhãn: %v", c)
	}
	if n := len(p.Texts()); n != 2 {
		t.Errorf("%d dòng chữ", n)
	}
}

// Thiếu một chỗ bỏ qua lớp phủ là AI không bấm được vào chỗ đang khoanh, hoặc ảnh chụp có hình vẽ.
func TestOverlayTitles(t *testing.T) {
	for _, title := range []string{Title, runborder.Title} {
		if !strings.HasPrefix(title, device.OverlayPrefix) {
			t.Errorf("%q thiếu tiền tố", title)
		}
	}
	for file, want := range map[string]string{
		"../device/capture_darwin.go": `hasPrefix:@"` + device.OverlayPrefix, "../device/target_darwin.go": `hasPrefix:@"` + device.OverlayPrefix,
		"../winfloat/winfloat_darwin.go": `hasPrefix:@"` + device.OverlayPrefix, "overlay_darwin.go": `@"` + Title, "../runborder/border_darwin.go": `@"` + runborder.Title,
	} {
		b, err := os.ReadFile(file)
		if err != nil || !strings.Contains(string(b), want) {
			t.Errorf("%s không còn %q (%v)", file, want, err)
		}
	}
}
