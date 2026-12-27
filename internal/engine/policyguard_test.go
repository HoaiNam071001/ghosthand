package engine

import (
	"context"
	"image"
	"slices"
	"strings"
	"testing"

	"ghosthand/internal/browser/browsertest"
	"ghosthand/internal/device"
	"ghosthand/internal/device/devicetest"
	"ghosthand/internal/element"
	"ghosthand/internal/model"
	"ghosthand/internal/model/modeltest"
	"ghosthand/internal/policy"
	"ghosthand/internal/shell"
	"ghosthand/internal/vision"
	"ghosthand/internal/vision/visiontest"
	"ghosthand/internal/web"
)

// desk – máy giả cho luật AI: cửa sổ dưới chuột, app đang ở trước, nhãn nút, ảnh màn hình; asked = các câu đã hỏi.
type desk struct {
	hit, front device.Target
	label      string
	known      bool
	screen     *fakeScreen
	ocr        *fakeOCR
	answers    []string // lần lượt; hết thì approve
	asked      []AskQuestion
	onAsk      func(*desk)
}

var (
	notesApp  = device.Target{WindowID: 20, PID: 9, App: "Ghi chú", AppID: "com.apple.Notes", Title: "Nháp", Box: model.Rect{W: 2000, H: 2000}}
	chromeWin = device.Target{WindowID: 30, PID: 10, App: "Google Chrome", AppID: "com.google.Chrome", Title: "Shopee", Box: model.Rect{W: 2000, H: 2000}}
)

func newDesk(t device.Target, label string) *desk {
	return &desk{hit: t, front: t, label: label, known: label != "", screen: &fakeScreen{frames: []image.Image{visiontest.Scene(160, 120, 1)}},
		ocr: &fakeOCR{reads: [][]vision.TextLine{nil}}}
}

func (d *desk) under(r policy.Rules, more ...func(*Engine)) func(*Engine) {
	return func(e *Engine) {
		e.target.probe = &device.TargetProbe{
			Hit:   func(int, int) (device.Target, error) { return d.hit, nil },
			Front: func() (device.Target, error) { return d.front, nil },
			Label: func(int, int) (string, bool) { return d.label, d.known },
			AppID: func(name string) string { return map[string]string{"Notes": "com.apple.Notes"}[name] },
		}
		e.target.always = true
		e.guard.rules = func() policy.Rules { return r }
		e.guard.key = "kb"
		e.scr, e.ocr, e.apps = d.screen, d.ocr, &devicetest.FakeApps{}
		e.ask = func(_ context.Context, q AskQuestion) (AskAnswer, error) {
			d.asked = append(d.asked, q)
			if d.onAsk != nil {
				d.onAsk(d)
			}
			if n := len(d.asked); n <= len(d.answers) {
				if d.answers[n-1] == "timeout" {
					return AskAnswer{}, context.DeadlineExceeded
				}
				return AskAnswer{Answer: d.answers[n-1]}, nil
			}
			return AskAnswer{Answer: model.PortApprove}, nil
		}
		for _, m := range more {
			m(e)
		}
	}
}

func denyNotes() policy.Rules {
	return policy.Rules{DenyApps: []policy.App{{ID: "com.apple.Notes", Name: "Ghi chú"}}}
}

func codeOf(r model.StepResult) string {
	if r.Error == nil {
		return ""
	}
	return r.Error.Code
}

func TestPolicyDeniesAppBeforeInput(t *testing.T) {
	steps := []model.Step{at(model.StepClick), at(model.StepDouble), at(model.StepHold), at(model.StepDrag), at(model.StepPath), at(model.StepScroll),
		at(model.StepScroll, func(s *model.Step) { s.Points = nil }), text("xin chào"), keys([]string{"cmd"}, "s")}
	for _, s := range steps {
		res, lines, _ := runEntry(t, s, newDesk(notesApp, "").under(denyNotes()))
		sent := slices.ContainsFunc(lines, func(l string) bool {
			return !strings.HasPrefix(l, "move") && !strings.HasSuffix(l, "false") && !strings.HasPrefix(l, "up")
		})
		if codeOf(res) != model.ErrPolicyDenied || sent {
			t.Errorf("%s: %+v %v", s.Type, res.Error, lines)
			continue
		}
		if res.Error.Detail["app"] != "Ghi chú" || !strings.Contains(res.Error.Message, "đừng thử cách khác") {
			t.Errorf("%s: %+v", s.Type, res.Error)
		}
		if res, _, _ := runEntry(t, s, newDesk(shop, "").under(denyNotes())); res.Status != model.StatusSuccess {
			t.Errorf("%s ở app khác phải qua: %+v", s.Type, res.Error)
		}
	}
}

