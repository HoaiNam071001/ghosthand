package app

import (
	"context"
	"errors"
	"os"
	"slices"
	"time"

	"ghosthand/internal/device"
	"ghosthand/internal/envcheck"
	"ghosthand/internal/mcpsrv"
	"ghosthand/internal/model"
	"ghosthand/internal/perm"
	"ghosthand/internal/session"
	"ghosthand/internal/store"
	"ghosthand/internal/web"
)

// MCP cho AI (bước 31, internal/mcpsrv): route /mcp trên API local (cả kênh CLI – `ghosthand --mcp` chuyển tiếp
// vào đó – lẫn cổng cho chương trình khác). Công tắc trong Cài đặt, bật mặc định.

// startMCP – gọi trong startAPI, trước khi mở cổng.
func (a *App) startMCP() {
	a.mcp = mcpsrv.New(mcpBackend{a})
	a.apiSrv.Handle("/mcp", a.mcp.Handler())
}

// SetMCPSettings bật / tắt MCP.
// Chuyển về Tắt / Chỉ soạn thì huỷ ngay lượt AI đang chạy.
func (a *App) SetMCPSettings(m store.MCPSettings) error {
	if err := store.SetMCP(m); err != nil {
		return err
	}
	a.stopAIRun(m)
	return nil
}

// MCPLog – các lệnh AI đã gọi gần đây (mới nhất trước) cho Cài đặt.
func (a *App) MCPLog() []mcpsrv.Call {
	if a.mcp == nil {
		return []mcpsrv.Call{}
	}
	return a.mcp.Log()
}

// MCPClients – đoạn cấu hình mẫu cho từng client AI (exe của app + --mcp; HTTP khi API cho chương trình khác bật).
func (a *App) MCPClients() ([]mcpsrv.ClientConfig, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	port, api := 0, store.CurrentSettings().API
	if api.Enabled {
		port = api.Port
	}
	return mcpsrv.ClientConfigs(exe, port, api.Token), nil
}

// ClaudeDesktopConfigPath – file cấu hình của Claude Desktop (hiện trong câu hỏi trước khi ghi).
func (a *App) ClaudeDesktopConfigPath() (string, error) { return mcpsrv.ClaudeDesktopConfig() }

// AddToClaudeDesktop ghi mục ghosthand vào cấu hình Claude Desktop (frontend đã hỏi người dùng). Trả đường dẫn file.
func (a *App) AddToClaudeDesktop() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	path, err := mcpsrv.ClaudeDesktopConfig()
	if err != nil {
		return "", err
	}
	return path, mcpsrv.AddToClaudeDesktop(path, exe)
}

// AIScripts – trong danh sách mở gần đây, file nào do AI tạo (chip AI ở thư viện).
func (a *App) AIScripts() []string {
	out := []string{}
	for _, p := range store.RecentScripts() {
		if sc, err := store.ReadScriptFile(p); err == nil && sc.Meta != nil && sc.Meta.CreatedBy == model.CreatedByAI {
			out = append(out, p)
		}
	}
	return out
}

// mcpBackend – mcpsrv.Backend nối vào App.
type mcpBackend struct{ a *App }

func (b mcpBackend) Enabled() bool               { return store.CurrentSettings().MCP.Enabled }
func (b mcpBackend) Recent() []string            { return store.RecentScripts() }
func (b mcpBackend) ScriptsDir() (string, error) { return store.AIScriptsDir() }

func (b mcpBackend) Editor() mcpsrv.Editor {
	b.a.mu.Lock()
	defer b.a.mu.Unlock()
	return mcpsrv.Editor{Path: b.a.editPath, Dirty: b.a.dirty}
}

func (b mcpBackend) ReadScript(path string) (model.Script, int, error) {
	return apiBackend(b).ReadScript(path)
}

