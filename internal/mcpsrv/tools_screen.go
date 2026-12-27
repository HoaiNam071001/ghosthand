package mcpsrv

import (
	"context"
	"errors"
	"fmt"
	"image"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"ghosthand/internal/aiview"
	"ghosthand/internal/model"
	"ghosthand/internal/vision"
)

// Nhìn màn hình khi AI xin (bước 31b) – chữ trước ảnh: describe_screen (chữ OCR kèm khung + cửa sổ) rẻ token, toạ độ
// chính xác, dùng được với AI không xem ảnh; screenshot khi cần nhìn bố cục. Toạ độ trả về theo hệ của chuột.

const (
	maxLines   = 150
	maxWindows = 20
)

type areaIn struct {
	Window string `json:"window,omitempty" jsonschema:"cửa sổ có tiêu đề / tên app này, hoặc #id"`
	X      int    `json:"x,omitempty" jsonschema:"vùng (toạ độ chuột); w = 0 = cả màn hình chính"`
	Y      int    `json:"y,omitempty"`
	W      int    `json:"w,omitempty"`
	H      int    `json:"h,omitempty"`
}

type shotIn struct {
	areaIn
	Marks  bool   `json:"marks,omitempty" jsonschema:"đánh số #N lên phần tử bấm / gõ được (Accessibility) + trả danh sách; rồi suggest_selector {mark} lấy selector bền"`
	App    string `json:"app,omitempty" jsonschema:"với marks: tên app / bundle id cần đọc phần tử (bỏ trống = cửa sổ của window, hoặc app trên cùng)"`
	Cursor bool   `json:"cursor,omitempty" jsonschema:"vẽ dấu chuột"`
	WebTab string `json:"webTab,omitempty" jsonschema:"chụp riêng một tab của Chrome của app qua trình duyệt (id tab từ probe_page / read_web_outline, hoặc chuỗi trong URL; \"active\" = tab đang hiện); bỏ qua window / vùng"`
}

type textLine struct {
	Text string     `json:"text"`
	Box  model.Rect `json:"box"`
}

func (s *Server) addScreenTools() {
	addTool(s, KindScreen, &mcp.Tool{Name: "describe_screen", Description: "Đọc màn hình bằng chữ (rẻ hơn ảnh): các dòng chữ (OCR) kèm khung " +
		"theo toạ độ chuột + danh sách cửa sổ đang mở (trên cùng trước). Dùng để tìm chữ / nút cho node waitImage / clickImage (findBy text) " +
		"hoặc biết cửa sổ nào đang trước. elements=true: thay OCR bằng cây phần tử rút gọn của app (Accessibility / UIA) – mỗi dòng #số role \"tên\" {khung}, " +
		"chính xác hơn OCR cho app có Accessibility; nói “click #12” → suggest_selector."}, s.describeScreen)
	addTool(s, KindScreen, &mcp.Tool{Name: "screenshot", Description: "Chụp màn hình / vùng / cửa sổ, trả ảnh (thu nhỏ) + vùng + tỷ lệ: " +
		"toạ độ chuột = area.x + px ảnh × scale (y tương tự). webTab: chụp một tab Chrome của app (khung nhìn trang, toạ độ trong trang = px ảnh × scale)."}, s.screenshot)
}

// area – vùng cần xem: cửa sổ khớp tên > vùng gửi lên > màn chính.
func (s *Server) area(in areaIn) (model.Rect, error) {
	if strings.TrimSpace(in.Window) != "" {
		ws, err := s.back.Windows()
		if err != nil {
			return model.Rect{}, err
		}
		best := model.RankWindows(ws, in.Window)
		switch len(best) {
		case 0:
			return model.Rect{}, fmt.Errorf("không thấy cửa sổ đang hiện nào khớp %q – describe_screen để xem danh sách", in.Window)
		case 1:
			if best[0].Title == aiview.HiddenTitle {
				return model.Rect{}, &aiview.HiddenErr{App: best[0].App}
			}
			return best[0].Box, nil
		}
		return model.Rect{}, fmt.Errorf("%d cửa sổ khớp %q, gửi window: \"#id\" để chọn: %s", len(best), in.Window, model.WindowList(best, 5))
	}
	if in.W > 0 && in.H > 0 {
		return model.Rect{X: in.X, Y: in.Y, W: in.W, H: in.H}, nil
	}
	for _, d := range s.back.Displays() {
		if d.Main {
			return d.Rect, nil
		}
	}
	return model.Rect{}, fmt.Errorf("không đọc được màn hình")
}