func TestPolicyDragChecksDrop(t *testing.T) {
	d := newDesk(shop, "")
	res, lines, _ := runEntry(t, at(model.StepDrag), d.under(denyNotes(), func(e *Engine) {
		e.target.probe.Hit = func(x, _ int) (device.Target, error) {
			if x >= 400 {
				return notesApp, nil
			}
			return shop, nil
		}
	}))
	if codeOf(res) != model.ErrPolicyDenied || pressed(lines) {
		t.Errorf("%+v %v", res.Error, lines)
	}
}

func TestPolicyOpenAndShell(t *testing.T) {
	open := func(target, app string) model.Step {
		return modeltest.Step(model.StepOpen, func(s *model.Step) { s.Target, s.App, s.DelayAfter = target, app, 0 })
	}
	rules := denyNotes()
	rules.DenyHosts = []string{"bank.vn"}
	for name, c := range map[string]struct {
		s    model.Step
		want string
	}{
		"mở app theo tên tiếng Anh": {open("Notes", ""), model.ErrPolicyDenied},
		"mở file bằng app cấm":      {open("/tmp/a.txt", "Notes"), model.ErrPolicyDenied},
		"mở trang cấm":              {open("ib.bank.vn/x", ""), model.ErrPolicyDenied},
		"đường dẫn riêng của app":   {open("notes://show", ""), model.ErrPolicyDenied},
		"app khác":                  {open("Safari", ""), ""},
		"trang khác":                {open("https://shop.vn", ""), ""},
	} {
		opened := 0
		res, _, _ := runEntry(t, c.s, newDesk(shop, "").under(rules, func(e *Engine) {
			e.open = func(string, string) error { opened++; return nil }
			e.wins = &devicetest.FakeWindows{}
		}))
		if codeOf(res) != c.want || (opened == 0) != (c.want != "") {
			t.Errorf("%s: %+v, mở %d", name, res.Error, opened)
		}
	}
	// lệnh: có luật app thì phải hỏi, trừ khi đã đồng ý trước lượt chạy
	cmd := modeltest.Step(model.StepShell, func(s *model.Step) { s.Script, s.DelayAfter = "ls", 0 })
	for consented, asks := range map[bool]int{true: 0} {
		d := newDesk(shop, "")
		res, _, _ := runEntry(t, cmd, d.under(rules, func(e *Engine) { e.allowDanger, e.sh = consented, &fakeShell{res: shell.Result{}} }))
		if res.Status != model.StatusSuccess || len(d.asked) != asks {
			t.Errorf("lệnh: %+v, hỏi %d", res.Error, len(d.asked))
		}
	}
}

func TestPolicyAsksBeforeRiskyPress(t *testing.T) {
	d := newDesk(chromeWin, "Thanh toán")
	res, lines, _ := runEntry(t, at(model.StepClick), d.under(policy.Rules{}))
	if res.Status != model.StatusSuccess || len(d.asked) != 1 || !pressed(lines) {
		t.Fatalf("%+v %v %v", res.Error, d.asked, lines)
	}
	q := d.asked[0]
	if q.Kind != AskApprove || q.Label != "Thanh toán" || q.App != "Google Chrome" || !strings.HasPrefix(q.Shot, "data:image/png") || q.Key == "" {
		t.Errorf("%+v", q)
	}
	if p := q.Public(); p.Shot != "" || p.Preview != "" || p.Label == "" {
		t.Errorf("tiến độ không được mang ảnh: %+v", p)
	}
	for answer, code := range map[string]string{"deny": model.ErrPolicyDenied, "timeout": model.ErrApprovalTimeout} {
		d := newDesk(chromeWin, "Thanh toán")
		d.answers = []string{answer}
		s := at(model.StepClick, func(s *model.Step) { s.Retry = &model.Retry{Count: 3} })
		res, lines, _ := runEntry(t, s, d.under(policy.Rules{}))
		if codeOf(res) != code || pressed(lines) || len(d.asked) != 1 {
			t.Errorf("%s: %+v %v hỏi %d", answer, res.Error, lines, len(d.asked))
		}
	}
	for name, r := range map[string]struct {
		label string
		rules policy.Rules
	}{"nút thường": {"Xem thêm", policy.Rules{}}, "đã tắt hỏi": {"Thanh toán", policy.Rules{SkipRisky: true}}} {
		d := newDesk(chromeWin, r.label)
		if res, lines, _ := runEntry(t, at(model.StepClick), d.under(r.rules)); len(d.asked) != 0 || !pressed(lines) {
			t.Errorf("%s: %+v hỏi %v", name, res.Error, d.asked)
		}
	}
}

