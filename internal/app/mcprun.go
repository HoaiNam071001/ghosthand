package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	"strconv"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"ghosthand/internal/annotate"
	"ghosthand/internal/device"
	"ghosthand/internal/element"
	"ghosthand/internal/engine"
	"ghosthand/internal/model"
	"ghosthand/internal/session"
	"ghosthand/internal/store"
	"ghosthand/internal/vision"
)

// AI chạy kịch bản qua MCP (bước 31b): công tắc AI trong Cài đặt (store.MCPSettings) – chỉ soạn / hỏi trước khi chạy /
// tự chạy. Hỏi: event "ai:ask" → hộp hỏi (AIRunDialog.tsx) → AnswerAIRun. Trần thời gian mỗi lượt theo Cài đặt;
// thao tác nguy hiểm vẫn theo AllowDanger như mọi nguồn chạy.

const aiAskTimeout = 90 * time.Second

// Câu trả lời hộp hỏi (AnswerAIRun).
const (
	aiAllowOnce   = "once"
	aiAllowScript = "script" // cho phép kịch bản này đến khi đóng app
	aiDeny        = "deny"
)

// AIAsk – nội dung hộp hỏi "AI muốn chạy kịch bản" (event ai:ask).
type AIAsk struct {
	ID      string       `json:"id"`
	Script  string       `json:"script"`
	Path    string       `json:"path"`
	Steps   int          `json:"steps"`
	From    string       `json:"from,omitempty"`    // ref node bắt đầu
	StopAt  string       `json:"stopAt,omitempty"`  // ref node dừng
	Nodes   []string     `json:"nodes,omitempty"`   // ref cụm node
	Resume  bool         `json:"resume,omitempty"`  // chạy tiếp với kết quả lần trước
	Batch   []string     `json:"batch,omitempty"`   // run_batch (61 M2): tên các kịch bản của lượt – hỏi một lần cả lượt
	Changed bool         `json:"changed,omitempty"` // file đã đổi nội dung từ lần cho phép trước (56 A1)
	Update  *AIUpdateAsk `json:"update,omitempty"`  // update_app install (59 U5) – hỏi cài bản mới thay vì chạy kịch bản
	hash    string       // runHash – rỗng (run_batch, update_app) = không nhớ được quyền
}

// AIUpdateAsk – bản đang chạy → bản sẽ cài (hộp hỏi update_app).
type AIUpdateAsk struct {
	Current string `json:"current"`
	Latest  string `json:"latest"`
	Notes   string `json:"notes,omitempty"`
}

// aiGate – các câu hỏi đang chờ + kịch bản đã cho phép đến khi đóng app.
type aiGate struct {
	mu      sync.Mutex
	n       int
	pending map[string]chan string
	allowed allowList // aiallow.go
}

var errAIDenied = errors.New("người dùng không cho AI chạy kịch bản này – hỏi người dùng trước khi thử lại")

// aiAllowed hỏi quyền theo mức chạy của AI; nil = được chạy.
func (a *App) aiAllowed(ask AIAsk) error {
	switch store.CurrentSettings().MCP.RunMode() {
	case store.AIRunEdit:
		return errors.New("Cài đặt của app chỉ cho AI soạn kịch bản, không cho chạy – người dùng tự bấm Chạy (open_in_app)")
	case store.AIRunGuide:
		if ask.Update == nil { // lượt chạy không bấm / gõ được gì (session.Deps.GuideOnly)
			return nil
		}
	case store.AIRunAuto:
		return nil
	}
	g := &a.ai
	g.mu.Lock()
	ok, changed := g.allowed.check(ask.Path, ask.hash)
	if ok {
		g.mu.Unlock()
		return nil
	}
	ask.Changed = changed
	g.n++
	ask.ID = strconv.Itoa(g.n)
	ch := make(chan string, 1)
	g.pending[ask.ID] = ch
	g.mu.Unlock()
	defer func() {
		g.mu.Lock()
		delete(g.pending, ask.ID)
		g.mu.Unlock()
	}()

	a.showMain()
	a.emit("ai:ask", ask)
	select {
	case ans := <-ch:
		switch ans {
		case aiAllowScript:
			g.mu.Lock()
			g.allowed.allow(ask.Path, ask.hash)
			g.mu.Unlock()
			return nil
		case aiAllowOnce:
			return nil
		}
		return errAIDenied
	case <-time.After(aiAskTimeout):
		a.emit("ai:ask-timeout", ask.ID)
		return errors.New("người dùng chưa trả lời câu hỏi cho phép chạy (hết 90 giây)")
	}
}

// AnswerAIRun – người dùng trả lời hộp hỏi id: once | script | deny.
func (a *App) AnswerAIRun(id, answer string) {
	a.ai.mu.Lock()
	ch := a.ai.pending[id]
	a.ai.mu.Unlock()
	if ch != nil {
		select { // bấm trả lời hai lần (nút + Enter) – lần sau bỏ, không chặn
		case ch <- answer:
		default:
		}
	}
}

// stopAIRun – công tắc AI vừa chuyển về Tắt / Chỉ soạn / Hướng dẫn: huỷ lượt AI đang chạy, quên các kịch bản đã cho phép.
func (a *App) stopAIRun(m store.MCPSettings) {
	if mode := m.RunMode(); m.Enabled && mode != store.AIRunEdit && mode != store.AIRunGuide {
		return
	}
	if st, err := a.sess.Status(""); err == nil && !st.Done() && st.Source == session.SourceAI {
		a.sess.Stop(st.RunID, session.StopBySettings)
	}
	a.ai.mu.Lock()
	a.ai.allowed.clear()
	a.ai.mu.Unlock()
}

