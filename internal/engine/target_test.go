package engine

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"ghosthand/internal/device"
	"ghosthand/internal/device/devicetest"
	"ghosthand/internal/model"
	"ghosthand/internal/model/modeltest"
)

var (
	shop  = device.Target{WindowID: 10, PID: 5, Start: 100, App: "Safari", Title: "Cửa hàng", Box: model.Rect{X: 100, Y: 100, W: 800, H: 600}}
	popup = device.Target{WindowID: 99, PID: 8, Start: 50, App: "Thông báo", Box: model.Rect{X: 100, Y: 100, W: 300, H: 80}}
)

func with(t device.Target, mod func(*device.Target)) device.Target { mod(&t); return t }

func TestCompareTarget(t *testing.T) {
	dock := device.Target{WindowID: 2, PID: 3, App: "Dock", System: device.SystemDock}
	for name, c := range map[string]struct {
		pin, now device.Target
		want     targetVerdict
	}{
		"cùng cửa sổ":            {shop, shop, targetSame},
		"cửa sổ dời":             {shop, with(shop, func(t *device.Target) { t.Box.X += 50 }), targetMoved},
		"chỉ đổi cỡ":             {shop, with(shop, func(t *device.Target) { t.Box.W += 50 }), targetSame},
		"đổi tiêu đề":            {shop, with(shop, func(t *device.Target) { t.Title = "Giỏ" }), targetSame},
		"app khác":               {shop, popup, targetChanged},
		"PID dùng lại":           {shop, with(shop, func(t *device.Target) { t.Start = 900 }), targetChanged},
		"không rõ lúc bắt đầu":   {with(shop, func(t *device.Target) { t.Start = 0 }), shop, targetSame},
		"menu xổ cùng app":       {shop, with(shop, func(t *device.Target) { t.WindowID, t.Popup = 11, true }), targetSame},
		"dải không tên cùng app": {with(shop, func(t *device.Target) { t.Title = "" }), with(shop, func(t *device.Target) { t.WindowID, t.Title = 11, "" }), targetSame},
		"hộp thoại cùng app":     {shop, with(shop, func(t *device.Target) { t.WindowID = 11 }), targetChanged},
		"nhắm cả app":            {with(shop, func(t *device.Target) { t.WindowID = 0 }), with(shop, func(t *device.Target) { t.WindowID = 11 }), targetSame},
		"nhắm cả app, app khác":  {with(shop, func(t *device.Target) { t.WindowID = 0 }), popup, targetChanged},
		"Dock":                   {dock, dock, targetSame},
		"Dock đè lên cửa sổ":     {shop, dock, targetChanged},
	} {
		if got := compareTarget(c.pin, c.now); got != c.want {
			t.Errorf("%s: %v, cần %v", name, got, c.want)
		}
	}
}

// hits – bộ dò trả lần lượt các cửa sổ (hết thì lặp cái cuối); err ≠ nil thì luôn lỗi.
func hits(err error, seq ...device.Target) *device.TargetProbe {
	next := func() (device.Target, error) {
		if err != nil {
			return device.Target{}, err
		}
		t := seq[0]
		if len(seq) > 1 {
			seq = seq[1:]
		}
		return t, nil
	}
	return &device.TargetProbe{Hit: func(int, int) (device.Target, error) { return next() }, Front: next}
}

func checking(p *device.TargetProbe) func(*Engine) {
	return func(e *Engine) { e.target.probe, e.target.always = p, true }
}

func pressed(lines []string) bool {
	return slices.ContainsFunc(lines, func(l string) bool {
		return strings.HasPrefix(l, "click") || strings.HasPrefix(l, "down") || strings.HasPrefix(l, "toggle") && strings.HasSuffix(l, "true") || strings.HasPrefix(l, "scroll")
	})
}

func at(typ string, mod ...func(*model.Step)) model.Step {
	return modeltest.Step(typ, func(s *model.Step) {
		s.DelayAfter, s.CoordSpace = 0, "absolute"
		s.Points = []model.Point{{X: 300, Y: 300}, {X: 400, Y: 400}}
		for _, m := range mod {
			m(s)
		}
	})
}

