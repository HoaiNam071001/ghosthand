package engine

import (
	"context"
	"image"
	"image/color"
	"image/draw"
	"slices"
	"sync"
	"testing"
	"time"

	"ghosthand/internal/device"
	"ghosthand/internal/device/devicetest"
	"ghosthand/internal/model"
	"ghosthand/internal/model/modeltest"
	"ghosthand/internal/script/scripttest"
)

// liveScreen – màn hình giả vẽ lại mỗi lần chụp: paint nhận lần chụp thứ mấy + đã bấm / gõ xong bao lâu (< 0 = chưa).
type liveScreen struct {
	fakeScreen
	in    *devicetest.FakeInput
	mu    sync.Mutex
	did   time.Time
	paint func(since time.Duration, rect func(r model.Rect, c color.Color))
}

func (f *liveScreen) Capture(r model.Rect) (image.Image, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.did.IsZero() && slices.ContainsFunc(f.in.Lines(), func(l string) bool { return l == "click left false" || l == "type z" }) {
		f.did = time.Now()
	}
	since := time.Duration(-1)
	if !f.did.IsZero() {
		since = time.Since(f.did)
	}
	img := image.NewRGBA(image.Rect(0, 0, r.W, r.H))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	f.paint(since, func(q model.Rect, c color.Color) {
		draw.Draw(img, image.Rect(q.X-r.X, q.Y-r.Y, q.X-r.X+q.W, q.Y-r.Y+q.H), image.NewUniform(c), image.Point{}, draw.Src)
	})
	return img, nil
}

var fxScreen = model.Rect{W: 1000, H: 800}

// runEffect chạy một node trên màn hình giả, trả kết quả node.
func runEffect(t *testing.T, s model.Step, paint func(since time.Duration, rect func(model.Rect, color.Color)), mod func(*Engine)) model.StepResult {
	t.Helper()
	in := &devicetest.FakeInput{}
	e := newEngine(in, scripttest.Linear(model.Script{Loops: 1, Steps: []model.Step{s}}), nil)
	e.scr, e.watchClicks, e.screen, e.displays = &liveScreen{in: in, paint: paint}, true, fxScreen, []model.Rect{fxScreen}
	e.wins = &devicetest.FakeWindows{Wins: []model.WindowInfo{{ID: 1, PID: 77, App: "Notes", Title: "Ghi chú", Front: true, Box: model.Rect{X: 100, Y: 100, W: 600, H: 400}}}}
	if mod != nil {
		mod(e)
	}
	var res model.StepResult
	e.onNode = func(r model.StepResult) { res = r }
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	return res
}

func clickAt(x, y int) model.Step {
	return modeltest.Step(model.StepClick, func(s *model.Step) {
		s.Points, s.DelayAfter = []model.Point{{X: x, Y: y}}, 0
	})
}

var (
	btn   = model.Rect{X: 260, Y: 280, W: 80, H: 40}
	blue  = color.RGBA{40, 90, 230, 255}
	still = func(time.Duration, func(model.Rect, color.Color)) {}
)

func TestEffectOfClick(t *testing.T) {
	t.Parallel()
	pt := clickAt(300, 300)
	for name, c := range map[string]struct {
		paint   func(since time.Duration, rect func(model.Rect, color.Color))
		verdict string
		by      []string
	}{
		"đứng yên": {still, model.EffectNone, nil},
		"nút đổi màu": {func(since time.Duration, rect func(model.Rect, color.Color)) {
			if since >= 0 {
				rect(btn, blue)
			}
		}, model.EffectSeen, []string{"pixels"}},
		"đổi muộn": {func(since time.Duration, rect func(model.Rect, color.Color)) {
			if since > 250*time.Millisecond {
				rect(btn, blue)
			}
		}, model.EffectSeen, []string{"pixels"}},
		"video ở góc khác": {func(since time.Duration, rect func(model.Rect, color.Color)) {
			rect(model.Rect{X: 700, Y: 500, W: 300, H: 200}, color.Gray{uint8(100 + time.Now().UnixMilli()*7%150)})
			if since >= 0 {
				rect(model.Rect{X: 700, Y: 500, W: 300, H: 200}, color.Black)
			}
		}, model.EffectUnsure, nil},
		"con trỏ chữ hiện ra": {func(since time.Duration, rect func(model.Rect, color.Color)) {
			if since >= 0 {
				rect(model.Rect{X: 300, Y: 290, W: 2, H: 20}, color.Black)
			}
		}, model.EffectUnsure, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			res := runEffect(t, pt, c.paint, nil)
			if res.Effect == nil || res.Effect.Verdict != c.verdict || !slices.Equal(res.Effect.By, c.by) {
				t.Errorf("%+v, cần %s %v", res.Effect, c.verdict, c.by)
			}
		})
	}
}