func TestPolicyApprovedButScreenChanged(t *testing.T) {
	d := newDesk(chromeWin, "Gửi")
	d.screen.frames = []image.Image{visiontest.Scene(160, 120, 1), visiontest.Scene(160, 120, 1), visiontest.Scene(160, 120, 2)}
	res, lines, _ := runEntry(t, at(model.StepClick), d.under(policy.Rules{}))
	if codeOf(res) != model.ErrTargetChanged || pressed(lines) || res.Error.Detail["redrawn"] != true {
		t.Errorf("%+v %v", res.Error, lines)
	}
	d = newDesk(chromeWin, "Gửi")
	d.onAsk = func(d *desk) { d.hit = popup } // cửa sổ khác chen lên trong lúc chờ duyệt
	if res, lines, _ := runEntry(t, at(model.StepClick), d.under(policy.Rules{})); codeOf(res) != model.ErrTargetChanged || pressed(lines) {
		t.Errorf("%+v %v", res.Error, lines)
	}
}

func TestPolicyRiskWithoutLabel(t *testing.T) {
	d := newDesk(chromeWin, "") // trợ năng không trả lời: đọc chữ quanh chuột
	d.ocr.reads = [][]vision.TextLine{{{Text: "Gửi", Box: model.Rect{X: 60, Y: 10, W: 60, H: 30}}}}
	if runEntry(t, at(model.StepClick), d.under(policy.Rules{})); len(d.asked) != 1 || d.asked[0].Label != "Gửi" {
		t.Errorf("%+v", d.asked)
	}
	d = newDesk(chromeWin, "")
	if res, _, _ := runEntry(t, at(model.StepClick), d.under(policy.Rules{})); len(d.asked) != 0 || res.Output["risk"] != "unknown" {
		t.Errorf("%v %v", res.Output, d.asked)
	}
	d = newDesk(chromeWin, "")
	d.known = true // ô nhập
	d.ocr.reads = [][]vision.TextLine{{{Text: "Gửi tin nhắn", Box: model.Rect{X: 60, Y: 10, W: 60, H: 30}}}}
	if res, _, _ := runEntry(t, at(model.StepClick), d.under(policy.Rules{})); len(d.asked) != 0 || res.Output["risk"] != nil {
		t.Errorf("bấm vào ô nhập không phải bấm nút: %v %v", res.Output, d.asked)
	}
}

func TestPolicyAsksOncePerNode(t *testing.T) {
	d := newDesk(chromeWin, "Mua ngay")
	s := at(model.StepClick, func(s *model.Step) { s.Clicks, s.ClickInterval = 3, 0 })
	if res, lines, _ := runEntry(t, s, d.under(policy.Rules{Ask: []policy.Class{policy.Click}})); len(d.asked) != 1 || res.Status != model.StatusSuccess {
		t.Errorf("%+v %v hỏi %d", res.Error, lines, len(d.asked))
	}
}

func TestPolicyKeys(t *testing.T) {
	term := device.Target{WindowID: 1, PID: 3, App: "Terminal", AppID: "com.apple.Terminal"}
	for name, c := range map[string]struct {
		s    model.Step
		on   device.Target
		asks int
	}{
		"gửi bằng phím tắt":            {keys([]string{"cmd"}, "enter"), chromeWin, 1},
		"phím thường":                  {keys(nil, "enter"), chromeWin, 0},
		"lệnh có xuống dòng":           {text("rm -rf x\n"), term, 1},
		"chữ thường":                   {text("xin chào"), chromeWin, 0},
		"mật khẩu đã lưu vào ô thường": {text("{{secret.pw}}"), chromeWin, 1},
	} {
		d := newDesk(c.on, "")
		res, _, _ := runEntry(t, c.s, d.under(policy.Rules{}, func(e *Engine) {
			e.rv.secrets = map[string]string{"pw": "bimatlam"}
			e.mask = newMasker(e.rv.secrets)
			e.entry = probe(device.EntryClear)
		}))
		if len(d.asked) != c.asks || res.Status != model.StatusSuccess {
			t.Errorf("%s: hỏi %d %+v", name, len(d.asked), res.Error)
		}
		for _, q := range d.asked {
			if strings.Contains(q.Preview, "bimatlam") || strings.Contains(q.Message, "bimatlam") {
				t.Errorf("%s: lộ mật khẩu trong thẻ: %+v", name, q)
			}
		}
	}
	d := newDesk(term, "")
	d.onAsk = func(d *desk) { d.front = chromeWin } // app khác lên trước trong lúc duyệt
	if res, lines, _ := runEntry(t, text("ls\n"), d.under(policy.Rules{})); codeOf(res) != model.ErrTargetChanged || len(lines) > 0 {
		t.Errorf("%+v %v", res.Error, lines)
	}
}

