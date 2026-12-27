package engine

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"ghosthand/internal/device"
	"ghosthand/internal/device/devicetest"
	"ghosthand/internal/element"
	"ghosthand/internal/model"
	"ghosthand/internal/model/modeltest"
	"ghosthand/internal/script/scripttest"
	"ghosthand/internal/web"
)

// probeAt – ô nhận phím là ô thường ở n lần dò đầu, sau đó là ô mật khẩu.
func probeAt(n int) device.EntryProbe {
	return func() device.Entry {
		if n--; n >= 0 {
			return device.Entry{State: device.EntryClear, App: "Safari", PID: 7}
		}
		return device.Entry{State: device.EntryProtected, App: "Safari", PID: 7}
	}
}

func probe(s device.EntryState) device.EntryProbe {
	return func() device.Entry { return device.Entry{State: s, App: "Safari", PID: 7} }
}

func answer(a string) Asker {
	return func(context.Context, AskQuestion) (AskAnswer, error) { return AskAnswer{Answer: a}, nil }
}

// runEntry chạy một node với bộ dò p; trả kết quả node + thao tác đã gửi ra bàn phím.
func runEntry(t *testing.T, s model.Step, mod func(*Engine)) (model.StepResult, []string, *Engine) {
	t.Helper()
	in := &devicetest.FakeInput{}
	e := newEngine(in, scripttest.Linear(model.Script{Loops: 1, Steps: []model.Step{s}}), nil)
	e.clip = &devicetest.FakeClipboard{Text: "cũ"}
	e.wins = &devicetest.FakeWindows{Wins: []model.WindowInfo{{ID: 90, PID: 90, App: "Khác", Title: "Khác", Front: true}}} // không đọc cửa sổ thật của máy
	mod(e)
	var res model.StepResult
	e.onNode = func(r model.StepResult) { res = r }
	_ = e.Run(context.Background())
	return res, in.Lines(), e
}

func text(s string, mod ...func(*model.Step)) model.Step {
	return modeltest.Step(model.StepText, func(st *model.Step) {
		st.Text, st.DelayAfter = s, 0
		for _, m := range mod {
			m(st)
		}
	})
}

func keys(mods []string, ks ...string) model.Step {
	return modeltest.Step(model.StepKey, func(s *model.Step) { s.Keys, s.Modifiers, s.DelayAfter = ks, mods, 0 })
}

func TestEntryStopsMidTyping(t *testing.T) {
	res, lines, _ := runEntry(t, text("0123456789"), func(e *Engine) { e.entry = probeAt(3) })
	if !reflect.DeepEqual(lines, []string{"type 0", "type 1", "type 2"}) {
		t.Errorf("phải ra đúng 3 ký tự: %v", lines)
	}
	if res.Error == nil || res.Error.Code != model.ErrProtectedEntry || res.Error.Detail["typed"] != 3 || res.Error.Detail["app"] != "Safari" {
		t.Fatalf("lỗi: %+v", res.Error)
	}
	if strings.Contains(res.Error.Message, "345") {
		t.Error("lỗi không được kèm chữ định gõ")
	}
}

func TestEntryBlocksPaste(t *testing.T) {
	_, lines, e := runEntry(t, text("bí mật", func(s *model.Step) { s.TypeMode = model.TypePaste }), func(e *Engine) { e.entry = probe(device.EntryProtected) })
	if slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, "down v") }) {
		t.Errorf("đã dán: %v", lines)
	}
	var down, up int
	for _, l := range lines {
		if strings.HasPrefix(l, "down") {
			down++
		} else if strings.HasPrefix(l, "up") {
			up++
		}
	}
	if down != up {
		t.Errorf("phím kèm phải được nhả: %v", lines)
	}
	if got, _ := e.clip.ReadText(); got != "cũ" {
		t.Errorf("clipboard phải trả lại, còn %q", got)
	}
}

func TestEntryKeys(t *testing.T) {
	for _, c := range []struct {
		name  string
		s     model.Step
		block bool
	}{
		{"chữ", keys(nil, "a"), true},
		{"Shift+chữ", keys([]string{"shift"}, "a"), true},
		{"dán", keys([]string{"cmd"}, "v"), true},
		{"Tab", keys(nil, "tab"), false},
		{"Enter", keys(nil, "enter"), false},
		{"mũi tên", keys(nil, "left"), false},
		{"phím tắt", keys([]string{"cmd"}, "a"), false},
	} {
		res, lines, _ := runEntry(t, c.s, func(e *Engine) { e.entry = probe(device.EntryProtected) })
		blocked := res.Error != nil && res.Error.Code == model.ErrProtectedEntry
		if blocked != c.block {
			t.Errorf("%s: chặn = %v (%v)", c.name, blocked, lines)
		}
		held := map[string]int{}
		for _, l := range lines {
			f := strings.Fields(l)
			held[f[1]] += map[string]int{"down": 1, "up": -1}[f[0]]
		}
		for k, n := range held {
			if n != 0 {
				t.Errorf("%s: phím %s còn kẹt", c.name, k)
			}
		}
	}
}

