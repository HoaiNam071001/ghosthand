package engine

import (
	"context"
	"path/filepath"
	"strings"

	"ghosthand/internal/browser"
	"ghosthand/internal/element"
	"ghosthand/internal/launch"
	"ghosthand/internal/model"
	"ghosthand/internal/policy"
	"ghosthand/internal/risk"
	"ghosthand/internal/web"
)

// Luật AI cho node không đi qua chuột / phím thật (70). Node biết ngay đích thì xét đầu node (guardStep); node phải tìm cửa sổ /
// tab / phần tử trước thì xét ngay sau khi tìm thấy.

// guardAction – xét việc a rồi hỏi nếu cần.
func (e *Engine) guardAction(ctx context.Context, a policy.Action, q question) error {
	_, err := e.decide(ctx, a, e.guard.rules().Decide(a), q)
	return err
}

// guardStep – đầu node s (đã thay biến).
func (e *Engine) guardStep(ctx context.Context, s model.Step) error {
	if e.guideOnly && policy.ClassOf(s.Type) != "" {
		return &guideOnlyErr{s.Type}
	}
	if e.guard.rules == nil {
		return nil
	}
	a := policy.Action{Class: e.guard.class}
	q := question{what: classNames[a.Class]}
	switch s.Type {
	case model.StepOpen:
		e.openAction(&a, s)
		q.what = "Mở"
		q.label = strings.TrimSpace(s.Target)
	case model.StepHTTP:
		a.Web, a.Host = true, policy.HostOf(s.URL)
		q.label = a.Host
	case model.StepDisplay:
		if s.DisplayOp == model.DisplayRead {
			return nil
		}
	case model.StepShell:
		q.text = s.Script
	case model.StepFile, model.StepZip, model.StepScreenshot, model.StepClipboard, model.StepOSShortcut, model.StepAskAI, model.StepMCPTool,
		model.StepSystem, model.StepPower, model.StepInputSource:
	default: // chuột / phím, node web, node tìm đích trước: xét sau
		return nil
	}
	if q.label != "" {
		q.what += " “" + q.label + "”"
	}
	return e.guardAction(ctx, a, q)
}

// openAction – node Mở: app nào, trang nào.
func (e *Engine) openAction(a *policy.Action, s model.Step) {
	target := strings.TrimSpace(s.Target)
	app := strings.TrimSpace(s.App)
	switch launch.TargetKind(target) {
	case launch.TargetURL:
		if a.Host = policy.HostOf(target); a.Host != "" {
			a.Web = true
		} else if !strings.HasPrefix(strings.ToLower(target), "file:") && app == "" {
			a.OnApp = true // đường dẫn riêng của app (zalo://…): không biết app nào sẽ mở
			return
		}
	case launch.TargetApp:
		if app == "" {
			app = target
		}
	case launch.TargetPath:
		if ext := strings.ToLower(filepath.Ext(strings.TrimRight(target, "/"))); app == "" && (ext == ".app" || ext == ".exe" || ext == ".lnk") {
			app = target
		}
	}
	if app != "" {
		a.OnApp, a.Apps = true, []policy.App{e.appNamed(app)}
	}
}