func TestPolicyHosts(t *testing.T) {
	tabs := func(url string) func(*Engine) {
		return func(e *Engine) {
			e.tabs = &browsertest.Fake{List: []model.TabInfo{{ID: 1, Window: 1, Browser: model.BrowserChrome, URL: url, Active: true}}}
		}
	}
	only := policy.Rules{OnlyHosts: []string{"shop.vn"}}
	safari := device.Target{WindowID: 5, PID: 6, App: "Safari", AppID: "com.apple.Safari", Box: shop.Box}
	for name, c := range map[string]struct {
		on   device.Target
		url  string
		r    policy.Rules
		want string
	}{
		"trang được phép":            {chromeWin, "https://m.shop.vn/a", only, ""},
		"trang khác":                 {chromeWin, "https://bank.vn", only, model.ErrPolicyDenied},
		"trang cấm":                  {chromeWin, "https://bank.vn", policy.Rules{DenyHosts: []string{"bank.vn"}}, model.ErrPolicyDenied},
		"trình duyệt không đọc được": {safari, "", only, model.ErrPolicyDenied},
		"không phải trình duyệt":     {notesApp, "", only, ""},
	} {
		if res, _, _ := runEntry(t, at(model.StepClick), newDesk(c.on, "").under(c.r, tabs(c.url))); codeOf(res) != c.want {
			t.Errorf("%s: %+v", name, res.Error)
		}
	}
	// node web: trang đang mở mới tính, đọc cũng không được
	for _, typ := range []string{model.StepWebClick, model.StepWebRead} {
		b := &fakeBrowser{finds: []web.Found{{OK: true, Tab: "https://bank.vn/x", Rect: model.Rect{X: 10, Y: 10, W: 50, H: 20}, Text: "Vào"}}}
		s := modeltest.Step(typ, func(s *model.Step) { s.Selectors, s.TimeoutMs, s.DelayAfter = []string{"#a"}, 300, 0 })
		if res, lines, _ := runEntry(t, s, newDesk(chromeWin, "").under(only, func(e *Engine) { e.browser = b })); codeOf(res) != model.ErrPolicyDenied || len(lines) > 0 {
			t.Errorf("%s: %+v %v", typ, res.Error, lines)
		}
	}
}

func TestPolicyWebBackgroundRisk(t *testing.T) {
	b := &fakeBrowser{finds: []web.Found{{OK: true, Tab: "https://shop.vn", Rect: model.Rect{X: 10, Y: 10, W: 50, H: 20}, Text: "Đặt hàng"}}}
	d := newDesk(chromeWin, "")
	d.answers = []string{"deny"}
	s := modeltest.Step(model.StepWebClick, func(s *model.Step) {
		s.Selectors, s.TimeoutMs, s.DelayAfter, s.WebBackground = []string{"#a"}, 300, 0, true
	})
	if res, _, _ := runEntry(t, s, d.under(policy.Rules{}, func(e *Engine) { e.browser = b })); codeOf(res) != model.ErrPolicyDenied || len(b.bg) > 0 || len(d.asked) != 1 {
		t.Errorf("%+v %v %v", res.Error, b.bg, d.asked)
	}
}

func TestPolicyElement(t *testing.T) {
	act := modeltest.Step(model.StepElementAction, func(s *model.Step) {
		s.Selectors, s.TimeoutMs, s.DelayAfter = []string{"text=Xoá"}, 300, 0
	})
	els := func() *devicetest.FakeElements {
		return &devicetest.FakeElements{Frames: [][]element.Node{{{Role: "button", Title: "Xoá", Box: model.Rect{X: 1, Y: 1, W: 9, H: 9}}}}}
	}
	d, fake := newDesk(chromeWin, ""), els()
	d.answers = []string{"deny"}
	if res, _, _ := runEntry(t, act, d.under(policy.Rules{}, func(e *Engine) { e.elems = fake })); codeOf(res) != model.ErrPolicyDenied || len(fake.Acts) > 0 || len(d.asked) != 1 {
		t.Errorf("%+v %v hỏi %v", res.Error, fake.Acts, d.asked)
	}
	fake = els()
	if res, _, _ := runEntry(t, act, newDesk(notesApp, "").under(denyNotes(), func(e *Engine) { e.elems = fake })); codeOf(res) != model.ErrPolicyDenied || len(fake.Acts) > 0 {
		t.Errorf("%+v %v", res.Error, fake.Acts)
	}
}

func TestNoPolicyForUserRuns(t *testing.T) {
	d := newDesk(notesApp, "Thanh toán")
	res, _, _ := runEntry(t, at(model.StepClick), d.under(denyNotes(), func(e *Engine) { e.guard.rules = nil }))
	if res.Status != model.StatusSuccess || len(d.asked) != 0 || len(d.screen.shots) != 0 {
		t.Errorf("%+v hỏi %d chụp %d", res.Error, len(d.asked), len(d.screen.shots))
	}
}

func TestVisible(t *testing.T) {
	if got := visible("a\u202eb\nc\u200b"); got != `a\u202eb`+"\n"+`c\u200b` {
		t.Errorf("%q", got)
	}
}
