package engine

import (
	"context"
	"image"
	"math"
	"slices"
	"time"

	"ghosthand/internal/device"
	"ghosthand/internal/model"
	"ghosthand/internal/vision"
)

// Tác dụng của thao tác (71, chỉ lượt AI – Options.WatchClicks): chụp + ghi cửa sổ, ô đang focus ngay trước khi nhấn / gõ, xong thì
// xem lại vài lần tới khi thấy có gì đổi. Node chuột "thành công" chỉ nghĩa là đã nhấn; StepResult.Effect nói có thấy tác dụng không.

// effectAt – các lúc xem lại, tính từ khi thao tác xong (ms).
var effectAt = []int{60, 150, 350, 800}

const (
	effectFullRuns = 5   // từ lần chạy thứ mấy của cùng node thì chỉ đo trong delayAfter – vòng lặp dài không bị chậm
	effectNearW    = 160 // vùng so quanh chỗ bấm
	effectNearH    = 120
	pressChanged   = 192 // phần đổi (điểm²) quanh chỗ bấm coi là có tác dụng: 1 % vùng so
	typeChanged    = 60  // như trên khi gõ chữ / phím: hơn một con trỏ chữ đang nháy
	stillChanged   = 20  // không quá mức này là đứng yên: con trỏ chữ (≈ 40) hiện ra vẫn chưa kết luận được gì
)

// effectWatch – trạng thái đo của node đang chạy.
type effectWatch struct {
	step   *model.Step // nil = node này không đo
	before *effectShot
	runs   map[string]int // id node → số lần đã đo
	clip   *PressClip     // ảnh nhỏ quanh chỗ bấm (pressclip.go)
}

// effectShot – màn hình ngay trước thao tác.
type effectShot struct {
	on     model.Rect // màn đã chụp
	screen vision.Gray
	area   model.Rect // vùng so kỹ; W = 0: không so được
	near   vision.Gray
	front  model.WindowInfo
	wins   []uint64 // cửa sổ của các app liên quan
	pids   []int
	entry  device.Entry
	clip   string

	clipArea model.Rect // khung ảnh nhỏ (pressclip.go)
}

// startEffect – đầu mỗi lần chạy node s.
func (e *Engine) startEffect(s model.Step) {
	e.fx.step, e.fx.before, e.fx.clip = nil, nil, nil
	if e.watchClicks && (mouseSteps[s.Type] || s.Type == model.StepText || s.Type == model.StepKey) {
		e.fx.step = &s
	}
}

// pressMark – ảnh trước node chuột s cho clickwatch.go.
func (w *effectWatch) pressMark(s model.Step) *clickMark {
	if w.step == nil || w.step.ID != s.ID || w.before == nil || !mouseSteps[s.Type] {
		return nil
	}
	return &clickMark{ref: s.Ref, thumb: w.before.screen}
}

// markEffect – gọi sát trước khi nhấn / gõ; chuột đã tới nơi nên nút đổi màu vì rê chuột không bị tính là tác dụng.
func (e *Engine) markEffect() {
	if e.fx.step == nil || e.fx.before != nil {
		return
	}
	b := &effectShot{entry: e.focusNow()}
	b.on = e.displayAt(e.effectCenter(b.entry))
	img, ws := e.glance(b.on)
	if img == nil {
		return
	}
	b.screen = vision.Thumb(img)
	e.clipBefore(img, b)
	if ws != nil {
		b.front, _ = foreground(ws)
		b.pids = []int{b.front.PID}
		if e.target.hit != nil {
			b.pids = append(b.pids, e.target.hit.PID)
		}
		b.wins = windowsOf(ws, b.pids)
	}
	if b.area = clipRect(e.effectArea(b), b.on); b.area.W > 0 {
		b.near = grayOf(img, b.on, b.area)
	}
	if copies(*e.fx.step) {
		b.clip, _ = e.clip.ReadText()
	}
	e.fx.before = b
}