func TestTargetChangedBeforePress(t *testing.T) {
	for _, typ := range []string{model.StepClick, model.StepDouble, model.StepHold, model.StepDrag, model.StepPath, model.StepScroll} {
		res, lines, _ := runEntry(t, at(typ), checking(hits(nil, shop, popup)))
		if res.Error == nil || res.Error.Code != model.ErrTargetChanged {
			t.Errorf("%s: %+v", typ, res.Error)
			continue
		}
		if pressed(lines) {
			t.Errorf("%s: vẫn bấm: %v", typ, lines)
		}
		if d := res.Error.Detail; d["got"].(map[string]any)["app"] != "Thông báo" || d["expected"].(map[string]any)["app"] != "Safari" {
			t.Errorf("%s: detail %v", typ, d)
		}
	}
}

func TestTargetOffKeepsOldBehaviour(t *testing.T) {
	for _, typ := range []string{model.StepClick, model.StepDouble, model.StepHold, model.StepDrag, model.StepPath, model.StepScroll} {
		_, plain, _ := runEntry(t, at(typ), func(*Engine) {})
		res, lines, _ := runEntry(t, at(typ), func(e *Engine) { e.target.probe = hits(nil, shop, popup) })
		if res.Status != model.StatusSuccess || !reflect.DeepEqual(plain, lines) || res.Output["hitApp"] != nil {
			t.Errorf("%s: khác lúc chưa có kiểm tra: %v / %v (%+v)", typ, plain, lines, res.Error)
		}
	}
}

func TestTargetUnavailableStillClicks(t *testing.T) {
	res, lines, _ := runEntry(t, at(model.StepClick), checking(hits(errors.New("không đọc được"))))
	if !pressed(lines) || res.Output["targetCheck"] != "unavailable" {
		t.Errorf("%v %v", lines, res.Output)
	}
}

func TestTargetSystemWarns(t *testing.T) {
	desk := device.Target{WindowID: 1, PID: 2, App: "Finder", System: device.SystemDesktop}
	res, lines, _ := runEntry(t, at(model.StepClick), checking(hits(nil, desk)))
	if w, _ := res.Output["warning"].(string); !pressed(lines) || !strings.Contains(w, "nền màn hình") || res.Output["hitApp"] != "Finder" {
		t.Errorf("%v %v", lines, res.Output)
	}
}

func TestTargetFoundWindowMoves(t *testing.T) {
	moved := with(shop, func(t *device.Target) { t.Box.X += 50 })
	click := func(e *Engine) {
		e.target.found = map[string]targetPin{"tim": {shop, true}}
		e.byID["tim"] = model.Step{ID: "tim", Ref: "n9"}
	}
	step := at(model.StepClick)
	// điểm lấy từ node tìm: cửa sổ dời thì bấm chỗ mới
	run := func(typ string, p *device.TargetProbe) (error, []string, *Engine) {
		in := &devicetest.FakeInput{}
		e := newEngine(in, model.Script{}, nil)
		e.byID = map[string]model.Step{}
		checking(p)(e)
		click(e)
		s := step
		s.Type = typ
		s.Points = []model.Point{{X: 300, Y: 300, XVar: "{{n9.output.x}}"}, {X: 400, Y: 400}}
		e.setTarget(s)
		s.Points[0].XVar = "" // như sau khi thay biến
		return e.doStep(t.Context(), s), in.Lines(), e
	}
	err, lines, e := run(model.StepClick, hits(nil, moved))
	if err != nil || e.last != (model.Point{X: 350, Y: 300}) || !pressed(lines) {
		t.Errorf("phải bấm ở chỗ mới: %v %v %v", err, e.last, lines)
	}
	// kéo: điểm thả không dời theo được
	if err, lines, _ := run(model.StepDrag, hits(nil, moved)); errCode(err) != model.ErrTargetChanged || pressed(lines) {
		t.Errorf("kéo khi cửa sổ dời: %v %v", err, lines)
	}
	// toạ độ cứng: dời thì vẫn bấm đúng điểm đã ghi
	res, _, _ := runEntry(t, step, checking(hits(nil, shop, moved)))
	if res.Status != model.StatusSuccess || res.Output["x"] != 300 {
		t.Errorf("toạ độ cứng: %+v %v", res.Error, res.Output)
	}
}

