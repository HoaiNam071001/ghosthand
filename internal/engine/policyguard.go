package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"ghosthand/internal/annotate"
	"ghosthand/internal/device"
	"ghosthand/internal/model"
	"ghosthand/internal/policy"
	"ghosthand/internal/risk"
	"ghosthand/internal/script"
	"ghosthand/internal/secrets"
)

// Chính sách AI (70): luật của người dùng (policy.Rules) xét ngay trước mỗi thao tác của lượt AI. Bấm / gõ xét ở policypress.go
// (sát lúc nhấn, khi đã biết app đích), node khác ở policystep.go. File này: quyết định, hỏi người dùng, kiểm lại sau khi họ duyệt.

// AskApprove – AskQuestion.Kind: AI sắp làm việc cần người dùng duyệt (Cho lần này / Luôn cho / Không).
const AskApprove = "approve"

// approveTimeoutMs – chờ người dùng duyệt tối đa.
const approveTimeoutMs = 90 * 1000

// guarding – trạng thái xét luật của node đang chạy.
type guarding struct {
	rules     func() policy.Rules // Options.Policy; nil = không áp (người dùng tự chạy, hẹn giờ, CLI)
	key       string              // Options.ApproveKey
	ref       string
	class     policy.Class
	consented bool            // người dùng đã đồng ý thao tác này trước lượt chạy (DangerOps) – không hỏi lần hai, vẫn chịu luật Cấm
	secret    bool            // node gõ {{secret.…}}
	hint      string          // chữ mà node tìm đã khớp – nhãn dự phòng của chỗ sắp bấm
	web       bool            // đang bấm phần tử của node web: host là trang của nó
	host      string          //
	path      []model.Point   // kéo / vẽ: các điểm sẽ đi qua
	ok        map[string]bool // việc đã duyệt trong node này
	seen      pressSeen
	unknown   bool // có lần bấm không biết nhãn nút
}

// policyErr – luật hoặc chính người dùng không cho (StepError code policy_denied).
type policyErr struct {
	rule, app, host string
	byUser          bool // người dùng vừa bấm Không
}

func (e *policyErr) Error() string {
	on := ""
	if e.app+e.host != "" {
		on = fmt.Sprintf(" (%s)", e.app+e.host)
	}
	if e.byUser {
		return fmt.Sprintf("người dùng không cho làm việc này%s – đừng thử cách khác, hỏi họ muốn làm gì", on)
	}
	return fmt.Sprintf("người dùng đã giới hạn AI: %s%s – chưa làm gì; đừng thử cách khác, báo người dùng (họ sửa ở Cài đặt → AI → Giới hạn AI)", e.rule, on)
}

func (e *policyErr) detail() map[string]any {
	d := map[string]any{"rule": e.rule}
	if e.app != "" {
		d["app"] = e.app
	}
	if e.host != "" {
		d["host"] = e.host
	}
	return d
}

// approvalErr – hết giờ chờ duyệt (StepError code approval_timeout).
type approvalErr struct{ what string }

func (e *approvalErr) Error() string {
	return fmt.Sprintf("%s cần người dùng duyệt nhưng %d giây không ai trả lời – chưa làm gì", e.what, approveTimeoutMs/1000)
}

// setGuard – đầu node s (chưa thay biến), một lần cho mọi lần thử: việc đã duyệt thì thử lại không hỏi nữa.
func (e *Engine) setGuard(s model.Step) {
	if e.guard.rules == nil {
		return
	}
	e.guard = guarding{rules: e.guard.rules, key: e.guard.key, ref: s.Ref, class: policy.ClassOf(s.Type), secret: len(secrets.Refs(s.Text)) > 0,
		consented: e.allowDanger && script.IsDanger(s), hint: e.foundText(s), ok: map[string]bool{}}
}

// foundText – chữ mà node s (hoặc node nó lấy chỗ bấm) tìm trên màn hình.
func (e *Engine) foundText(s model.Step) string {
	if s.Type == model.StepClickImage && s.ImageSource != model.ImageFromSearch {
		if s.Dx != 0 || s.Dy != 0 {
			return ""
		}
		return e.foundText(e.byID[s.ImageFrom])
	}
	if s.Type != model.StepClickImage && len(s.Points) > 0 {
		if m := nodeRefRe.FindStringSubmatch(s.Points[0].XVar); m != nil {
			if from := e.byID[e.idOf(m[1])]; from.ID != s.ID && len(from.Points) == 0 {
				return e.foundText(from)
			}
		}
	}
	if s.FindBy == model.FindByText && s.Dx == 0 && s.Dy == 0 { // bấm lệch khỏi chữ: chữ đó không phải nhãn nút
		return s.FindText
	}
	return ""
}

// question – nội dung thẻ duyệt.
type question struct {
	what   string // "Bấm “Thanh toán”"
	label  string
	window string
	text   string       // chữ sắp gõ
	secret bool         // gõ mật khẩu đã lưu vào ô thường
	at     *model.Point // chỗ sắp bấm: kèm ảnh, duyệt xong so lại ảnh
}