// glance chụp màn on và đọc danh sách cửa sổ cùng lúc (mỗi việc cả trăm ms trên macOS); img nil = không chụp được.
func (e *Engine) glance(on model.Rect) (image.Image, []model.WindowInfo) {
	got := make(chan []model.WindowInfo, 1)
	go func() {
		ws, _ := e.wins.List()
		got <- ws
	}()
	img, err := e.scr.Capture(on)
	ws := <-got
	if err != nil {
		return nil, ws
	}
	return img, ws
}

// grayOf – phần area của ảnh img chụp màn on.
func grayOf(img image.Image, on, area model.Rect) vision.Gray {
	r := pixelsOf(img, on, area)
	if s, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	}); ok {
		return vision.ToGray(s.SubImage(r))
	}
	return vision.ToGray(img)
}

// pixelsOf – khung điểm ảnh của vùng area trong ảnh img chụp màn on (Retina: ảnh lớn hơn vùng chụp).
func pixelsOf(img image.Image, on, area model.Rect) image.Rectangle {
	b := img.Bounds()
	kx, ky := float64(b.Dx())/float64(on.W), float64(b.Dy())/float64(on.H)
	return image.Rect(int(float64(area.X-on.X)*kx), int(float64(area.Y-on.Y)*ky), int(float64(area.X-on.X+area.W)*kx), int(float64(area.Y-on.Y+area.H)*ky)).Add(b.Min)
}

// displayAt – màn chứa p; không rõ thì màn kịch bản đang dùng.
func (e *Engine) displayAt(p model.Point) model.Rect {
	for _, d := range e.displays {
		if inRect(p, d) {
			return d
		}
	}
	return e.searchArea(model.Step{SearchArea: "screen"})
}

func clipRect(r, in model.Rect) model.Rect {
	x, y := max(r.X, in.X), max(r.Y, in.Y)
	out := model.Rect{X: x, Y: y, W: min(r.X+r.W, in.X+in.W) - x, H: min(r.Y+r.H, in.Y+in.H) - y}
	if out.W <= 0 || out.H <= 0 {
		return model.Rect{}
	}
	return out
}

func (e *Engine) focusNow() device.Entry {
	if e.entry == nil {
		return device.Entry{}
	}
	return e.entryMem.Resolve(e.entry())
}

// effectCenter – điểm nằm trong màn cần chụp: chỗ bấm, ô đang focus.
func (e *Engine) effectCenter(en device.Entry) model.Point {
	if mouseSteps[e.fx.step.Type] || en.Box.W <= 0 {
		return e.last
	}
	return model.Point{X: en.Box.X + en.Box.W/2, Y: en.Box.Y + en.Box.H/2}
}

// effectArea – vùng so kỹ: quanh chỗ bấm; gõ thì ô đang focus, không biết ô thì cửa sổ trước. Ô mật khẩu: không so.
func (e *Engine) effectArea(b *effectShot) model.Rect {
	switch {
	case mouseSteps[e.fx.step.Type]:
		return e.around(e.last, effectNearW, effectNearH)
	case b.entry.State == device.EntryProtected:
		return model.Rect{}
	case b.entry.Box.W > 0:
		return b.entry.Box
	}
	return b.front.Box
}

// copies – node bấm phím chép / cắt: dấu hiệu là clipboard.
func copies(s model.Step) bool {
	return s.Type == model.StepKey && slices.Contains(s.Modifiers, shortcutMod()) && (slices.Contains(s.Keys, "c") || slices.Contains(s.Keys, "x"))
}

func windowsOf(ws []model.WindowInfo, pids []int) []uint64 {
	var out []uint64
	for _, w := range ws {
		if w.PID != selfPID && !w.Minimized && slices.Contains(pids, w.PID) {
			out = append(out, w.ID)
		}
	}
	slices.Sort(out)
	return out
}