// slowType – mỗi ký tự 20 ms như gõ thật, để nhịp kiểm 100 ms có lúc chạy.
type slowType struct{ *devicetest.FakeInput }

func (s slowType) TypeStr(c string) error {
	time.Sleep(20 * time.Millisecond)
	return s.FakeInput.TypeStr(c)
}

func TestTargetTypingStops(t *testing.T) {
	n := 0
	p := &device.TargetProbe{Front: func() (device.Target, error) {
		if n++; n > 3 {
			return popup, nil
		}
		return shop, nil
	}}
	res, lines, _ := runEntry(t, text(strings.Repeat("a", 40)), func(e *Engine) {
		checking(p)(e)
		e.in = slowType{e.in.(*devicetest.FakeInput)}
	})
	if res.Error == nil || res.Error.Code != model.ErrTargetChanged {
		t.Fatalf("%+v", res.Error)
	}
	if typed := res.Error.Detail["typed"].(int); typed == 0 || typed >= 40 || typed != len(lines) {
		t.Errorf("typed %d, gõ %d", typed, len(lines))
	}
}

func TestPasteLines(t *testing.T) {
	for in, paste := range map[string]bool{"a\nb": true, "ab\n": false, "ab": false} {
		res, lines, _ := runEntry(t, text(in), func(e *Engine) { e.pasteLines = true })
		if got := res.Output["newline"] == "paste"; got != paste || slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, "type") }) == paste {
			t.Errorf("%q: %v %v", in, res.Output, lines)
		}
	}
	res, _, _ := runEntry(t, text("a\nb", func(s *model.Step) { s.TypeMode = model.TypeKeys }), func(e *Engine) { e.pasteLines = true })
	if res.Output["newline"] != nil {
		t.Error("node chọn rõ Gõ phím thì giữ nguyên")
	}
}

func TestElevatedTarget(t *testing.T) {
	admin := with(shop, func(t *device.Target) { t.Elevated = true })
	for _, s := range []model.Step{at(model.StepClick), text("a"), keys(nil, "a")} {
		res, lines, _ := runEntry(t, s, func(e *Engine) { e.target.probe, e.target.elevate = hits(nil, admin), true })
		if res.Error == nil || res.Error.Code != model.ErrElevated || pressed(lines) {
			t.Errorf("%s: %+v %v", s.Type, res.Error, lines)
		}
	}
}

// coordSpace window (66 C4): điểm tính từ góc cửa sổ, cửa sổ bị che thì đưa lên trước.
func TestCoordSpaceWindow(t *testing.T) {
	wins := &devicetest.FakeWindows{Wins: []model.WindowInfo{
		{ID: 1, App: "Notes", Title: "Ghi chú", PID: 2, Box: model.Rect{W: 500, H: 500}, Front: true},
		{ID: 9, App: "Safari", PID: 5, Box: model.Rect{X: 100, Y: 100, W: 800, H: 40}}, // dải tab lúc toàn màn hình: không tên
		{ID: 10, App: "Safari", Title: "Cửa hàng", PID: 5, Box: shop.Box},
	}}
	step := func(app string) model.Step {
		return at(model.StepClick, func(s *model.Step) { s.CoordSpace, s.WinApp = "window", app })
	}
	res, lines, _ := runEntry(t, step("Safari"), func(e *Engine) { e.wins = wins; checking(hits(nil, shop))(e) })
	if res.Status != model.StatusSuccess || res.Output["x"] != 400 || res.Output["y"] != 400 || !slices.Contains(wins.Log, "focus 10") {
		t.Errorf("%+v %v %v %v", res.Error, res.Output, wins.Log, lines)
	}
	// cửa sổ khác đang nằm ở chỗ đó → không bấm
	res, lines, _ = runEntry(t, step("Safari"), func(e *Engine) { e.wins = wins; checking(hits(nil, popup))(e) })
	if res.Error == nil || res.Error.Code != model.ErrTargetChanged || pressed(lines) {
		t.Errorf("%+v %v", res.Error, lines)
	}
	res, lines, _ = runEntry(t, step("Word"), func(e *Engine) { e.wins = wins })
	if res.Error == nil || res.Error.Code != model.ErrNotFound || len(lines) > 0 {
		t.Errorf("%+v %v", res.Error, lines)
	}
}
