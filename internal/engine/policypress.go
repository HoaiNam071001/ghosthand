package engine

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"slices"
	"time"

	"ghosthand/internal/browser"
	"ghosthand/internal/device"
	"ghosthand/internal/model"
	"ghosthand/internal/policy"
	"ghosthand/internal/risk"
	"ghosthand/internal/vision"
)

// Luật AI cho chuột / phím thật (70): xét sát lúc nhấn vì app đích, trang đang mở và nhãn nút chỉ biết khi đó.

const (
	labelReuse  = 500 * time.Millisecond // bấm lại cùng chỗ trong node trong khoảng này: nhãn cũ còn dùng được
	labelNearPx = 20
	stillPx     = 10 // kéo ngắn hơn: thực chất là một cú bấm
)

// checkPress – gọi sau khi chuột đã tới chỗ sắp nhấn: đúng cửa sổ, đúng luật. asked = vừa hỏi người dùng.
func (e *Engine) checkPress(ctx context.Context) (asked bool, err error) {
	if err := e.checkTarget(ctx); err != nil || e.guard.rules == nil {
		return false, err
	}
	r := e.guard.rules()
	a, err := e.pressAction(ctx, r)
	if err != nil {
		return false, err
	}
	if v := r.Decide(a); v.Do == policy.Deny {
		return e.decide(ctx, a, v, question{})
	}
	at := e.last
	q := question{what: classNames[a.Class], at: &at}
	if e.target.hit != nil {
		q.window = e.target.hit.Title
	}
	if !r.SkipRisky && a.Class != policy.Text && e.pressesOnce() { // Text: bấm vào ô để gõ, chữ gõ xét ở guardKeys
		if a.Risk, q.label = e.pressRisk(); q.label != "" {
			q.what += " “" + q.label + "”"
		}
	}
	return e.decide(ctx, a, r.Decide(a), q)
}

// checkPressApp – trước khi đưa cửa sổ dưới chuột lên: chỉ xét Cấm, chưa hỏi.
func (e *Engine) checkPressApp(ctx context.Context) error {
	if err := e.checkTarget(ctx); err != nil || e.guard.rules == nil {
		return err
	}
	r := e.guard.rules()
	a := policy.Action{Class: e.guard.class, OnApp: true, Apps: e.pressApps(r)}
	if v := r.Decide(a); v.Do == policy.Deny {
		_, err := e.decide(ctx, a, v, question{})
		return err
	}
	return nil
}

var classNames = map[policy.Class]string{policy.Click: "Bấm", policy.Drag: "Kéo chuột", policy.Scroll: "Cuộn", policy.Key: "Bấm phím", policy.Text: "Gõ chữ",
	policy.Window: "Đổi cửa sổ", policy.Open: "Mở", policy.URL: "Gọi mạng", policy.Shell: "Chạy lệnh", policy.File: "Ghi file", policy.Clipboard: "Dùng clipboard",
	policy.MCP: "Gọi tool MCP", policy.System: "Đổi thiết lập máy"}

// pressAction – cú bấm / kéo / cuộn sắp làm ở e.last.
func (e *Engine) pressAction(ctx context.Context, r policy.Rules) (policy.Action, error) {
	a := policy.Action{Class: e.guard.class, OnApp: true, Apps: e.pressApps(r)}
	if e.guard.web {
		a.Web, a.Host = true, e.guard.host
		return a, nil
	}
	if r.HasHostRules() && len(a.Apps) > 0 {
		a.Web, a.Host = e.pageIn(ctx, a.Apps[0])
	}
	return a, ctx.Err()
}

// pressApps – app dưới chuột, thêm app ở các điểm sẽ kéo qua, app mà biểu tượng Dock / thanh tác vụ mở.
func (e *Engine) pressApps(r policy.Rules) []policy.App {
	if !r.HasAppRules() && !r.HasHostRules() && e.target.hit == nil {
		return nil
	}
	t := e.target.hit
	if t == nil {
		return []policy.App{{}}
	}
	apps := []policy.App{appOf(*t)}
	if !r.HasAppRules() {
		return apps
	}
	if (t.System == device.SystemDock || t.System == device.SystemTaskbar) && e.target.probe.Label != nil {
		if name, ok := e.target.probe.Label(e.last.X, e.last.Y); ok && name != "" && policy.Match(slices.Concat(r.DenyApps, r.HideApps), policy.App{Name: name}) {
			apps = append(apps, policy.App{Name: name})
		}
	}
	for _, p := range e.guard.path {
		got, err := e.target.probe.Hit(p.X, p.Y)
		if err != nil {
			return append(apps, policy.App{})
		}
		apps = append(apps, appOf(got))
	}
	return apps
}

func appOf(t device.Target) policy.App { return policy.App{ID: t.AppID, Name: t.App} }

// pageIn – app là trình duyệt thì trang đang mở ở cửa sổ trên cùng của nó ("" = không đọc được).
func (e *Engine) pageIn(ctx context.Context, app policy.App) (web bool, host string) {
	b, isBrowser := browser.OfApp(app.ID, app.Name)
	if !isBrowser || b == "" {
		return isBrowser, ""
	}
	tabs, err := e.tabs.Tabs(ctx, b)
	if err != nil {
		return true, ""
	}
	if i := model.ActiveTab(tabs); i >= 0 {
		return true, policy.HostOf(tabs[i].URL)
	}
	return true, ""
}

// pressesOnce – thao tác là bấm vào một chỗ (kéo mà không đi đâu cũng là bấm).
func (e *Engine) pressesOnce() bool {
	switch e.guard.class {
	case policy.Scroll:
		return false
	case policy.Drag:
		for _, p := range e.guard.path {
			if !near(p, e.last, stillPx) {
				return false
			}
		}
	}
	return true
}