// decide áp kết quả v cho việc a: cho qua, báo lỗi, hoặc hỏi người dùng rồi chờ. asked = vừa hỏi – nơi gọi phải xét lại vì
// trong lúc chờ màn hình có thể đã đổi.
func (e *Engine) decide(ctx context.Context, a policy.Action, v policy.Verdict, q question) (asked bool, err error) {
	g := &e.guard
	app := ""
	if len(a.Apps) > 0 {
		app = a.Apps[0].String()
	}
	if v.Do == policy.Deny {
		d := &policyErr{rule: v.Rule}
		if d.app = v.On; a.Host != "" && v.On == a.Host {
			d.app, d.host = "", v.On
		}
		return false, d
	}
	key := strings.Join([]string{g.ref, v.Rule, app, a.Host, q.label}, "\x00")
	if v.Do == policy.Allow || g.consented || g.ok[key] {
		return false, nil
	}
	if app != "" {
		q.what += " trong " + app
	}
	if e.ask == nil {
		return false, &policyErr{rule: v.Rule + ", không có người ngồi máy để duyệt", app: app}
	}
	ask := AskQuestion{Kind: AskApprove, Ref: g.ref, TimeoutMs: approveTimeoutMs, Message: e.mask.str(q.what), Class: string(a.Class), Rule: v.Rule, Risky: a.Risk == risk.High, Secret: q.secret,
		Label: e.mask.str(q.label), App: app, Host: a.Host, Window: q.window, Chars: len([]rune(q.text)), Preview: visible(e.mask.str(q.text))}
	if g.key != "" {
		ask.Key = g.key + "\x00" + key
	}
	var before *pressShot
	if q.at != nil {
		before = e.shotAround(*q.at)
		ask.Shot = before.card
	}
	if q.at != nil && e.annotate != nil { // khung quanh chỗ sắp bấm, cùng lúc với thẻ
		if e.annotate([]annotate.Shape{{Kind: annotate.Box, Box: model.Rect{X: q.at.X - approveBox/2, Y: q.at.Y - approveBox/2, W: approveBox, H: approveBox}}}) == nil {
			defer e.annotate(nil)
		}
	}
	ans, err := e.askWait(ctx, ask)
	switch {
	case ctx.Err() != nil:
		return true, ctx.Err()
	case errors.Is(err, context.DeadlineExceeded):
		return true, &approvalErr{q.what}
	case err != nil:
		return true, err
	case ans.Answer != model.PortApprove:
		return true, &policyErr{rule: v.Rule, app: app, byUser: true}
	}
	g.ok[key], e.burst.asked = true, true
	if q.at != nil {
		return true, e.sameAsApproved(ctx, before)
	}
	return true, Sleep(ctx, approveSettleMs)
}

// Sau khi duyệt: app đích lấy lại focus, chuột về chỗ cũ (nút sáng lên như lúc hỏi) rồi mới so ảnh.
const (
	approveSettleMs = 150
	approveBox      = 40 // khung vẽ quanh chỗ sắp bấm
	approveTries    = 4
	approveDiffMax  = 5.0 // % điểm ảnh quanh chỗ bấm được phép khác lúc hỏi
)

// sameAsApproved – chỗ sắp bấm còn đúng như lúc người dùng xem thẻ.
func (e *Engine) sameAsApproved(ctx context.Context, before *pressShot) error {
	if err := Sleep(ctx, approveSettleMs); err != nil {
		return err
	}
	if err := e.gate.wait(ctx); err != nil {
		return err
	}
	if err := e.in.Move(e.last.X, e.last.Y); err != nil {
		return err
	}
	for i := 1; ; i++ {
		if err := Sleep(ctx, approveSettleMs); err != nil {
			return err
		}
		if err := e.checkTarget(ctx); err != nil {
			return err
		}
		if before.same(e.shotAround(e.last)) {
			return nil
		}
		if i == approveTries {
			got := device.Target{}
			if e.target.hit != nil {
				got = *e.target.hit
			}
			return &targetErr{want: got, got: got, at: e.last, redrawn: true}
		}
	}
}

// visible – chữ cho người duyệt đọc: ký tự vô hình / đảo chiều in thành mã, để không giấu được gì trong thẻ.
func visible(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r != '\n' && r != '\t' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r)) {
			fmt.Fprintf(&b, `\u%04x`, r)
			continue
		}
		b.WriteRune(r)
	}
	return cut(b.String(), 2000)
}

// noteRisk – ghi vào output của node bấm: có luật hỏi nút hậu quả lớn nhưng không biết nhãn chỗ vừa bấm.
func (e *Engine) noteRisk(out map[string]any) map[string]any {
	if !e.guard.unknown {
		return out
	}
	if out == nil {
		out = map[string]any{}
	}
	out["risk"] = "unknown"
	return out
}

// pressSeen – kết quả nhận nhãn gần nhất: bấm liên tiếp một chỗ không hỏi lại từng lần.
type pressSeen struct {
	at     model.Point
	window uint64
	when   time.Time
	label  string
	level  risk.Level
}
