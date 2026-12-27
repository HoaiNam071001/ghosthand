package app

import (
	"errors"
	"os"

	"ghosthand/internal/mcphost"
	"ghosthand/internal/store"
)

// Nối / gỡ Ghosthand ở các app AI (bước 76 C4–C5, internal/mcphost): Cài đặt → AI → Kết nối.

func hostEnv() (mcphost.Env, string, error) {
	exe, err := os.Executable()
	if err != nil {
		return mcphost.Env{}, "", err
	}
	env, err := mcphost.System()
	return env, exe, err
}

// MCPHosts – các app AI biết cách nối + trạng thái từng app.
func (a *App) MCPHosts() ([]mcphost.Info, error) {
	env, exe, err := hostEnv()
	if err != nil {
		return nil, err
	}
	return mcphost.List(env, exe), nil
}

// ConnectMCPHost thêm mục ghosthand vào cấu hình của app AI; replace = người dùng đồng ý thay mục đang trỏ nơi khác.
// File không tự sửa được → trạng thái manual kèm đoạn dán tay, không phải lỗi.
func (a *App) ConnectMCPHost(id string, replace bool) (mcphost.Info, error) {
	env, exe, err := hostEnv()
	if err != nil {
		return mcphost.Info{}, err
	}
	return manualIsState(mcphost.Connect(env, id, exe, replace))
}

// DisconnectMCPHost bỏ mục ghosthand trỏ tới chính bản này.
func (a *App) DisconnectMCPHost(id string) (mcphost.Info, error) {
	env, exe, err := hostEnv()
	if err != nil {
		return mcphost.Info{}, err
	}
	return manualIsState(mcphost.Disconnect(env, id, exe))
}

func manualIsState(in mcphost.Info, err error) (mcphost.Info, error) {
	var me *mcphost.ManualError
	if errors.As(err, &me) {
		return me.Info, nil
	}
	return in, err
}

// MCPClients – đoạn cấu hình mẫu cho từng client AI (exe của app + --mcp; HTTP khi API cho chương trình khác bật).
func (a *App) MCPClients() ([]mcphost.ClientConfig, error) {
	_, exe, err := hostEnv()
	if err != nil {
		return nil, err
	}
	port, api := 0, store.CurrentSettings().API
	if api.Enabled {
		port = api.Port
	}
	return mcphost.ClientConfigs(exe, port, api.Token), nil
}
