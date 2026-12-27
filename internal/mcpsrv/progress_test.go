package mcpsrv

import (
	"strings"
	"testing"

	"ghosthand/internal/model"
)

func clickStep(x, y int) model.Step {
	return model.Step{ID: "a", Ref: "n1", Type: model.StepClick, Points: []model.Point{{X: x, Y: y}}}
}

func outcome(v string) []model.StepResult {
	return []model.StepResult{{Status: model.StatusSuccess, Effect: &model.Effect{Verdict: v}}}
}

func TestIdleWatch(t *testing.T) {
	type act struct {
		s model.Step
		v string
	}
	key := func(k string) model.Step { return model.Step{Type: model.StepKey, Keys: []string{k}} }
	for name, c := range map[string]struct {
		did  []act
		next model.Step
		code string
	}{
		"ba cú bấm khác nhau không tác dụng": {[]act{{clickStep(10, 10), "none"}, {clickStep(300, 10), "none"}, {clickStep(10, 300), "none"}}, clickStep(500, 500), "no_progress"},
		"mới hai lần":              {[]act{{clickStep(10, 10), "none"}, {clickStep(300, 10), "none"}}, clickStep(500, 500), ""},
		"giữa chừng có tác dụng":   {[]act{{clickStep(10, 10), "none"}, {clickStep(10, 10), "seen"}, {clickStep(10, 10), "none"}, {clickStep(10, 10), "none"}}, clickStep(10, 10), ""},
		"y hệt, không rõ tác dụng": {[]act{{clickStep(10, 10), "unsure"}, {clickStep(12, 9), "unsure"}, {clickStep(10, 10), "none"}}, clickStep(8, 11), "repeat_blocked"},
		"không rõ nhưng chỗ khác":  {[]act{{clickStep(10, 10), "unsure"}, {clickStep(10, 10), "unsure"}, {clickStep(10, 10), "unsure"}}, clickStep(100, 10), ""},
		"mũi tên":                  {[]act{{key("down"), "none"}, {key("down"), "none"}, {key("down"), "none"}}, key("down"), ""},
		"việc không phải bấm":      {[]act{{clickStep(10, 10), "none"}, {clickStep(10, 10), "none"}, {clickStep(10, 10), "none"}}, model.Step{Type: model.StepWait}, ""},
	} {
		var w idleWatch
		for _, a := range c.did {
			w.note("nhap", a.s, outcome(a.v))
		}
		got := ""
		if err := w.check("nhap", c.next, 12); err != nil {
			got = errorBody(err)["code"].(string)
		}
		if got != c.code {
			t.Errorf("%s: %q, cần %q", name, got, c.code)
		}
		if err := w.check("nháp khác", c.next, 12); err != nil {
			t.Errorf("%s: lây sang nháp khác: %v", name, err)
		}
	}
}

// Bị chặn thì không đụng máy; xem lại màn hình xong thì làm tiếp được.
func TestRunStepBlockedUntilLook(t *testing.T) {
	cs, back, srv := connectServer(t)
	for range idleAfter {
		srv.idle.note(defaultDraft, clickStep(500, 400), outcome(model.EffectNone))
	}
	step := map[string]any{"step": map[string]any{"type": "click", "points": []any{map[string]any{"x": 600, "y": 400}}, "delayAfter": 0}}
	out, isErr := call(t, cs, "run_step", step)
	if !isErr || out["code"] != "no_progress" || !strings.Contains(out["error"].(string), "n1 click") || len(back.in.Lines()) != 0 {
		t.Fatalf("%v %v", out, back.in.Lines())
	}
	call(t, cs, "describe_screen", nil)
	if out, isErr := call(t, cs, "run_step", step); isErr || out["state"] != "success" {
		t.Fatalf("%v", out)
	}
}

func TestEffectHint(t *testing.T) {
	r := func(ref, v string) model.StepResult {
		return model.StepResult{Ref: ref, Effect: &model.Effect{Verdict: v}}
	}
	if h := effectHint([]model.StepResult{r("n1", "seen"), r("n2", "none")}); !strings.Contains(h, "thao tác cuối") {
		t.Error(h)
	}
	if h := effectHint([]model.StepResult{r("n1", "none"), {Ref: "n2"}}); h != "" {
		t.Errorf("node cuối không phải bấm: %q", h)
	}
	var loop []model.StepResult
	for range loopIdle {
		loop = append(loop, r("n3", "none"), model.StepResult{Ref: "n4"})
	}
	if h := effectHint(loop); !strings.Contains(h, "n3 chạy 5 lần") {
		t.Error(h)
	}
	if h := effectHint(append(loop[:4:4], r("n3", "seen"), r("n3", "none"), model.StepResult{Ref: "n4"})); h != "" {
		t.Errorf("có lần thấy tác dụng: %q", h)
	}
}
