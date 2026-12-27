package doctor

import (
	"context"
	"fmt"
	"strings"
	"time"

	"ghosthand/internal/envcheck"
	"ghosthand/internal/mcphost"
)

// Env – cảnh báo môi trường (61 M3, 67): trình duyệt hỏi nơi lưu, hộp thoại đang mở, không nghe được phím / chuột.
func Env(check func() []envcheck.Warning) Probe {
	return Probe{ID: "env", Name: "Môi trường chạy", Run: func(context.Context) Check {
		ws := check()
		if len(ws) == 0 {
			return Check{State: OK}
		}
		var msg, fix []string
		for _, w := range ws {
			msg, fix = append(msg, w.Msg), append(fix, w.Fix)
		}
		return Check{State: Warn, Msg: strings.Join(msg, "; "), Fix: strings.Join(fix, "; ")}
	}}
}

// Call – mục chỉ cần gọi được hay không (cổng API, MCP). on = false: người dùng đang tắt.
func Call(id, name string, on bool, call func(context.Context) error, fix string) Probe {
	return Probe{ID: id, Name: name, Run: func(ctx context.Context) Check {
		if !on {
			return Check{State: Skip, Msg: "đang tắt trong Cài đặt"}
		}
		if err := call(ctx); err != nil {
			return Check{State: Fail, Msg: err.Error(), Fix: fix}
		}
		return Check{State: OK}
	}}
}

// Hosts – app AI nào đang trỏ tới bản Ghosthand không còn (đã dời chỗ).
func Hosts(list func() ([]mcphost.Info, error)) Probe {
	return Probe{ID: "hosts", Name: "Kết nối với app AI", Run: func(context.Context) Check {
		infos, err := list()
		if err != nil {
			return Check{State: Fail, Msg: err.Error()}
		}
		var missing, on []string
		for _, h := range infos {
			switch h.State {
			case mcphost.Missing:
				missing = append(missing, h.Name)
			case mcphost.Connected:
				on = append(on, h.Name)
			}
		}
		switch {
		case len(missing) > 0:
			return Check{State: Fail, Msg: strings.Join(missing, ", ") + " trỏ tới bản Ghosthand không còn ở chỗ cũ", Fix: "Cài đặt → AI → Kết nối: bấm Trỏ về bản này"}
		case len(on) == 0:
			return Check{State: Skip, Msg: "chưa nối app AI nào"}
		}
		return Check{State: OK, Msg: strings.Join(on, ", ")}
	}}
}

// Update – có bản mới không; mất mạng thì bỏ qua.
func Update(check func(context.Context) (string, error)) Probe {
	return Probe{ID: "update", Name: "Phiên bản", Run: func(ctx context.Context) Check {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second) // mạng chậm = bỏ qua, không phải mục treo
		defer cancel()
		version, err := check(ctx)
		switch {
		case err != nil:
			return Check{State: Skip, Msg: "không hỏi được bản mới (mạng?)"}
		case version != "":
			return Check{State: Warn, Msg: "có bản mới " + version, Fix: "Cài đặt → Giới thiệu → Cập nhật"}
		}
		return Check{State: OK}
	}}
}

const lowDisk = 500 << 20

// Disk – chỗ trống của ổ chứa dữ liệu app (ảnh lịch sử chạy, nhật ký).
func Disk(dir string) Probe {
	return Probe{ID: "disk", Name: "Ổ đĩa", Run: func(context.Context) Check {
		free, err := freeSpace(dir)
		if err != nil {
			return Check{State: Skip, Msg: err.Error()}
		}
		if free < lowDisk {
			return Check{State: Warn, Msg: fmt.Sprintf("chỉ còn %d MB trống", free>>20), Fix: "dọn bớt ổ đĩa – hết chỗ thì không lưu được kịch bản và ảnh lịch sử"}
		}
		return Check{State: OK}
	}}
}
