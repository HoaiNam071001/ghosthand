package app

import (
	"testing"

	"ghosthand/internal/engine"
	"ghosthand/internal/model"
)

func TestAskGateAnswer(t *testing.T) {
	for name, c := range map[string]struct {
		approve bool
		answer  string
		byHand  bool
		want    string // "" = không nhận
		always  bool
	}{
		"duyệt bằng tay":             {true, model.PortApprove, true, model.PortApprove, false},
		"phần mềm bấm hộ":            {true, model.PortApprove, false, "", false},
		"phần mềm bấm Luôn cho":      {true, AnswerAlways, false, "", false},
		"luôn cho":                   {true, AnswerAlways, true, model.PortApprove, true},
		"không thì ai bấm cũng nhận": {true, model.PortDeny, false, model.PortDeny, false},
		"node Hỏi người dùng":        {false, model.PortApprove, false, model.PortApprove, false},
		"node không có Luôn cho":     {false, AnswerAlways, true, model.PortDeny, false},
	} {
		ch := make(chan engine.AskAnswer, 1)
		g := &askGate{pending: map[string]askWaiting{"1": {ch: ch, key: "k", approve: c.approve}}, always: map[string]bool{}}
		if got := g.answer("1", c.answer, "", c.byHand); got != (c.want != "") {
			t.Errorf("%s: nhận = %v", name, got)
		}
		got := ""
		select {
		case a := <-ch:
			got = a.Answer
		default:
		}
		if got != c.want || g.always["k"] != c.always {
			t.Errorf("%s: %q, luôn cho %v", name, got, g.always["k"])
		}
	}
	if g := (&askGate{}); !g.answer("9", model.PortApprove, "", false) {
		t.Error("câu hỏi đã xong: thẻ cứ đóng")
	}
}

func TestApproveKeyOnlyForSavedScripts(t *testing.T) {
	sc := model.Script{Name: "a", Steps: []model.Step{{Text: "x"}}}
	if approveKey(sc, "") != "" || approveKey(sc, "/a.json") == "" {
		t.Error("chỉ kịch bản đã lưu mới nhớ được")
	}
	other := sc
	other.Steps = []model.Step{{Text: "y"}}
	if approveKey(sc, "/a.json") == approveKey(other, "/a.json") {
		t.Error("AI sửa kịch bản thì phải hỏi lại")
	}
}
