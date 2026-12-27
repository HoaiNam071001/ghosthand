package session

import (
	"image"
	"net/url"
	"strings"
	"sync"
	"unicode/utf8"

	"ghosthand/internal/engine"
	"ghosthand/internal/model"
)

// Dòng thời gian của lượt AI (76 C6): đổi kết quả node + việc đang làm (Activity) thành các mốc RunEvent cho store.AILog.
// Không ghi chữ đã gõ, phím đã bấm, output của node.

// Timeline nhận một mốc kèm ảnh nhỏ trước / sau (có thể nil).
type Timeline func(ev model.RunEvent, before, after image.Image)

type timeline struct {
	m     *Manager
	runID string
	steps map[string]model.Step

	mu      sync.Mutex
	halting string // đang đứng chờ người dùng: loại mốc đã ghi, "" = AI đang làm
}

// newTimeline – nil khi không phải lượt AI hoặc không có nơi ghi; mọi method chịu được nil.
func (m *Manager) newTimeline(r *run) *timeline {
	if m.deps.Timeline == nil || r.status.Source != SourceAI {
		return nil
	}
	t := &timeline{m: m, runID: r.status.RunID, steps: map[string]model.Step{}}
	for _, s := range r.sc.Steps {
		t.steps[s.ID] = s
	}
	return t
}

func (t *timeline) add(ev model.RunEvent, before, after image.Image) {
	if t == nil {
		return
	}
	ev.At, ev.RunID = t.m.deps.Now(), t.runID
	t.m.deps.Timeline(ev, before, after)
}

func (t *timeline) node(res model.StepResult, clip *engine.PressClip) {
	if t == nil {
		return
	}
	s := t.steps[res.NodeID]
	ev := model.RunEvent{Kind: model.EvNode, Ref: res.Ref, Type: s.Type, Name: s.Name, What: stepTarget(s, res.Input), Status: res.Status, Ms: res.DurationMs, Effect: res.Effect}
	typed := s.Type == model.StepText || s.Type == model.StepWebType
	if typed {
		ev.Chars = typedLen(s, res.Input)
	}
	if res.Error != nil {
		ev.Code = res.Error.Code
		if !typed { // lời lỗi của node gõ có thể nhắc lại chữ định gõ
			ev.Msg = cut(res.Error.Message, 300)
		}
	}
	var before, after image.Image
	if clip != nil && clip.Size.W > 0 && clip.Size.H > 0 {
		before, after = clip.Before, clip.After
		ev.Clip = &model.Clip{X: float64(clip.At.X) * 100 / float64(clip.Size.W), Y: float64(clip.At.Y) * 100 / float64(clip.Size.H)}
	}
	t.add(ev, before, after)
}

var haltKinds = map[string]string{DoingApproving: model.EvAsk, DoingHandoff: model.EvHandoff, DoingGuiding: model.EvGuide, DoingPaused: model.EvPause}

// doing – việc đang làm đổi loại: ghi lúc bắt đầu chờ người dùng và lúc AI làm tiếp.
func (t *timeline) doing(a Activity, touchBy string) {
	if t == nil {
		return
	}
	kind := haltKinds[a.Doing]
	t.mu.Lock()
	was := t.halting
	t.halting = kind
	t.mu.Unlock()
	switch {
	case kind == was:
	case kind == "":
		if a.Doing == DoingActing || a.Doing == DoingWaiting {
			t.add(model.RunEvent{Kind: model.EvResume}, nil, nil)
		}
	default:
		ev := model.RunEvent{Kind: kind, What: cut(a.What, 200)}
		if kind == model.EvPause && a.PausedBy == engine.PausedTouch {
			ev.By = touchBy
		}
		t.add(ev, nil, nil)
	}
}

// stepTarget – thứ node nhắm tới, cho người đọc nhận ra; URL chỉ giữ tên miền (đường dẫn hay chứa mã riêng).
func stepTarget(s model.Step, input map[string]any) string {
	pick := func(name, raw string) string {
		if v, ok := input[name].(string); ok {
			return v
		}
		return raw
	}
	var what string
	switch {
	case s.FindText != "" && s.FindBy == model.FindByText:
		what = pick("findText", s.FindText)
	case s.Type == model.StepOpen:
		what = pick("target", s.Target)
	case s.URL != "":
		what = pick("url", s.URL)
	case len(s.Selectors) > 0:
		what = s.Selectors[0]
	case s.AppName != "":
		what = pick("appName", s.AppName)
	case s.WinTitle != "":
		what = pick("winTitle", s.WinTitle)
	}
	if u, err := url.Parse(what); err == nil && u.Host != "" {
		what = u.Host
	}
	return cut(what, 80)
}

func typedLen(s model.Step, input map[string]any) int {
	if v, ok := input["text"].(string); ok {
		return utf8.RuneCountInString(v)
	}
	return utf8.RuneCountInString(s.Text)
}

func cut(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