func (s *Server) screenshot(ctx context.Context, _ *mcp.CallToolRequest, in shotIn) (*mcp.CallToolResult, any, error) {
	s.idle.looked()
	s.back.NoteCapture()
	if t := strings.TrimSpace(in.WebTab); t != "" {
		return s.tabShot(ctx, t)
	}
	r, err := s.area(in.areaIn)
	if err != nil {
		return fail(err)
	}
	img, hidden, err := s.back.Capture(r)
	if err != nil {
		return fail(err)
	}
	out := map[string]any{"area": r}
	noteHidden(out, hidden)
	if in.Marks {
		var shown image.Image
		if shown, err = s.markImage(img, r, in.areaIn, in.App, out); err != nil {
			return fail(err)
		}
		img = shown
	}
	if in.Cursor {
		x, y := s.back.MousePosition()
		cur := map[string]any{"x": x, "y": y}
		var inside bool
		if img, inside = vision.DrawCursor(img, r, x, y); !inside {
			cur["outside"] = true // chuột ngoài vùng chụp – không vẽ
		}
		out["cursor"] = cur
	}
	c, w := pngContent(img)
	if c == nil {
		return fail(fmt.Errorf("không mã hoá được ảnh"))
	}
	out["imageWidth"], out["scale"] = w, float64(r.W)/float64(w)
	res, _, err := ok(out)
	if err != nil {
		return nil, nil, err
	}
	res.Content = append(res.Content, c)
	return res, nil, nil
}

// noteHidden – báo AI phần ảnh đã bị che để khỏi tưởng là lỗi chụp.
func noteHidden(out map[string]any, hidden []string) {
	if len(hidden) > 0 {
		out["hidden"] = hidden
	}
}

// tabShot – ảnh một tab Chrome của app (webTab "active" = tab đang hiện); chỉ trang http(s) như read_web_outline.
func (s *Server) tabShot(ctx context.Context, tab string) (*mcp.CallToolResult, any, error) {
	if tab == "active" {
		tab = ""
	}
	sh, err := s.back.TabShot(ctx, tab)
	if err != nil {
		return fail(err)
	}
	if !isWebURL(sh.URL) {
		return fail(errors.New("tab không phải trang http:// / https://"))
	}
	c, w := pngContent(sh.Image)
	if c == nil {
		return fail(fmt.Errorf("không mã hoá được ảnh"))
	}
	res, _, err := ok(map[string]any{"tab": sh.Tab, "url": sh.URL, "imageWidth": w, "scale": float64(sh.CSSWidth) / float64(w),
		"note": "toạ độ trong trang (CSS px, như webBackground / outline) = px ảnh × scale – không phải toạ độ chuột"})
	if err != nil {
		return nil, nil, err
	}
	res.Content = append(res.Content, c)
	return res, nil, nil
}

func (s *Server) describeScreen(_ context.Context, _ *mcp.CallToolRequest, in describeIn) (*mcp.CallToolResult, any, error) {
	s.idle.looked()
	s.back.NoteCapture()
	r, err := s.area(in.areaIn)
	if err != nil {
		return fail(err)
	}
	if in.Elements {
		return s.describeElements(in, r)
	}
	img, hidden, err := s.back.Capture(r)
	if err != nil {
		return fail(err)
	}
	read, err := s.back.ReadText(img)
	if err != nil {
		return fail(err)
	}
	k := vision.ImageScale(img, r)
	lines := make([]textLine, 0, min(len(read), maxLines))
	for _, l := range read[:min(len(read), maxLines)] {
		b := l.Box
		lines = append(lines, textLine{Text: l.Text, Box: model.Rect{X: r.X + int(float64(b.X)/k), Y: r.Y + int(float64(b.Y)/k),
			W: int(float64(b.W) / k), H: int(float64(b.H) / k)}})
	}
	out := map[string]any{"area": r, "lines": lines}
	noteHidden(out, hidden)
	if len(read) > maxLines {
		out["omittedLines"] = len(read) - maxLines
	}
	if ws, err := s.back.Windows(); err == nil {
		out["windows"] = ws[:min(len(ws), maxWindows)]
	}
	return ok(out)
}

type describeIn struct {
	areaIn
	Elements        bool   `json:"elements,omitempty" jsonschema:"đọc cây phần tử (Accessibility / UIA) thay vì OCR"`
	App             string `json:"app,omitempty" jsonschema:"với elements: tên app / bundle id (bỏ trống = cửa sổ của window, hoặc app trên cùng)"`
	InteractiveOnly bool   `json:"interactiveOnly,omitempty" jsonschema:"với elements: chỉ nút / ô nhập / liên kết… bấm gõ được"`
	Max             int    `json:"max,omitempty" jsonschema:"với elements: số dòng tối đa (mặc định 120)"`
	Find            string `json:"find,omitempty" jsonschema:"với elements: như find của read_web_outline"`
}
