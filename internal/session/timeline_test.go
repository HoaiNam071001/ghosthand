package session

import (
	"context"
	"encoding/json"
	"image"
	"strings"
	"sync"
	"testing"
	"time"

	"ghosthand/internal/engine"
	"ghosthand/internal/model"
	"ghosthand/internal/model/modeltest"
	"ghosthand/internal/script/scripttest"
)

type notes struct {
	mu  sync.Mutex
	evs []model.RunEvent
}

func (n *notes) add(ev model.RunEvent, _, _ image.Image) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.evs = append(n.evs, ev)
}

func (n *notes) kinds() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	var out []string
	for _, e := range n.evs {
		out = append(out, e.Kind)
	}
	return strings.Join(out, " ")
}

// Lượt AI có bắt đầu, từng node, kết thúc; chữ đã gõ chỉ còn số ký tự. Lượt người dùng không ghi gì.
func TestTimelineOfAIRun(t *testing.T) {
	m, _, _ := testManager(t)
	n := &notes{}
	m.deps.Timeline = n.add
	sc := scripttest.Linear(model.Script{Name: "Thử", Loops: 1, Steps: []model.Step{
		modeltest.Step(model.StepText, func(s *model.Step) { s.Text, s.DelayAfter = "Bí mật nhé", 0 }),
	}})
	for _, src := range []string{SourceUser, SourceAI} {
		id, err := m.Start(sc, nil, Options{Source: src, NoHistory: true})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := m.Wait(context.Background(), id); err != nil {
			t.Fatal(err)
		}
	}
	for end := time.Now().Add(2 * time.Second); !strings.HasSuffix(n.kinds(), "end") && time.Now().Before(end); { // mốc kết thúc ghi ngay sau khi Wait trả về
		time.Sleep(time.Millisecond)
	}
	if got := n.kinds(); got != "start node end" {
		t.Fatalf("%s", got)
	}
	b, _ := json.Marshal(n.evs)
	if strings.Contains(string(b), "Bí mật") || n.evs[1].Chars != 10 || n.evs[1].Status != model.StatusSuccess {
		t.Errorf("%s", b)
	}
}

func TestTimelineHalts(t *testing.T) {
	m, _, _ := testManager(t)
	n := &notes{}
	m.deps.Timeline = n.add
	tl := &timeline{m: m, runID: "r"}
	for _, a := range []Activity{{Doing: DoingActing}, {Doing: DoingWaiting}, {Doing: DoingApproving, What: "Bấm “Gửi”"}, {Doing: DoingActing},
		{Doing: DoingPaused, PausedBy: engine.PausedTouch}, {Doing: DoingPaused, PausedBy: engine.PausedTouch, What: "x"}, {Doing: DoingWaiting}, {Doing: DoingPaused}, {Doing: DoingStopped}} {
		tl.doing(a, "mouse")
	}
	if got := n.kinds(); got != "ask resume pause resume pause" {
		t.Errorf("%s", got)
	}
	if n.evs[0].What != "Bấm “Gửi”" || n.evs[2].By != "mouse" || n.evs[4].By != "" {
		t.Errorf("%+v", n.evs)
	}
}

func TestStepTarget(t *testing.T) {
	for want, s := range map[string]model.Step{
		"Gửi":     {Type: model.StepClickImage, FindBy: model.FindByText, FindText: "Gửi"},
		"a.vn":    {Type: model.StepOpen, Target: "https://a.vn/duong-dan?token=abc"},
		"Ghi chú": {Type: model.StepOpen, Target: "Ghi chú"},
		"":        {Type: model.StepText, Text: "chữ gõ"},
	} {
		if got := stepTarget(s, nil); got != want {
			t.Errorf("%q, cần %q", got, want)
		}
	}
}
