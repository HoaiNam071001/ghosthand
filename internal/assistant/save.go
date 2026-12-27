package assistant

import (
	"encoding/json"
	"fmt"
	"strings"

	"ghosthand/internal/model"
)

const nameMax = 60

// Name – tên kịch bản gợi ý từ câu giao việc.
func Name(goal string) string {
	name := strings.Join(strings.Fields(goal), " ")
	if r := []rune(name); len(r) > nameMax {
		name = strings.TrimSpace(string(r[:nameMax])) + "…"
	}
	return strings.TrimRight(name, ".!?")
}

// Tidy dọn kịch bản dựng từ nháp trước khi lưu: bỏ node đọc chữ mà không node nào dùng kết quả, chữ gõ vào có trong câu giao việc
// thành input để lần sau đổi được.
func Tidy(sc model.Script, goal string) model.Script {
	sc = dropLooks(sc)
	low := strings.ToLower(goal)
	keys := map[string]string{} // chữ → khoá input
	for i := range sc.Steps {
		s := &sc.Steps[i]
		text := strings.TrimSpace(s.Text)
		if s.Type != model.StepText || len([]rune(text)) < 2 || strings.Contains(text, "{{") || !strings.Contains(low, strings.ToLower(text)) {
			continue
		}
		key, ok := keys[text]
		if !ok {
			key = fmt.Sprintf("chu%d", len(keys)+1)
			keys[text] = key
			typ := "text"
			if strings.Contains(text, "\n") {
				typ = "multiline"
			}
			sc.Inputs = append(sc.Inputs, model.ScriptInput{Key: key, Label: "Chữ gõ ở " + s.Ref, Type: typ, Default: text, Required: true})
		}
		s.Text = strings.Replace(s.Text, text, "{{"+key+"}}", 1)
	}
	return sc
}

// dropLooks – nháp là chuỗi thẳng nên bỏ node giữa thì nối lại node trước với node sau.
func dropLooks(sc model.Script) model.Script {
	kept := make([]model.Step, 0, len(sc.Steps))
	for i, s := range sc.Steps {
		if s.Type != model.StepOcrRead || used(s, sc.Steps[i+1:]) {
			kept = append(kept, s)
		}
	}
	if len(kept) == 0 || len(kept) == len(sc.Steps) {
		return sc
	}
	sc.Steps, sc.Start, sc.Edges = kept, kept[0].ID, []model.Edge{}
	for i := 1; i < len(kept); i++ {
		sc.Edges = append(sc.Edges, model.Edge{ID: fmt.Sprintf("e%d", i), From: kept[i-1].ID, Port: model.PortSuccess, To: kept[i].ID})
	}
	return sc
}

// used – node sau có nhắc tới s (biến {{n3.…}}, imageFrom…). Không chắc thì coi là có.
func used(s model.Step, later []model.Step) bool {
	b, err := json.Marshal(later)
	return err != nil || strings.Contains(string(b), s.Ref+".") || strings.Contains(string(b), `"`+s.ID+`"`)
}