func near(a, b model.Point, d int) bool {
	return max(a.X-b.X, b.X-a.X) <= d && max(a.Y-b.Y, b.Y-a.Y) <= d
}

// pressRisk – mức của nút dưới chuột: tên phần tử theo trợ năng, chữ node tìm đã khớp, không có cả hai thì đọc chữ quanh chuột.
func (e *Engine) pressRisk() (risk.Level, string) {
	g := &e.guard
	win := uint64(0)
	if e.target.hit != nil {
		win = e.target.hit.WindowID
	}
	again := !g.seen.when.IsZero() && g.seen.window == win && near(g.seen.at, e.last, labelNearPx)
	if again && time.Since(g.seen.when) < labelReuse {
		return g.seen.level, g.seen.label
	}
	label, known := "", false
	if e.target.probe != nil && e.target.probe.Label != nil {
		label, known = e.target.probe.Label(e.last.X, e.last.Y)
	}
	level, _ := risk.Label(label)
	if h, _ := risk.Label(g.hint); g.hint != "" && level != risk.High && (!known || label != "" && h == risk.High) {
		level, label, known = h, g.hint, true
	}
	if !known { // đọc chữ chậm: bấm lại cùng chỗ thì dùng kết quả đã đọc
		if again {
			return g.seen.level, g.seen.label
		}
		label = e.textAt(e.last)
		level, _ = risk.Label(label)
		g.unknown = label == ""
	}
	g.seen = pressSeen{at: e.last, window: win, when: time.Now(), label: label, level: level}
	return level, label
}

// textAt – dòng chữ nằm ngay dưới điểm p.
func (e *Engine) textAt(p model.Point) string {
	area := e.around(p, 160, 48)
	img, err := e.scr.Capture(area)
	if err != nil {
		return ""
	}
	lines, err := e.ocr.ReadText(img)
	if err != nil || img.Bounds().Dx() == 0 {
		return ""
	}
	scale := float64(img.Bounds().Dx()) / float64(area.W) // Retina: ảnh lớn gấp đôi vùng chụp
	x, y := int(float64(p.X-area.X)*scale), int(float64(p.Y-area.Y)*scale)
	for _, l := range lines {
		if inRect(model.Point{X: x, Y: y}, l.Box) {
			return l.Text
		}
	}
	return ""
}

// around – khung w × h quanh p, dời vào trong màn chứa p.
func (e *Engine) around(p model.Point, w, h int) model.Rect {
	r := model.Rect{X: p.X - w/2, Y: p.Y - h/2, W: w, H: h}
	for _, d := range e.displays {
		if inRect(p, d) {
			r.X = max(d.X, min(r.X, d.X+d.W-w))
			r.Y = max(d.Y, min(r.Y, d.Y+d.H-h))
		}
	}
	return r
}

// pressShot – ảnh quanh chỗ sắp bấm: card cho người duyệt xem, thumb để so lại sau khi duyệt (nil: không chụp được, khỏi so).
type pressShot struct {
	card  string
	thumb *vision.Gray
}

func (e *Engine) shotAround(p model.Point) *pressShot {
	out := &pressShot{}
	if img, err := e.scr.Capture(e.around(p, 160, 120)); err == nil {
		g := vision.Thumb(img)
		out.thumb = &g
	}
	if img, err := e.scr.Capture(e.around(p, 320, 120)); err == nil {
		out.card = dataURL(img)
	}
	return out
}

func (a *pressShot) same(b *pressShot) bool {
	return a.thumb == nil || b.thumb == nil || vision.DiffPercent(*a.thumb, *b.thumb) <= approveDiffMax
}

func dataURL(img image.Image) string {
	var b bytes.Buffer
	if png.Encode(&b, img) != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
}

const typeSecret = "Gõ mật khẩu đã lưu vào ô không phải ô mật khẩu"

// guardKeys – trước khi gõ / bấm phím vào app đang ở trước.
func (e *Engine) guardKeys(ctx context.Context, class policy.Class, mods, keys []string, text string, protected bool) error {
	if e.guard.rules == nil || len(keys) == 0 && text == "" {
		return nil
	}
	r := e.guard.rules()
	front, err := device.Target{}, error(nil)
	if e.target.probe != nil {
		front, err = e.target.probe.Front()
	}
	a := policy.Action{Class: class, OnApp: true, Apps: []policy.App{appOf(front)}}
	switch {
	case e.guard.web:
		a.Web, a.Host = true, e.guard.host
	case r.HasHostRules():
		a.Web, a.Host = e.pageIn(ctx, a.Apps[0])
	}
	q := question{what: classNames[class], window: front.Title, text: text}
	if a.Risk = risk.Typing(front.App, text); e.guard.secret && !protected && !e.secretField() {
		a.Risk, q.what, q.secret = risk.High, typeSecret, true
	}
	for _, k := range keys {
		if risk.Keys(mods, k) == risk.High {
			a.Risk = risk.High
		}
	}
	if len(keys) > 0 {
		q.label = keysName(mods, keys)
		q.what += " " + q.label
	}
	asked, derr := e.decide(ctx, a, r.Decide(a), q)
	if derr != nil || !asked || err != nil {
		return derr
	}
	now, err := e.target.probe.Front() // duyệt bằng cách bấm vào thanh mini: app đích phải lên trước lại rồi mới gõ
	if err == nil && (now.PID != front.PID || now.Start != front.Start) {
		return &targetErr{want: front, got: now, typing: true}
	}
	return nil
}

// secretField – con trỏ đang ở ô mật khẩu.
func (e *Engine) secretField() bool {
	return e.entry != nil && e.entryMem.Resolve(e.entry()).State == device.EntryProtected
}
