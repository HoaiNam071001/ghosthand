// Package policy – luật người dùng đặt cho AI (70): app / trang nào không được đụng, việc nào phải hỏi. Phần thuần, không
// biết thiết bị; engine áp luật ngay trước mỗi thao tác của lượt AI (engine/policyguard.go).
package policy

import (
	"fmt"
	"net/url"
	"slices"
	"strings"

	"ghosthand/internal/risk"
)

// Class – nhóm thao tác.
type Class string

const (
	Click     Class = "click" // bấm, giữ
	Drag      Class = "drag"  // kéo, vẽ
	Scroll    Class = "scroll"
	Key       Class = "key"
	Text      Class = "text"
	Window    Class = "window"
	Open      Class = "open" // mở app / file / trang
	URL       Class = "url"  // gọi HTTP
	Shell     Class = "shell"
	File      Class = "file"
	Clipboard Class = "clipboard"
	MCP       Class = "mcp"
	System    Class = "system" // âm lượng, nguồn, màn hình, Phím tắt
)

// Classes – mọi nhóm, theo thứ tự hiện trong Cài đặt.
var Classes = []Class{Click, Drag, Scroll, Key, Text, Open, Window, Clipboard, File, Shell, URL, MCP, System}

// Rules – luật; rỗng = không cấm gì.
type Rules struct {
	DenyApps  []App    `json:"denyApps,omitempty"`  // không bấm / gõ / mở
	OnlyApps  []App    `json:"onlyApps,omitempty"`  // có thì chỉ được các app này
	HideApps  []App    `json:"hideApps,omitempty"`  // không được nhìn (ảnh, chữ, phần tử – aiview); không nhìn thì cũng không được bấm mò
	DenyHosts []string `json:"denyHosts,omitempty"` // "bank.vn" gồm cả *.bank.vn
	OnlyHosts []string `json:"onlyHosts,omitempty"`
	Deny      []Class  `json:"deny,omitempty"`
	Ask       []Class  `json:"ask,omitempty"`
	// SkipRisky – tắt việc hỏi trước cú bấm hậu quả lớn (Gửi, Thanh toán, Xoá…); mặc định có hỏi.
	SkipRisky bool `json:"skipRisky,omitempty"`
}

// App – một app: ID bundle id (macOS) / đường dẫn exe (Windows), Name tên hiện. Luật nhập tay chỉ có Name.
type App struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
}

func (a App) String() string {
	if a.Name != "" {
		return a.Name
	}
	return a.ID
}

// Action – việc sắp làm.
type Action struct {
	Class Class
	OnApp bool  // thao tác lên một app – có luật app thì phải biết app nào
	Apps  []App // app đích (kéo: cả hai đầu)
	Web   bool  // thao tác trong trang web – có OnlyHosts thì phải biết trang nào
	Host  string
	Risk  risk.Level
}

type Do int

const (
	Allow Do = iota
	Ask
	Deny
)

// Verdict – kết quả + luật quyết định (cho người dùng biết sửa ở đâu).
type Verdict struct {
	Do   Do
	Rule string
	On   string // app / trang bị luật chặn
}

// HasAppRules – cần biết app đích.
func (r Rules) HasAppRules() bool { return len(r.DenyApps)+len(r.OnlyApps)+len(r.HideApps) > 0 }

// HasHostRules – cần biết trang đang mở.
func (r Rules) HasHostRules() bool { return len(r.DenyHosts)+len(r.OnlyHosts) > 0 }

