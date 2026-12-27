// Package aiview – phần màn hình AI được nhìn (70 C3): cửa sổ của app người dùng ẩn (policy.Rules.HideApps) bị tô đen trong mọi
// ảnh, không đọc được phần tử, tiêu đề thay bằng "(ẩn)". Bọc device.Screen / Windows / ElementReader nên tool MCP và engine của
// lượt AI dùng chung một chỗ chặn; che ngay lúc chụp nên ảnh lưu lịch sử cũng đã che.
package aiview

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"slices"
	"strings"

	"ghosthand/internal/device"
	"ghosthand/internal/element"
	"ghosthand/internal/model"
	"ghosthand/internal/policy"
	"ghosthand/internal/vision"
)

// View – mắt của AI. Trường nil = thiết bị thật.
type View struct {
	Rules   func() policy.Rules
	Screen  device.Screen
	Windows device.Windows
	Apps    device.Apps
	Elems   device.ElementReader
	// Shot – chụp vùng r bỏ hẳn các cửa sổ của pids khi hệ điều hành làm được (macOS 14+); nil = device.CaptureWithout.
	Shot func(r model.Rect, pids []int) (image.Image, error)
}

// New – View trên thiết bị thật.
func New(rules func() policy.Rules) View {
	return View{Rules: rules, Screen: device.RobotgoScreen{}, Windows: device.SystemWindows{}, Apps: device.SystemApps{}, Elems: device.SystemElements{}, Shot: device.CaptureWithout}
}

// HiddenTitle – tiêu đề thay cho cửa sổ của app bị ẩn; AI vẫn cần biết có cửa sổ che chỗ đó.
const HiddenTitle = "(ẩn)"

// HiddenErr – xin nhìn đích danh app người dùng đã ẩn (StepError code policy_denied).
type HiddenErr struct{ App string }

func (e *HiddenErr) Error() string {
	return fmt.Sprintf("người dùng không cho AI nhìn %s – đừng thử cách khác, báo người dùng (họ sửa ở Cài đặt → AI → Giới hạn AI)", e.App)
}

// hidden – các app đang bị ẩn; nil khi không có luật.
func (v View) hidden() []policy.App { return v.Rules().HideApps }

func isHidden(list []policy.App, w model.WindowInfo) bool {
	return policy.Match(list, policy.App{ID: w.AppID, Name: w.App})
}

// boxes – phần nhìn thấy được của các cửa sổ bị ẩn; pids – mọi tiến trình của các app đó.
func (v View) boxes(list []policy.App) (boxes []model.Rect, pids []int, err error) {
	wins, err := v.Windows.List()
	if err != nil {
		return nil, nil, fmt.Errorf("không biết cửa sổ nào phải che nên không chụp: %w", err)
	}
	apps, err := v.Apps.List()
	if err != nil {
		return nil, nil, fmt.Errorf("không biết app nào phải che nên không chụp: %w", err)
	}
	for _, a := range apps {
		if policy.Match(list, policy.App{ID: a.ID, Name: a.Name}) {
			pids = append(pids, a.PID)
		}
	}
	var above []model.Rect
	for _, w := range wins {
		switch {
		case w.Minimized:
		case isHidden(list, w):
			boxes = append(boxes, visible(w.Box, above)...)
		case w.PID != os.Getpid(): // cửa sổ của app này có thể trong suốt – không coi là che được gì
			above = append(above, w.Box)
		}
	}
	return boxes, pids, nil
}

// visible – các phần của box không bị khung nào trong above che.
func visible(box model.Rect, above []model.Rect) []model.Rect {
	left := []model.Rect{box}
	for _, a := range above {
		var next []model.Rect
		for _, r := range left {
			next = append(next, cut(r, a)...)
		}
		left = next
	}
	return left
}

// cut – r bỏ phần nằm trong a (tối đa 4 mảnh).
func cut(r, a model.Rect) []model.Rect {
	x1, y1 := max(r.X, a.X), max(r.Y, a.Y)
	x2, y2 := min(r.X+r.W, a.X+a.W), min(r.Y+r.H, a.Y+a.H)
	if x1 >= x2 || y1 >= y2 {
		return []model.Rect{r}
	}
	var out []model.Rect
	add := func(p model.Rect) {
		if p.W > 0 && p.H > 0 {
			out = append(out, p)
		}
	}
	add(model.Rect{X: r.X, Y: r.Y, W: r.W, H: y1 - r.Y})
	add(model.Rect{X: r.X, Y: y2, W: r.W, H: r.Y + r.H - y2})
	add(model.Rect{X: r.X, Y: y1, W: x1 - r.X, H: y2 - y1})
	add(model.Rect{X: x2, Y: y1, W: r.X + r.W - x2, H: y2 - y1})
	return out
}