// Ai được gõ gì vào ô mật khẩu.
func TestEntryWhoMayType(t *testing.T) {
	vals := map[string]string{"mk": "hunter22"}
	for _, c := range []struct {
		name   string
		text   string
		entry  device.EntryProbe
		secret bool
		ok     bool
	}{
		{"người dùng tự chạy", "abc", nil, false, true},
		{"AI, đã đồng ý, đúng một bí mật", " {{secret.mk}} ", probe(device.EntryProtected), true, true},
		{"AI, đã đồng ý, chữ lẫn bí mật", "x{{secret.mk}}", probe(device.EntryProtected), true, false},
		{"AI, đã đồng ý, chữ thường", "abc", probe(device.EntryProtected), true, false},
		{"AI, kịch bản tạm", "{{secret.mk}}", probe(device.EntryProtected), false, false},
	} {
		res, lines, _ := runEntry(t, text(c.text), func(e *Engine) {
			e.entry, e.secretEntry, e.rv.secrets, e.mask = c.entry, c.secret, vals, newMasker(vals)
		})
		if ok := res.Status == model.StatusSuccess; ok != c.ok || !ok && len(lines) > 0 {
			t.Errorf("%s: %+v, gõ %v", c.name, res.Error, lines)
		}
	}
}

func TestEntryUnknownPasses(t *testing.T) {
	res, lines, _ := runEntry(t, text("ab"), func(e *Engine) { e.entry = probe(device.EntryUnknown) })
	if len(lines) != 2 || res.Output["entry"] != "unknown" {
		t.Errorf("gõ %v, output %v", lines, res.Output)
	}
	if res, _, _ := runEntry(t, text("ab"), func(e *Engine) { e.entry = probe(device.EntryClear) }); res.Output["entry"] != nil {
		t.Errorf("ô thường không ghi entry: %v", res.Output)
	}
}

func TestHandoff(t *testing.T) {
	s := text("abc", func(s *model.Step) { s.Retry = &model.Retry{Count: 3} })
	asked := 0
	count := func(a Asker) Asker {
		return func(ctx context.Context, q AskQuestion) (AskAnswer, error) {
			asked++
			if q.Kind != AskHandoff || q.App != "Safari" || q.TimeoutMs != handoffTimeoutMs {
				t.Errorf("câu hỏi %+v", q)
			}
			return a(ctx, q)
		}
	}
	late := func(context.Context, AskQuestion) (AskAnswer, error) { return AskAnswer{}, context.DeadlineExceeded }
	for _, c := range []struct {
		name string
		ask  Asker
		ok   bool
	}{{"Xong", answer(model.PortApprove), true}, {"Bỏ qua", answer(model.PortDeny), false}, {"hết giờ", late, false}} {
		asked = 0
		res, lines, _ := runEntry(t, s, func(e *Engine) { e.entry, e.ask = probe(device.EntryProtected), count(c.ask) })
		if len(lines) > 0 || asked != 1 {
			t.Errorf("%s: gõ %v, hỏi %d lần (thử lại không được hỏi thêm)", c.name, lines, asked)
		}
		if c.ok != (res.Status == model.StatusSuccess && res.Output["handedOff"] == true) {
			t.Errorf("%s: %+v", c.name, res)
		}
		if !c.ok && (res.Error == nil || res.Error.Code != model.ErrProtectedEntry || res.Port != model.PortFail) {
			t.Errorf("%s: %+v", c.name, res.Error)
		}
	}
}

func TestEntryDirectField(t *testing.T) {
	// ô web đã biết là ô mật khẩu: chạy nền không qua bàn phím vẫn chặn
	br := &fakeBrowser{finds: []web.Found{{OK: true, Rect: model.Rect{X: 10, Y: 10, W: 50, H: 20}, Secret: true}}}
	s := modeltest.Step(model.StepWebType, func(s *model.Step) {
		s.Selectors, s.Text, s.WebBackground, s.DelayAfter, s.TimeoutMs = []string{"css=#pw"}, "abc", true, 0, 500
	})
	res, _, _ := runEntry(t, s, func(e *Engine) { e.browser, e.entry = br, probe(device.EntryClear) })
	if res.Error == nil || res.Error.Code != model.ErrProtectedEntry || slices.ContainsFunc(br.bg, func(l string) bool { return strings.HasPrefix(l, "type") }) {
		t.Errorf("webType nền: %+v %v", res.Error, br.bg)
	}
	// đọc ô mật khẩu: báo rõ thay vì trả rỗng, không nhờ ai nhập
	rd := modeltest.Step(model.StepElementRead, func(s *model.Step) {
		s.Selectors, s.TimeoutMs, s.DelayAfter = []string{"role=textbox"}, 300, 0
	})
	res, _, _ = runEntry(t, rd, func(e *Engine) {
		e.elems = &devicetest.FakeElements{Frames: [][]element.Node{{{Role: "textbox", Title: "Mật khẩu", Secret: true, Box: model.Rect{X: 1, Y: 1, W: 50, H: 20}}}}}
		e.entry, e.ask = probe(device.EntryClear), func(context.Context, AskQuestion) (AskAnswer, error) {
			t.Error("node đọc không được hỏi người dùng")
			return AskAnswer{}, nil
		}
	})
	if res.Error == nil || res.Error.Code != model.ErrProtectedEntry {
		t.Errorf("elementRead: %+v", res.Error)
	}
}