// effectAfter – kết luận sau khi node s chạy xong; spent = ms đã chờ (trừ vào delayAfter). Lỗi chụp / bị dừng → nil.
func (e *Engine) effectAfter(ctx context.Context, s model.Step, out map[string]any, wait int) (eff *model.Effect, spent int) {
	if eff := webEffect(out); eff != nil && e.watchClicks {
		return eff, 0
	}
	b := e.fx.before
	if e.fx.step == nil || b == nil {
		return nil, 0
	}
	if e.fx.runs == nil {
		e.fx.runs = map[string]int{}
	}
	budget := effectAt[len(effectAt)-1]
	if e.fx.runs[s.ID]++; e.fx.runs[s.ID] > effectFullRuns {
		budget = min(budget, wait)
	}
	start := time.Now()
	least, last, looked, stillAll := math.MaxFloat64, 0.0, false, false
	for _, at := range effectAt {
		if at > budget {
			break
		}
		if Sleep(ctx, at-int(time.Since(start).Milliseconds())) != nil {
			return nil, 0
		}
		by, area, screen, ok := e.lookEffect(b)
		if len(by) > 0 {
			return &model.Effect{Verdict: model.EffectSeen, By: by, Pct: areaPct(area, b.area)}, sinceMs(start)
		}
		if looked = true; ok {
			least, last, stillAll = min(least, area), area, screen <= unchangedPct
		}
	}
	if !looked {
		return nil, 0
	}
	eff = &model.Effect{Verdict: model.EffectUnsure, Pct: areaPct(last, b.area)}
	still := last <= stillChanged || least <= stillChanged && last <= typeChanged // con trỏ chữ nháy: có lúc hiện lúc tắt
	if least != math.MaxFloat64 && still && stillAll && !copies(s) && budget == effectAt[len(effectAt)-1] {
		eff.Verdict = model.EffectNone
	}
	return eff, sinceMs(start)
}

func sinceMs(t time.Time) int { return int(time.Since(t).Milliseconds()) }

func areaPct(area float64, r model.Rect) float64 {
	if r.W <= 0 || area <= 0 {
		return 0
	}
	return math.Round(area*1000/float64(r.W*r.H)) / 10
}

// lookEffect – các dấu hiệu thấy lúc này, phần đổi (điểm²) của vùng so, % đổi cả màn; ok = so được ảnh.
func (e *Engine) lookEffect(b *effectShot) (by []string, area, screen float64, ok bool) {
	img, ws := e.glance(b.on)
	if ws != nil && len(b.pids) > 0 {
		f, _ := foreground(ws)
		if f.ID != b.front.ID || f.Title != b.front.Title || !slices.Equal(windowsOf(ws, b.pids), b.wins) {
			by = append(by, "window")
		}
	}
	now := e.focusNow()
	e.clipAfter(img, b, now)
	if now.State != device.EntryUnknown && b.entry.State != device.EntryUnknown && now != b.entry {
		by = append(by, "focus")
	}
	if copies(*e.fx.step) {
		if now, err := e.clip.ReadText(); err == nil && now != b.clip {
			by = append(by, "clipboard")
		}
	}
	if b.area.W <= 0 || img == nil {
		return by, 0, 0, false
	}
	area = vision.DiffPercent(b.near, grayOf(img, b.on, b.area)) / 100 * float64(b.area.W*b.area.H)
	enough := float64(pressChanged)
	if !mouseSteps[e.fx.step.Type] {
		enough = typeChanged
	}
	if area > enough {
		by = append(by, "pixels")
	}
	return by, area, vision.DiffPercent(b.screen, vision.Thumb(img)), true
}

// webEffect – node web tự biết trang có chuyển / mở tab mới không (webeffect.go); không thì không kết luận.
func webEffect(out map[string]any) *model.Effect {
	var by []string
	if v, _ := out["navigated"].(bool); v {
		by = append(by, "url")
	}
	if v, _ := out["popup"].(string); v != "" {
		by = append(by, "window")
	}
	if by == nil {
		return nil
	}
	return &model.Effect{Verdict: model.EffectSeen, By: by}
}