// HiddenPIDs – tiến trình của app bị ẩn đang có cửa sổ trên màn hình (bộ quay video loại chúng khỏi hình).
func (v View) HiddenPIDs() ([]int, error) {
	list := v.hidden()
	if len(list) == 0 {
		return nil, nil
	}
	wins, err := v.Windows.List()
	if err != nil {
		return nil, err
	}
	var pids []int
	for _, w := range wins {
		if !w.Minimized && isHidden(list, w) && !slices.Contains(pids, w.PID) {
			pids = append(pids, w.PID)
		}
	}
	return pids, nil
}

// Capture chụp vùng r; masked = có phần bị tô đen.
func (v View) Capture(r model.Rect) (img image.Image, masked bool, err error) {
	list := v.hidden()
	if len(list) == 0 {
		img, err = v.Screen.Capture(r)
		return img, false, err
	}
	boxes, pids, err := v.boxes(list)
	if err != nil {
		return nil, false, err
	}
	if len(pids) == 0 && len(boxes) == 0 {
		img, err = v.Screen.Capture(r)
		return img, false, err
	}
	if img, err = v.Shot(r, pids); err != nil {
		return nil, false, err
	}
	img, masked = vision.Redact(img, r, boxes)
	return img, masked, nil
}

// List – các cửa sổ, tiêu đề của app bị ẩn thay bằng HiddenTitle.
func (v View) List() ([]model.WindowInfo, error) {
	wins, err := v.Windows.List()
	list := v.hidden()
	if err != nil || len(list) == 0 {
		return wins, err
	}
	out := make([]model.WindowInfo, len(wins))
	for i, w := range wins {
		if isHidden(list, w) {
			w.Title = HiddenTitle
		}
		out[i] = w
	}
	return out, nil
}

// checkApp – app (tên / bundle id / tiêu đề; "" = cửa sổ trên cùng) có đang bị ẩn không.
func (v View) checkApp(app string) error {
	list := v.hidden()
	if len(list) == 0 {
		return nil
	}
	wins, err := v.Windows.List()
	if err != nil {
		return err
	}
	for _, w := range wins {
		if w.Minimized || w.PID == os.Getpid() {
			continue
		}
		if app == "" {
			if isHidden(list, w) {
				return &HiddenErr{w.App}
			}
			return nil
		}
		same, _ := model.MatchApp(w.App, w.AppID, app, model.MatchContains)
		if (same || strings.Contains(strings.ToLower(w.Title), strings.ToLower(app))) && isHidden(list, w) {
			return &HiddenErr{w.App}
		}
	}
	return nil
}

// AsScreen, AsWindows, AsElements – cho engine của lượt AI.
func (v View) AsScreen() device.Screen          { return screen{v} }
func (v View) AsWindows() device.Windows        { return windows{v.Windows, v} }
func (v View) AsElements() device.ElementReader { return elements{v} }

type screen struct{ v View }

func (s screen) Capture(r model.Rect) (image.Image, error) {
	img, _, err := s.v.Capture(r)
	return img, err
}
func (s screen) DPIScale(r model.Rect) float64 { return s.v.Screen.DPIScale(r) }

func (s screen) Pixel(x, y int) (color.RGBA, error) {
	if list := s.v.hidden(); len(list) > 0 {
		boxes, _, err := s.v.boxes(list)
		if err != nil {
			return color.RGBA{}, err
		}
		for _, b := range boxes {
			if x >= b.X && y >= b.Y && x < b.X+b.W && y < b.Y+b.H {
				return color.RGBA{A: 255}, nil
			}
		}
	}
	return s.v.Screen.Pixel(x, y)
}

type windows struct {
	device.Windows
	v View
}

func (w windows) List() ([]model.WindowInfo, error) { return w.v.List() }

type elements struct{ v View }

func (e elements) Elements(app string) ([]element.Node, error) {
	if err := e.v.checkApp(app); err != nil {
		return nil, err
	}
	return e.v.Elems.Elements(app)
}

func (e elements) ScrollTo(app string, index int) error {
	if err := e.v.checkApp(app); err != nil {
		return err
	}
	return e.v.Elems.ScrollTo(app, index)
}

func (e elements) Act(app string, index int, act, value string) error {
	if err := e.v.checkApp(app); err != nil {
		return err
	}
	return e.v.Elems.Act(app, index, act, value)
}

func (e elements) DocTexts(app string, indices []int, selection bool) ([]string, error) {
	if err := e.v.checkApp(app); err != nil {
		return nil, err
	}
	return e.v.Elems.DocTexts(app, indices, selection)
}