func (b mcpBackend) WriteScript(path string, sc model.Script, rev int) (int, error) {
	rev, err := b.a.writeScriptExternal(path, sc, rev, session.SourceAI)
	if err == nil {
		store.EditRecent(func(l []string) []string { return store.PushRecent(l, path) })
	}
	return rev, err
}

// OpenInApp – frontend mở file (scriptFile.ts, nghe "mcp:open") và đưa cửa sổ lên trước.
func (b mcpBackend) OpenInApp(path string) error {
	b.a.showMain()
	b.a.emit("mcp:open", path)
	return nil
}

// NoteCapture – chấm đỏ trên thanh mini (event ai:capture) trừ khi người dùng đã tắt trong Cài đặt.
func (b mcpBackend) NoteCapture() {
	if !store.CurrentSettings().MCP.HideCaptureDot {
		b.a.emit("ai:capture", nil)
	}
}

func (b mcpBackend) Permissions() []perm.Item { return perm.Check(perm.System{}) }

// EnvWarnings – dò môi trường trước khi chạy (61 M3): trình duyệt hỏi nơi lưu, hộp thoại lạ, cửa sổ trình duyệt nhỏ.
func (b mcpBackend) EnvWarnings(sc *model.Script) []envcheck.Warning {
	app, _ := store.BrowserProfile()
	ws, _ := device.SystemWindows{}.List() // không đọc được cửa sổ thì chỉ bỏ phần dò cửa sổ
	return envcheck.Check(sc, envcheck.Env{Windows: ws, NoTouch: !device.HasPhysicalSensor(), Downloads: envcheck.DownloadPrompts(envcheck.Profiles(app), os.ReadFile)})
}

func (b mcpBackend) SecretNames() []string { return store.Secrets().Names() }

func (b mcpBackend) MCPServers() []mcpsrv.MCPServerEntry {
	var out []mcpsrv.MCPServerEntry
	for _, s := range b.a.ListMCPServers() {
		out = append(out, mcpsrv.MCPServerEntry{ID: s.ID, Name: s.Name, Enabled: s.Enabled, Status: s.Status})
	}
	return out
}

func (b mcpBackend) Displays() []mcpsrv.Display {
	main := device.MainScreen()
	out := []mcpsrv.Display{}
	for _, r := range device.Displays() {
		out = append(out, mcpsrv.Display{Rect: r, Scale: device.DPIScale(r), Main: r == main})
	}
	return out
}

func (b mcpBackend) ToolAllowed(client, tool string) bool {
	return store.CurrentSettings().MCP.ToolAllowed(client, tool)
}

// MCPTools – bảng tool cho Cài đặt (nhóm + mô tả lấy từ chính server).
func (a *App) MCPTools() []mcpsrv.ToolInfo {
	if a.mcp == nil {
		return []mcpsrv.ToolInfo{}
	}
	return a.mcp.Tools()
}

// MCPSeenClients – các loại AI đã kết nối từ lúc mở app (để chọn ghi đè riêng).
func (a *App) MCPSeenClients() []string {
	if a.mcp == nil {
		return []string{}
	}
	return a.mcp.Clients()
}

func (b mcpBackend) MCP() store.MCPSettings { return store.CurrentSettings().MCP }

func (b mcpBackend) Limited() bool {
	r := aiRules()
	return r.HasAppRules() || r.HasHostRules() || len(r.Deny)+len(r.Ask) > 0
}

// CheckPage – probe_page: mở trình duyệt là đụng máy → mức Chỉ soạn / Hướng dẫn từ chối; Hỏi / Tự chạy không hỏi (chỉ mở trang).
func (b mcpBackend) CheckPage(ctx context.Context, url string) (web.PageCheck, error) {
	if m := store.CurrentSettings().MCP.RunMode(); m == store.AIRunEdit || m == store.AIRunGuide {
		return web.PageCheck{}, errors.New("Cài đặt của app không cho AI thao tác trên máy – không mở trình duyệt thử trang được; hỏi người dùng")
	}
	if err := pageAllowed(url); err != nil {
		return web.PageCheck{}, err
	}
	pc, err := b.a.checkPage(ctx, url)
	if err == nil {
		err = pageAllowed(pc.URL) // trang chuyển hướng, hoặc dò lại tab đang mở
	}
	if err != nil {
		return web.PageCheck{}, err
	}
	return pc, nil
}

