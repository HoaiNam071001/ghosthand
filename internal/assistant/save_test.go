package assistant

import (
	"encoding/json"
	"testing"

	"ghosthand/internal/model"
	"ghosthand/internal/script"
)

func draftOf(t *testing.T, steps ...string) model.Script {
	t.Helper()
	c := script.Compact{Name: "x"}
	for _, s := range steps {
		c.Steps = append(c.Steps, json.RawMessage(s))
	}
	sc, err := script.Expand(c)
	if err != nil {
		t.Fatal(err)
	}
	return sc
}

func TestTidy(t *testing.T) {
	sc := Tidy(draftOf(t, `{"type":"open","target":"https://a.vn"}`, `{"type":"ocrRead"}`, `{"type":"type","text":"Lan"}`, `{"type":"type","text":"xin chào"}`, `{"type":"type","text":"lan"}`, `{"type":"type","text":"Lan"}`), "nhắn cho Lan")
	if len(sc.Steps) != 5 || len(sc.Edges) != 4 || sc.Edges[0].To != sc.Steps[1].ID {
		t.Fatalf("%+v %+v", sc.Steps, sc.Edges)
	}
	if sc.Steps[1].Text != "{{chu1}}" || sc.Steps[2].Text != "xin chào" || sc.Steps[4].Text != "{{chu1}}" || len(sc.Inputs) != 2 || sc.Inputs[0].Default != "Lan" {
		t.Fatalf("%+v %+v", sc.Steps, sc.Inputs)
	}
	if err := script.ValidateScript(sc, model.Rect{W: 1920, H: 1080}); err != nil {
		t.Error(err)
	}
}

func TestTidyKeepsUsedLook(t *testing.T) {
	sc := Tidy(draftOf(t, `{"type":"ocrRead"}`, `{"type":"type","text":"{{n1.output.text}}"}`), "chép chữ")
	if len(sc.Steps) != 2 || len(sc.Inputs) != 0 {
		t.Fatalf("%+v", sc)
	}
	if one := Tidy(draftOf(t, `{"type":"ocrRead"}`), "đọc"); len(one.Steps) != 1 {
		t.Fatalf("%+v", one)
	}
}

func TestName(t *testing.T) {
	if n := Name("  mở   mail. "); n != "mở mail" {
		t.Error(n)
	}
	if n := []rune(Name(string(make([]rune, 0)) + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")); len(n) != nameMax+1 {
		t.Error(len(n))
	}
}