// Decide – Cấm thắng Phải hỏi, Phải hỏi thắng Cho.
func (r Rules) Decide(a Action) Verdict {
	if slices.Contains(r.Deny, a.Class) {
		return Verdict{Deny, "cấm loại thao tác " + string(a.Class), ""}
	}
	if a.OnApp && r.HasAppRules() {
		if len(a.Apps) == 0 || slices.Contains(a.Apps, App{}) {
			return Verdict{Deny, "có luật theo app nhưng không biết đang thao tác lên app nào", ""}
		}
		for _, app := range a.Apps {
			if Match(r.DenyApps, app) {
				return Verdict{Deny, "app cấm AI", app.String()}
			}
			if Match(r.HideApps, app) {
				return Verdict{Deny, "app người dùng ẩn với AI", app.String()}
			}
			if len(r.OnlyApps) > 0 && !Match(r.OnlyApps, app) {
				return Verdict{Deny, "app ngoài danh sách AI được dùng", app.String()}
			}
		}
	}
	if a.Web && r.HasHostRules() {
		switch {
		case a.Host == "" && len(r.OnlyHosts) > 0:
			return Verdict{Deny, "chỉ cho một số trang nhưng không đọc được trang đang mở", ""}
		case matchHost(r.DenyHosts, a.Host):
			return Verdict{Deny, "trang cấm AI", a.Host}
		case len(r.OnlyHosts) > 0 && !matchHost(r.OnlyHosts, a.Host):
			return Verdict{Deny, "trang ngoài danh sách AI được mở", a.Host}
		}
	}
	switch {
	case slices.Contains(r.Ask, a.Class):
		return Verdict{Ask, "luôn hỏi loại thao tác " + string(a.Class), ""}
	case a.Class == Shell && r.HasAppRules(): // lệnh có thể mở / điều khiển app mà không xem được bên trong
		return Verdict{Ask, "chạy lệnh khi đang có luật theo app", ""}
	case a.Risk == risk.High && !r.SkipRisky:
		return Verdict{Ask, "thao tác hậu quả lớn", ""}
	}
	return Verdict{}
}

// Match – app có trong danh sách: cùng ID (exe: cùng tên file) hoặc tên người dùng nhập trùng tên / ID / tên file; không phân
// biệt hoa thường. Không so tiêu đề cửa sổ – trang web đặt được.
func Match(list []App, a App) bool {
	id, file, name := bare(a.ID), bare(fileOf(a.ID)), bare(a.Name)
	return slices.ContainsFunc(list, func(want App) bool {
		if w := bare(want.ID); w != "" && (w == id || bare(fileOf(want.ID)) == file) {
			return true
		}
		w := bare(want.Name)
		return w != "" && (w == name || w == id || w == file)
	})
}

func bare(s string) string { return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), ".exe") }

func fileOf(path string) string { return path[strings.LastIndexAny(path, `\/`)+1:] }

// HostOf – tên miền của địa chỉ ("" = không phải trang web).
func HostOf(addr string) string {
	addr = strings.TrimSpace(addr)
	if !strings.Contains(addr, "://") {
		addr = "https://" + addr
	}
	u, err := url.Parse(addr)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	return strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
}

func matchHost(list []string, host string) bool {
	return host != "" && slices.ContainsFunc(list, func(want string) bool {
		w := HostOf(strings.TrimPrefix(strings.TrimSpace(want), "*."))
		return w != "" && (host == w || strings.HasSuffix(host, "."+w))
	})
}

// DeniedHost – trang host AI không được xem / mở.
func (r Rules) DeniedHost(host string) bool {
	return r.Decide(Action{Class: "", Web: true, Host: host}).Do == Deny
}

// Clean – bỏ mục trống / trùng, kiểm nhóm thao tác; trang ghi sai là lỗi.
func (r Rules) Clean() (Rules, error) {
	for _, l := range []*[]App{&r.DenyApps, &r.OnlyApps, &r.HideApps} {
		var out []App
		for _, x := range *l {
			x = App{strings.TrimSpace(x.ID), strings.TrimSpace(x.Name)}
			if x != (App{}) && !slices.Contains(out, x) {
				out = append(out, x)
			}
		}
		*l = out
	}
	for _, l := range []*[]string{&r.DenyHosts, &r.OnlyHosts} {
		var out []string
		for _, s := range *l {
			if s = strings.TrimSpace(s); s != "" && !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
		*l = out
	}
	for _, h := range slices.Concat(r.DenyHosts, r.OnlyHosts) {
		if HostOf(strings.TrimPrefix(h, "*.")) == "" {
			return r, fmt.Errorf("trang không hợp lệ: %q (viết như bank.vn)", h)
		}
	}
	for _, c := range slices.Concat(r.Deny, r.Ask) {
		if !slices.Contains(Classes, c) {
			return r, fmt.Errorf("loại thao tác không hợp lệ: %q", c)
		}
	}
	return r, nil
}