// ReadOutline – chỉ đọc tab đang mở, không bật trình duyệt: không đụng máy nên mọi mức AI đều dùng được.
func (b mcpBackend) ReadOutline(ctx context.Context, tab string, onlyDialog, all bool) (web.Outline, []web.Tab, error) {
	o, tabs, err := b.readOutline(ctx, tab, onlyDialog, all)
	if err == nil {
		err = pageAllowed(o.URL)
	}
	if err != nil {
		return web.Outline{}, nil, err
	}
	return o, slices.DeleteFunc(tabs, func(t web.Tab) bool { return pageAllowed(t.URL) != nil }), nil
}

func (b mcpBackend) readOutline(ctx context.Context, tab string, onlyDialog, all bool) (web.Outline, []web.Tab, error) {
	if w := b.a.wispFor(); w != nil {
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		o, err := w.ReadOutline(ctx, tab, onlyDialog, all)
		if err != nil {
			return web.Outline{}, nil, err
		}
		tabs, err := w.Tabs(ctx)
		return o, tabs, err
	}
	c, err := b.a.browser()
	if err != nil {
		return web.Outline{}, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	o, err := c.ReadOutline(ctx, tab, onlyDialog, all)
	if errors.Is(err, web.ErrNoBrowser) {
		return web.Outline{}, nil, errors.New("Chrome của app chưa mở – dùng probe_page(url) hoặc node open (webBrowser) để mở trang trước")
	}
	if err != nil {
		return web.Outline{}, nil, err
	}
	return o, c.Status(ctx).Tabs, nil
}

// TabShot – chỉ chụp tab đang mở, không bật trình duyệt: không đụng chuột / phím nên mọi mức AI đều dùng được.
func (b mcpBackend) TabShot(ctx context.Context, tab string) (web.TabShot, error) {
	sh, err := b.tabShot(ctx, tab)
	if err == nil {
		err = pageAllowed(sh.URL)
	}
	if err != nil {
		return web.TabShot{}, err
	}
	return sh, nil
}

func (b mcpBackend) tabShot(ctx context.Context, tab string) (web.TabShot, error) {
	if b.a.handingOff() {
		return web.TabShot{}, errHandoff
	}
	if w := b.a.wispFor(); w != nil {
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		return w.Screenshot(ctx, tab)
	}
	c, err := b.a.browser()
	if err != nil {
		return web.TabShot{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	sh, err := c.Screenshot(ctx, tab)
	if errors.Is(err, web.ErrNoBrowser) {
		return web.TabShot{}, errors.New("Chrome của app chưa mở – dùng probe_page(url) hoặc node open (webBrowser) để mở trang trước")
	}
	return sh, err
}

// SyncInfo – sync_status (54 C10): chỉ cờ và số đếm, không tên máy / tên file / lời báo lỗi.
func (b mcpBackend) SyncInfo() mcpsrv.SyncInfo {
	cfg := store.CurrentSettings().Sync
	st := b.a.SyncStatus()
	info := mcpsrv.SyncInfo{
		On: cfg.Any(), LoggedIn: st.LoggedIn, Running: st.Running, LastAt: st.LastAt, Failed: st.LastError != "",
		Conflicts: len(st.Conflicts), Missing: len(st.Missing), Held: len(st.Held),
	}
	if info.On {
		info.Backend = store.SyncBackendDrive
		if cfg.UsesMCP() {
			info.Backend = store.SyncBackendMCP
		}
	}
	return info
}