// Nút đổi màu ngay khi chuột rê tới rồi đứng yên: không phải tác dụng của cú bấm.
func TestEffectIgnoresHover(t *testing.T) {
	t.Parallel()
	in := &devicetest.FakeInput{}
	res := runEffect(t, clickAt(300, 300), func(_ time.Duration, rect func(model.Rect, color.Color)) {
		if len(in.Lines()) > 0 {
			rect(btn, blue)
		}
	}, func(e *Engine) {
		e.in = in
		e.scr.(*liveScreen).in = in
	})
	if res.Effect == nil || res.Effect.Verdict != model.EffectNone {
		t.Errorf("%+v", res.Effect)
	}
}

// Cửa sổ mới hiện sau 200 ms: thấy là thôi chờ, và phần đã chờ trừ vào delayAfter.
func TestEffectSeesWindow(t *testing.T) {
	t.Parallel()
	s := clickAt(300, 300)
	s.DelayAfter = 400
	var scr *liveScreen
	start := time.Now()
	res := runEffect(t, s, still, func(e *Engine) {
		scr = e.scr.(*liveScreen)
		e.wins = lateWindow{&devicetest.FakeWindows{Wins: []model.WindowInfo{{ID: 1, PID: 77, App: "Notes", Title: "Ghi chú", Front: true}}}, scr}
	})
	if res.Effect == nil || res.Effect.Verdict != model.EffectSeen || !slices.Contains(res.Effect.By, "window") {
		t.Fatalf("%+v", res.Effect)
	}
	if d := time.Since(start); res.DurationMs > 700 || d > 700*time.Millisecond {
		t.Errorf("node %d ms, cả lượt %v", res.DurationMs, d)
	}
}

// lateWindow – 200 ms sau cú bấm thì hiện thêm một hộp thoại.
type lateWindow struct {
	*devicetest.FakeWindows
	scr *liveScreen
}

func (w lateWindow) List() ([]model.WindowInfo, error) {
	ws, err := w.FakeWindows.List()
	w.scr.mu.Lock()
	defer w.scr.mu.Unlock()
	if !w.scr.did.IsZero() && time.Since(w.scr.did) > 200*time.Millisecond {
		ws[0].Front = false
		ws = append([]model.WindowInfo{{ID: 2, PID: 77, App: "Notes", Title: "Lưu?", Front: true}}, ws...)
	}
	return ws, err
}

func TestEffectOfTyping(t *testing.T) {
	t.Parallel()
	typ := modeltest.Step(model.StepText, func(s *model.Step) { s.Text, s.DelayAfter = "z", 0 })
	field := device.Entry{State: device.EntryClear, PID: 77, Box: model.Rect{X: 200, Y: 200, W: 300, H: 30}}
	probe := func(en device.Entry) func(*Engine) {
		return func(e *Engine) { e.entry = func() device.Entry { return en } }
	}
	typed := func(since time.Duration, rect func(model.Rect, color.Color)) {
		if since >= 0 {
			rect(model.Rect{X: 205, Y: 205, W: 12, H: 14}, color.Black)
		}
	}
	if res := runEffect(t, typ, typed, probe(field)); res.Effect == nil || res.Effect.Verdict != model.EffectSeen {
		t.Errorf("chữ hiện trong ô: %+v", res.Effect)
	}
	if res := runEffect(t, typ, still, probe(field)); res.Effect == nil || res.Effect.Verdict != model.EffectNone {
		t.Errorf("không chữ nào hiện: %+v", res.Effect)
	}
	blink := func(_ time.Duration, rect func(model.Rect, color.Color)) {
		if time.Now().UnixMilli()/100%2 == 0 {
			rect(model.Rect{X: 205, Y: 205, W: 2, H: 20}, color.Black)
		}
	}
	if res := runEffect(t, typ, blink, probe(field)); res.Effect == nil || res.Effect.Verdict == model.EffectSeen {
		t.Errorf("con trỏ nháy: %+v", res.Effect)
	}
	secret := field
	secret.State = device.EntryProtected
	res := runEffect(t, typ, still, func(e *Engine) {
		probe(secret)(e)
		e.secretEntry, e.rv.secrets = true, map[string]string{}
		e.sc.Steps[0].Text = "z"
		e.entrySecret = true
		e.entry = func() device.Entry { // chỉ lần đo thấy ô mật khẩu; phần chặn gõ có test riêng
			if e.fx.before == nil && len(e.in.(*devicetest.FakeInput).Lines()) == 0 && e.fx.step != nil {
				return secret
			}
			return device.Entry{}
		}
	})
	if res.Effect == nil || res.Effect.Verdict != model.EffectUnsure || res.Effect.Pct != 0 {
		t.Errorf("ô mật khẩu: %+v", res.Effect)
	}
}

