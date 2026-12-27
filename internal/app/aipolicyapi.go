package app

import (
	"fmt"
	"slices"

	"ghosthand/internal/aiview"
	"ghosthand/internal/device"
	"ghosthand/internal/model"
	"ghosthand/internal/policy"
	"ghosthand/internal/store"
)

// Chính sách AI (70): luật do người dùng đặt trong Cài đặt → AI → Giới hạn AI. Engine áp ở lượt AI (session.Deps.Policy), các tool nhìn
// màn hình đi qua eyes, tool đọc trang web hỏi pageAllowed.

func aiRules() policy.Rules { return store.CurrentSettings().AIPolicy }

// eyes – mắt của các tool MCP.
var eyes = aiview.New(aiRules)

// SetAIPolicy lưu luật. App người dùng gõ tên tay thì tra bundle id – AI có thể gọi app bằng tên khác (Notes / Ghi chú).
func (a *App) SetAIPolicy(r policy.Rules) (policy.Rules, error) {
	for _, l := range [][]policy.App{r.DenyApps, r.OnlyApps, r.HideApps} {
		for i := range l {
			if l[i].ID == "" {
				l[i].ID = device.AppID(l[i].Name)
			}
		}
	}
	return store.SetAIPolicy(r)
}

// privateApps – app riêng tư hay gặp: trình quản lý mật khẩu, nhắn tin (bundle id macOS, tên file exe Windows).
var privateApps = []policy.App{{ID: "com.1password.1password", Name: "1Password"}, {ID: "com.bitwarden.desktop", Name: "Bitwarden"}, {ID: "org.keepassxc.keepassxc", Name: "KeePassXC"},
	{ID: "com.dashlane.Dashlane", Name: "Dashlane"}, {ID: "com.apple.Passwords", Name: "Passwords"}, {ID: "com.apple.keychainaccess", Name: "Keychain Access"},
	{ID: "com.apple.MobileSMS", Name: "Messages"}, {ID: "org.whispersystems.signal-desktop", Name: "Signal"}}

// PrivateApps – các app riêng tư có trên máy này, cho nút “Ẩn app riêng tư”.
func (a *App) PrivateApps() []policy.App {
	running, _ := device.SystemApps{}.List()
	out := []policy.App{}
	for _, p := range privateApps {
		on := slices.ContainsFunc(running, func(r model.AppInfo) bool { return policy.Match([]policy.App{p}, policy.App{ID: r.ID, Name: r.Name}) })
		if on || device.AppID(p.ID) != "" {
			out = append(out, p)
		}
	}
	return out
}

// PolicyClasses – các nhóm thao tác người dùng đặt Cho / Hỏi / Cấm được.
func (a *App) PolicyClasses() []policy.Class { return policy.Classes }

// pageAllowed – AI có được xem trang ở địa chỉ url không.
func pageAllowed(url string) error {
	host := policy.HostOf(url)
	if r := aiRules(); r.HasHostRules() && r.DeniedHost(host) {
		return fmt.Errorf("người dùng không cho AI xem trang %s – đừng thử cách khác, báo người dùng (họ sửa ở Cài đặt → AI → Giới hạn AI)", host)
	}
	return nil
}
