package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"net/http"
	"os"
	"time"

	"ghosthand/internal/device"
	"ghosthand/internal/doctor"
	"ghosthand/internal/envcheck"
	"ghosthand/internal/model"
	"ghosthand/internal/perm"
	"ghosthand/internal/store"
	"ghosthand/internal/update"
)

// Tự khám (bước 76 C1–C2, internal/doctor): nút Kiểm tra tất cả, `ghosthand doctor` (GET /doctor), check_permissions.
// Luôn chạy trong app: quyền macOS gắn theo app, hỏi từ Terminal thì ra quyền của Terminal.

// Doctor khám mọi mục (vài giây).
func (a *App) Doctor() []doctor.Check {
	perms := perm.Check(perm.System{})
	cs := append(doctor.PermChecks(perms), doctor.Run(context.Background(), a.probes(perms, true))...)
	logChecks(cs)
	return cs
}

// Doctor cho AI: chỉ mục có vấn đề. Quyền và môi trường check_permissions đã trả riêng; bản mới không liên quan việc soạn.
func (b mcpBackend) Doctor() []doctor.Check {
	return doctor.Problems(doctor.Run(context.Background(), b.a.probes(perm.Check(perm.System{}), false)))
}

func (a *App) probes(perms []perm.Item, full bool) []doctor.Probe {
	granted := func(id perm.ID) bool {
		return doctor.PermState(perms, id) != perm.Denied && doctor.PermState(perms, id) != perm.Unknown
	}
	dir, _ := store.ConfigDir()
	ps := []doctor.Probe{
		doctor.Capture(granted(perm.ScreenRecording), func() (image.Image, error) { return device.RobotgoScreen{}.Capture(device.MainScreen()) }),
		doctor.OCR(readLines),
		doctor.Tree(granted(perm.Accessibility), func() (int, error) {
			nodes, err := device.SystemElements{}.Elements("")
			return len(nodes), err
		}, device.ErrNoWindow, device.ErrAppNotFound),
	}
	ps = append(ps, doctor.OS()...)
	if full {
		ps = append(ps, doctor.Env(func() []envcheck.Warning { return envWarnings(nil, device.SystemWindows{}) }))
	}
	ps = append(ps,
		doctor.Call("api", "Cổng cho dòng lệnh", true, pingHealth, "mở lại Ghosthand"),
		doctor.Call("mcp", "MCP cho AI", store.CurrentSettings().MCP.Enabled, pingMCP, "tắt rồi bật lại MCP trong Cài đặt → AI, hoặc mở lại Ghosthand"),
		doctor.Hosts(a.MCPHosts))
	if full {
		ps = append(ps, doctor.Update(newVersion))
	}
	return append(ps, doctor.Disk(dir))
}

func readLines(img image.Image) ([]string, error) {
	lines, err := device.SystemOCR{}.ReadText(img)
	var out []string
	for _, l := range lines {
		out = append(out, l.Text)
	}
	return out, err
}

func newVersion(ctx context.Context) (string, error) {
	info, err := update.Check(ctx, "")
	if err != nil || !info.Newer {
		return "", err
	}
	return info.Latest, nil
}

// pingHealth đi đúng đường của CLI: đọc api.json rồi gọi cổng ghi trong đó.
func pingHealth(ctx context.Context) error { return callSelf(ctx, "GET", "/health", nil) }

func pingMCP(ctx context.Context) error {
	return callSelf(ctx, "POST", "/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{
		"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "ghosthand-doctor", "version": update.Version}}})
}

func callSelf(ctx context.Context, method, path string, body any) error {
	info, err := store.ReadAPIInfo()
	if err != nil {
		return fmt.Errorf("không đọc được api.json: %w", err)
	}
	if info.PID != os.Getpid() {
		return errors.New("api.json là của một bản Ghosthand khác đang mở cùng lúc")
	}
	b, _ := json.Marshal(body) // chỉ map chữ dựng ở trên
	req, err := http.NewRequestWithContext(ctx, method, fmt.Sprintf("http://127.0.0.1:%d%s", info.Port, path), bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+info.Token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	res, err := (&http.Client{Timeout: 2 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("cổng local trả mã %d", res.StatusCode)
	}
	return nil
}

func (a *App) handleDoctor(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(a.Doctor())
}

// envWarnings – ws của người dùng hay của AI (app ẩn không được lộ tên cửa sổ).
func envWarnings(sc *model.Script, windows device.Windows) []envcheck.Warning {
	app, _ := store.BrowserProfile()
	ws, _ := windows.List() // không đọc được cửa sổ thì chỉ bỏ phần dò cửa sổ
	return envcheck.Check(sc, envcheck.Env{Windows: ws, NoTouch: !device.HasPhysicalSensor(), Downloads: envcheck.DownloadPrompts(envcheck.Profiles(app), os.ReadFile)})
}