// appNamed – app theo tên / bundle id / đường dẫn người viết kịch bản ghi.
func (e *Engine) appNamed(name string) policy.App {
	if apps, err := e.apps.List(); err == nil {
		for _, a := range apps {
			if strings.EqualFold(a.Name, name) || strings.EqualFold(a.ID, name) {
				return policy.App{ID: a.ID, Name: a.Name}
			}
		}
	}
	out := policy.App{Name: strings.TrimSuffix(filepath.Base(strings.ReplaceAll(name, `\`, "/")), ".app")}
	if e.target.probe != nil && e.target.probe.AppID != nil {
		out.ID = e.target.probe.AppID(name)
	}
	return out
}

// guardApps – node vừa tìm thấy cửa sổ / app nó sẽ đổi.
func (e *Engine) guardApps(ctx context.Context, s model.Step, window string, apps ...policy.App) error {
	if e.guard.rules == nil {
		return nil
	}
	what := classNames[policy.Window]
	if s.Type == model.StepApp {
		what = "Thoát app"
	}
	return e.guardAction(ctx, policy.Action{Class: e.guard.class, OnApp: true, Apps: apps}, question{what: what, window: window})
}

// guardTab – tab t mà node s sắp làm việc.
func (e *Engine) guardTab(ctx context.Context, s model.Step, t model.TabInfo) error {
	if e.guard.rules == nil {
		return nil
	}
	if err := e.guardPage(ctx, t.URL); err != nil || s.Type == model.StepBrowserTab && (s.TabOp == model.TabRead || s.TabOp == model.TabWaitOpen) {
		return err
	}
	q := question{what: "Đổi tab", window: t.Title}
	a := policy.Action{Class: e.guard.class, OnApp: true, Apps: []policy.App{tabApp(t.Browser)}, Web: true, Host: policy.HostOf(t.URL)}
	switch s.Type {
	case model.StepSavePdf:
		q.what = "Lưu trang thành PDF"
	case model.StepBrowserGo:
		q.label = policy.HostOf(launch.BrowserURL(strings.TrimSpace(s.URL)))
		q.what, a.Host = "Mở trang “"+q.label+"”", q.label
	}
	return e.guardAction(ctx, a, q)
}

func (e *Engine) guardNewTab(ctx context.Context, s model.Step, url string) error {
	if e.guard.rules == nil {
		return nil
	}
	b := s.Browser
	if b == "" && e.guard.rules().HasAppRules() {
		if tabs, err := e.tabs.Tabs(ctx, ""); err == nil && len(tabs) > 0 {
			b = tabs[0].Browser
		}
	}
	host := policy.HostOf(url)
	a := policy.Action{Class: e.guard.class, OnApp: true, Apps: []policy.App{tabApp(b)}, Web: url != "", Host: host}
	return e.guardAction(ctx, a, question{what: "Mở tab mới “" + host + "”", label: host})
}

func tabApp(b string) policy.App { return policy.App{ID: browser.ElementApp(b), Name: b} }

// guardPage – node web / node tab đọc hoặc thao tác trang ở địa chỉ url: trang cấm thì không nhìn cũng không đụng. Nhớ host cho lần bấm sau.
func (e *Engine) guardPage(ctx context.Context, url string) error {
	if e.guard.rules == nil || url == "" {
		return nil
	}
	e.guard.web, e.guard.host = true, policy.HostOf(url)
	a := policy.Action{Web: true, Host: e.guard.host}
	if v := e.guard.rules().Decide(a); v.Do == policy.Deny {
		_, err := e.decide(ctx, a, v, question{})
		return err
	}
	return nil
}

// guardBackground – node web chạy nền (qua CDP, không có chuột thật để xét ở checkPress).
func (e *Engine) guardBackground(ctx context.Context, what, label string) error {
	if e.guard.rules == nil {
		return nil
	}
	a := policy.Action{Class: e.guard.class, Web: true, Host: e.guard.host}
	if a.Class != policy.Text {
		a.Risk, _ = risk.Label(label)
	}
	q := question{what: what, label: label}
	if label != "" {
		q.what += " “" + label + "”"
	}
	return e.guardAction(ctx, a, q)
}

// guardWebText – trước khi node webType gõ vào ô đã focus.
func (e *Engine) guardWebText(ctx context.Context, s model.Step, protected bool) error {
	if e.guard.rules == nil || s.Text == "" {
		return nil
	}
	if !s.WebBackground {
		return e.guardKeys(ctx, policy.Text, nil, nil, s.Text, protected)
	}
	a := policy.Action{Class: policy.Text, Web: true, Host: e.guard.host}
	q := question{what: classNames[policy.Text], text: s.Text}
	if e.guard.secret && !protected {
		a.Risk, q.what, q.secret = risk.High, typeSecret, true
	}
	return e.guardAction(ctx, a, q)
}

// guardWebKeys – node webKey: phím vào tab đã đánh dấu.
func (e *Engine) guardWebKeys(ctx context.Context, m *web.Mark, s model.Step) error {
	if e.guard.rules == nil {
		return nil
	}
	if m != nil {
		if err := e.guardPage(ctx, m.URL); err != nil {
			return err
		}
	}
	a := policy.Action{Class: policy.Key, Web: true, Host: e.guard.host}
	for _, k := range s.Keys {
		if risk.Keys(s.Modifiers, k) == risk.High {
			a.Risk = risk.High
		}
	}
	name := keysName(s.Modifiers, s.Keys)
	return e.guardAction(ctx, a, question{what: "Bấm phím " + name, label: name})
}

// guardElement – node Thao tác phần tử sắp làm act với phần tử n.
func (e *Engine) guardElement(ctx context.Context, s model.Step, act string, n element.Node) error {
	if e.guard.rules == nil || act == model.ElActScroll {
		return nil
	}
	r := e.guard.rules()
	a := policy.Action{Class: policy.Click, OnApp: true, Apps: []policy.App{{}}}
	if s.ElementApp != "" {
		a.Apps[0] = e.appNamed(s.ElementApp)
	} else if e.target.probe != nil {
		if t, err := e.target.probe.Front(); err == nil {
			a.Apps[0] = appOf(t)
		}
	}
	if r.HasHostRules() {
		a.Web, a.Host = e.pageIn(ctx, a.Apps[0])
	}
	q := question{what: classNames[policy.Click]}
	if act == model.ElActSetValue {
		a.Class, q.what, q.text = policy.Text, classNames[policy.Text], s.Text
		if e.guard.secret && !n.Secret {
			a.Risk, q.what, q.secret = risk.High, typeSecret, true
		}
	} else {
		q.label = n.Name()
		a.Risk, _ = risk.Label(q.label)
		q.what += " “" + q.label + "”"
	}
	return e.guardAction(ctx, a, q)
}

// checkWheel – trước khi cuộn; moved = node vừa đưa chuột tới, false = cuộn ở chỗ chuột đang đứng.
func (e *Engine) checkWheel(ctx context.Context, moved bool) error {
	if !moved {
		if e.guard.rules == nil {
			return nil
		}
		x, y := e.in.Location()
		e.last, e.hasLast = model.Point{X: x, Y: y}, true
	}
	_, err := e.checkPress(ctx)
	return err
}
