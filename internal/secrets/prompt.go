package secrets

import (
	"context"
	"errors"
)

// ErrLocked – macOS muốn hỏi mật khẩu trước khi cho đọc (vd vừa cập nhật app), mà lời gọi này không được bật hộp hỏi.
var ErrLocked = errors.New("macOS cần bạn cho phép Ghosthand đọc Keychain – mở cửa sổ Ghosthand, hộp hỏi hiện ra thì bấm Always Allow")

type noPromptKey struct{}

// NoPrompt – việc chạy nền: không bật hộp mật khẩu lên giữa lúc người dùng hoặc AI đang làm việc khác, trả ErrLocked.
func NoPrompt(ctx context.Context) context.Context {
	return context.WithValue(ctx, noPromptKey{}, true)
}

func mayPrompt(ctx context.Context) bool { return ctx.Value(noPromptKey{}) == nil }
