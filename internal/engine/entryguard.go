package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"ghosthand/internal/device"
	"ghosthand/internal/model"
	"ghosthand/internal/secrets"
)

// Lượt AI không gõ vào ô mật khẩu (68): hỏi hệ điều hành ô đang nhận phím ngay trước mỗi ký tự / phím in được / lần dán –
// con trỏ có thể nhảy sang ô mật khẩu giữa lúc gõ. Gặp thì dừng gõ và nhờ người ngồi máy tự nhập (handoff). Ngoại lệ duy nhất:
// kịch bản đã lưu, người dùng đã đồng ý cho chạy, và ô chữ của node chỉ gồm đúng một {{secret.<tên>}} – AI không thấy giá trị.
// Nhả phím không bao giờ bị chặn.

// handoffTimeoutMs – chờ người dùng tự nhập tối đa.
const handoffTimeoutMs = 5 * 60 * 1000

// AskHandoff – AskQuestion.Kind: nhờ người dùng tự nhập mật khẩu (nút Xong / Bỏ qua, thẻ hỏi không giành focus).
const AskHandoff = "handoff"

// entryErr – ô đang nhận phím là ô mật khẩu (StepError code protected_entry). Không mang chữ định gõ.
type entryErr struct {
	app   string
	typed int  // số ký tự đã gõ trước khi gặp
	read  bool // node đọc, không phải gõ – không có gì để bàn giao
}

func (e *entryErr) Error() string {
	if e.read {
		return "phần tử là ô mật khẩu – không đọc giá trị"
	}
	return fmt.Sprintf("ô đang nhận phím%s là ô mật khẩu – đã dừng gõ, để người dùng tự nhập", inApp(e.app))
}

func (e *entryErr) detail() map[string]any {
	if e.read {
		return nil
	}
	return map[string]any{"app": e.app, "typed": e.typed}
}

func inApp(app string) string {
	if app == "" {
		return ""
	}
	return " ở " + app
}

// setEntry – đặt lại theo node s (chưa thay biến): node này có được gõ vào ô mật khẩu không.
func (e *Engine) setEntry(s model.Step) {
	e.entryUnknown = false
	e.entrySecret = e.secretEntry && onlySecret(s.Text)
}

// onlySecret – chữ chỉ gồm đúng một {{secret.<tên>}}.
func onlySecret(text string) bool {
	refs := secrets.Refs(text)
	return len(refs) == 1 && strings.TrimSpace(secrets.Expand(text, map[string]string{refs[0]: ""})) == ""
}

// checkEntry – gọi ngay trước khi gửi phím in được / dán; typed = số ký tự node đã gõ. App không trả lời thì cho qua và ghi
// nhận (output.entry = "unknown"): chặn thì hỏng mọi app vẽ tay / game.
func (e *Engine) checkEntry(typed int) error {
	if e.entry == nil || e.entrySecret {
		return nil
	}
	at := e.entryMem.Resolve(e.entry())
	switch at.State {
	case device.EntryProtected:
		return &entryErr{app: at.App, typed: typed}
	case device.EntryUnknown:
		e.entryUnknown = true
	}
	return nil
}

// checkSecretField – node sắp đặt chữ thẳng vào một ô (không qua bàn phím) mà đã biết ô đó có phải ô mật khẩu không.
func (e *Engine) checkSecretField(secret bool, app string) error {
	if !secret || e.entry == nil || e.entrySecret {
		return nil
	}
	return &entryErr{app: app}
}

// typesText – tổ hợp này đưa chữ vào ô: phím in được không kèm Cmd / Ctrl, hoặc phím tắt dán.
func typesText(key string, mods []string) bool {
	has := func(names ...string) bool {
		return slices.ContainsFunc(mods, func(m string) bool { return slices.Contains(names, strings.ToLower(m)) })
	}
	key = strings.ToLower(key)
	if has("cmd", "command", "ctrl", "control") {
		return key == "v"
	}
	return len([]rune(key)) == 1 || key == "space" || strings.HasPrefix(key, "num") && key != "numlock" || key == "insert" && has("shift")
}

// handoff – node vừa bị chặn ở ô mật khẩu: nhờ người ngồi máy tự nhập. Xong → node coi như thành công (handedOff), chạy tiếp node
// sau; Bỏ qua / hết giờ → giữ lỗi protected_entry. Lỗi khác thì trả nguyên.
func (e *Engine) handoff(ctx context.Context, ref string, out map[string]any, err error) (map[string]any, error) {
	var at *entryErr
	if !errors.As(err, &at) || at.read || e.ask == nil {
		return out, err
	}
	a, aerr := e.askWait(ctx, AskQuestion{Kind: AskHandoff, Ref: ref, App: at.app, TimeoutMs: handoffTimeoutMs,
		Message: fmt.Sprintf("AI đang tới ô mật khẩu%s. Bạn tự nhập rồi bấm Xong.", inApp(at.app))})
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	if aerr != nil || a.Answer != model.PortApprove {
		return out, err
	}
	return map[string]any{"handedOff": true}, nil
}

// noteEntry – ghi vào output khi node đã gõ mà app không cho biết ô đang nhận phím là ô gì.
func (e *Engine) noteEntry(out map[string]any) map[string]any {
	if !e.entryUnknown {
		return out
	}
	if out == nil {
		out = map[string]any{}
	}
	out["entry"] = device.EntryUnknown.String()
	return out
}