func TestEffectOfCopy(t *testing.T) {
	t.Parallel()
	s := modeltest.Step(model.StepKey, func(s *model.Step) { s.Keys, s.Modifiers, s.DelayAfter = []string{"c"}, []string{shortcutMod()}, 0 })
	clip := &devicetest.FakeClipboard{Text: "cũ"}
	if res := runEffect(t, s, still, func(e *Engine) { e.clip = clip }); res.Effect == nil || res.Effect.Verdict != model.EffectUnsure {
		t.Errorf("chép lại đúng chữ cũ: %+v", res.Effect)
	}
	res := runEffect(t, s, func(time.Duration, func(model.Rect, color.Color)) {}, func(e *Engine) {
		e.clip = &changingClip{FakeClipboard: clip, e: e}
	})
	if res.Effect == nil || !slices.Equal(res.Effect.By, []string{"clipboard"}) {
		t.Errorf("clipboard đổi: %+v", res.Effect)
	}
}

type changingClip struct {
	*devicetest.FakeClipboard
	e *Engine
}

func (c *changingClip) ReadText() (string, error) {
	if len(c.e.in.(*devicetest.FakeInput).Lines()) > 0 {
		return "mới", nil
	}
	return "cũ", nil
}

// Vòng lặp dài: sau vài lần thì không chờ thêm quá delayAfter; lượt người dùng tự chạy thì không đo.
func TestEffectDoesNotSlowLoops(t *testing.T) {
	t.Parallel()
	in := &devicetest.FakeInput{}
	e := newEngine(in, scripttest.Linear(model.Script{Loops: 12, Steps: []model.Step{clickAt(300, 300)}}), nil)
	e.scr, e.watchClicks, e.screen, e.displays = &liveScreen{in: in, paint: still}, true, fxScreen, []model.Rect{fxScreen}
	e.wins = &devicetest.FakeWindows{}
	measured := 0
	e.onNode = func(r model.StepResult) {
		if r.Effect != nil {
			measured++
		}
	}
	start := time.Now()
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); measured != effectFullRuns || d > 6*time.Second {
		t.Errorf("đo %d lần, mất %v", measured, d)
	}
	if res := runEffect(t, clickAt(300, 300), still, func(e *Engine) { e.watchClicks = false }); res.Effect != nil {
		t.Errorf("lượt người dùng: %+v", res.Effect)
	}
}

// Ảnh nhỏ quanh chỗ bấm (76 C6): trước là nút xanh, sau là nút đã đổi màu; gõ chữ hoặc bấm vào ô mật khẩu thì không có ảnh.
func TestPressClip(t *testing.T) {
	t.Parallel()
	red := color.RGBA{230, 40, 40, 255}
	paint := func(since time.Duration, rect func(model.Rect, color.Color)) {
		if since < 0 {
			rect(btn, blue)
		} else {
			rect(btn, red)
		}
	}
	run := func(s model.Step, entry func() device.Entry) *PressClip {
		in := &devicetest.FakeInput{}
		e := newEngine(in, scripttest.Linear(model.Script{Loops: 1, Steps: []model.Step{s}}), nil)
		e.scr, e.watchClicks, e.pressClips, e.screen, e.displays = &liveScreen{in: in, paint: paint}, true, true, fxScreen, []model.Rect{fxScreen}
		e.wins, e.entry = &devicetest.FakeWindows{}, entry
		var clip *PressClip
		e.onNode = func(model.StepResult) { clip = e.PressClip() }
		if err := e.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		if e.PressClip() != nil {
			t.Error("ảnh của node trước còn lại cho node sau")
		}
		return clip
	}
	c := run(clickAt(300, 300), nil)
	if c == nil || c.After == nil || c.Size.W != clipW || c.Size.H != clipH {
		t.Fatalf("%+v", c)
	}
	if got := c.Before.At(c.At.X, c.At.Y); got != blue {
		t.Errorf("ảnh trước, tại chỗ bấm: %v", got)
	}
	if got := c.After.At(c.At.X, c.At.Y); got != red {
		t.Errorf("ảnh sau: %v", got)
	}
	if c = run(clickAt(5, 5), nil); c == nil || c.At.X != 5 || c.At.Y != 5 {
		t.Errorf("sát mép màn hình: %+v", c)
	}
	if c = run(modeltest.Step(model.StepText, func(s *model.Step) { s.Text = "z" }), nil); c != nil {
		t.Error("gõ chữ không được có ảnh")
	}
	asks := 0
	if c = run(clickAt(300, 300), func() device.Entry {
		if asks++; asks == 1 {
			return device.Entry{State: device.EntryClear, PID: 1}
		}
		return device.Entry{State: device.EntryProtected, PID: 1}
	}); c != nil {
		t.Error("bấm vào ô mật khẩu không được có ảnh")
	}
}