// secretEntryOK – kịch bản đã lưu (không phải bản AI thử) vừa qua hộp hỏi / đã được cho phép: người dùng biết nó sẽ chạy nên
// {{secret.x}} được gõ vào ô mật khẩu. Mức Tự chạy (và trợ lý Tự làm) không hỏi ai nên không tính là đã đồng ý.
func secretEntryOK(sc model.Script, path string) bool {
	return path != "" && !sc.IsTrial() && store.CurrentSettings().MCP.RunMode() == store.AIRunAsk
}

// approveKey – “Luôn cho ở kịch bản này” nhớ theo đúng nội dung; bản tạm / bản AI thử thì không nhớ được (AI viết lại lúc nào cũng được).
func approveKey(sc model.Script, path string) string {
	if path == "" || sc.IsTrial() {
		return ""
	}
	return runHash(sc)
}

// Run – mcpsrv.Backend: đọc file, hỏi quyền, chạy với trần thời gian của AI.
func (b mcpBackend) Run(sc model.Script, path string, values map[string]any, opt session.Options) (string, error) {
	refs := map[string]string{}
	for _, s := range sc.Steps {
		refs[s.ID] = s.Ref
	}
	ask := AIAsk{Script: sc.Name, Path: path, Steps: len(sc.Steps), From: refs[opt.From], StopAt: refs[opt.StopAt], Resume: opt.SeedRun != "", hash: runHash(sc)}
	for _, id := range opt.Nodes {
		ask.Nodes = append(ask.Nodes, refs[id])
	}
	unasked := b.a.assistantAuto(opt.Token)
	if !unasked {
		if err := b.a.aiAllowed(ask); err != nil {
			return "", err
		}
	}
	opt.MaxMinutes = store.CurrentSettings().MCP.Limit()
	opt.SecretEntry = !unasked && secretEntryOK(sc, path)
	opt.ApproveKey = approveKey(sc, path)
	noteTrialUsed(sc, path)
	id, err := b.a.sess.Start(sc, values, opt)
	if errors.Is(err, session.ErrBusy) {
		return "", fmt.Errorf("%w – chờ lần chạy đang diễn ra xong (wait_run) hoặc stop_run", err)
	}
	return id, err
}

func (b mcpBackend) Wait(ctx context.Context, id string) error {
	_, err := b.a.sess.Wait(ctx, id)
	return err
}
func (b mcpBackend) Trace(id string) (session.Trace, error) { return b.a.sess.Trace(id) }
func (b mcpBackend) Stop(id string) bool                    { return b.a.sess.Stop(id, session.StopByAI) }

// Capture – chụp vùng r; cửa sổ app đang ở màn chính thì vẫn chụp như người dùng thấy (không ẩn – AI cần thấy cả app).
func (b mcpBackend) Capture(r model.Rect) (image.Image, []string, error) {
	if b.a.handingOff() {
		return nil, nil, errHandoff
	}
	if err := device.CaptureArea(r, device.Displays()); err != nil {
		return nil, nil, err
	}
	img, masked, err := eyes.Capture(r)
	if err != nil {
		return nil, nil, err
	}
	img, hidden := b.a.hideSecret(img, r)
	if masked {
		hidden = append(hidden, "app người dùng ẩn với AI")
	}
	return img, hidden, nil
}
func (b mcpBackend) ReadText(img image.Image) ([]vision.TextLine, error) {
	return device.SystemOCR{}.ReadText(img)
}
func (b mcpBackend) Elements(app string) ([]element.Node, error) {
	if b.a.handingOff() {
		return nil, errHandoff
	}
	return eyes.AsElements().Elements(app)
}
func (b mcpBackend) FindImage(s model.Step, area model.Rect) (engine.FindResult, error) {
	sc := model.Script{Region: &area}
	aiDef, aiSecrets := aiOptions(s)
	return engine.New(nil, sc, engine.Options{Screen: device.MainScreen(), Displays: device.Displays(), AIDefault: aiDef, Secrets: aiSecrets, View: &eyes}).FindOnce(s)
}

func (b mcpBackend) LookOptions() (engine.Options, error) {
	if b.a.handingOff() {
		return engine.Options{}, errHandoff
	}
	return engine.Options{Screen: device.MainScreen(), Displays: device.Displays(), View: &eyes}, nil
}

// showTargetsFor – đủ để đọc vài con số rồi tự mất.
const showTargetsFor = 12 * time.Second

func (b mcpBackend) ShowTargets(shapes []annotate.Shape) error {
	if st, err := b.a.sess.Status(""); err == nil && !st.Done() { // hình của lượt đang chạy (Chỉ chỗ, thẻ duyệt) quan trọng hơn
		return session.ErrBusy
	}
	return annotate.ShowFor(shapes, showTargetsFor)
}
func (b mcpBackend) TemplateScale(img image.Image, r model.Rect) float64 {
	return device.TemplateScale(img, r)
}
func (b mcpBackend) MousePosition() (int, int)            { return device.Location() }
func (b mcpBackend) Windows() ([]model.WindowInfo, error) { return eyes.List() }

// showMain – đưa màn chính lên (hộp hỏi cần chỗ).
func (a *App) showMain() {
	runtime.WindowUnminimise(a.ctx)
	runtime.WindowShow(a.ctx)
}
