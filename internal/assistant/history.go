package assistant

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"ghosthand/internal/ai"
)

// Lịch sử gọn (bước 74 C5). Giữa hai lần rút gọn chỉ nối thêm vào cuối, không sửa gì ở trên: hãng cache được phần cũ, và phần nghĩ thầm
// có chữ ký theo đúng những gì đứng trước nó. Rút gọn làm một lần cho nhiều lượt, bằng code, và bỏ luôn mọi phần nghĩ thầm (Raw).

const (
	keepTurns  = 6 // lượt mới nhất giữ nguyên lời
	keepImages = 2
	foldTurns  = 14 // quá một trong ba mức này thì rút gọn
	foldImages = 8
	foldRunes  = 120_000
	resultMax  = 24_000 // một kết quả tool
	oldResult  = 2_000  // kết quả của lượt giữ lại nhưng không phải hai lượt cuối
	linesKeep  = 60     // số dòng tóm tắt
)

const (
	foldHead  = "Việc được giao: "
	foldDone  = "\n\nTóm tắt phần đã làm (cũ trước):\n"
	imageGone = "\n[ảnh cũ đã bỏ – cần thì chụp lại]"
)

type History struct {
	goal  string
	lines []string // phần đã rút gọn, mỗi thao tác một dòng
	msgs  []ai.Msg
	Extra string // thứ người dùng đã bảo nhớ (notes.go), gửi kèm việc đầu tiên
}

// Say – câu người dùng.
func (h *History) Say(text string) {
	if len(h.msgs) == 0 {
		h.goal = text
		text = h.first()
	}
	h.msgs = append(h.msgs, ai.Msg{Role: ai.RoleUser, Text: text})
}

// first – tin nhắn đầu: việc được giao, điều đã nhớ, tóm tắt phần cũ.
func (h *History) first() string {
	s := foldHead + h.goal
	if h.Extra != "" {
		s += "\n\nNgười dùng từng bảo nhớ:\n" + h.Extra
	}
	if len(h.lines) > 0 {
		s += foldDone + strings.Join(h.lines, "\n")
	}
	return s
}

// Nudge – lời nhắc của app cho model, không phải người dùng nói.
func (h *History) Nudge(text string) {
	h.msgs = append(h.msgs, ai.Msg{Role: ai.RoleUser, Text: "[app] " + text})
}

func (h *History) Add(m ai.Msg) {
	for i := range m.Results {
		m.Results[i].Text = cut(m.Results[i].Text, resultMax)
	}
	h.msgs = append(h.msgs, m)
}

func (h *History) Msgs() []ai.Msg { return h.msgs }

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "… (cắt bớt)"
	}
	return s
}

func (h *History) size() (turns, images, runes int) {
	for _, m := range h.msgs {
		if m.Role == ai.RoleAssistant {
			turns++
		}
		images += len(m.Images)
		runes += len([]rune(m.Text)) + len([]rune(string(m.Raw)))
		for _, r := range m.Results {
			images += len(r.Images)
			runes += len([]rune(r.Text))
		}
	}
	return turns, images, runes
}

// Compact rút gọn khi lịch sử đã dài; trả true nếu có sửa. Cắt trước một lượt của model nên không bao giờ tách lời gọi khỏi kết quả.
func (h *History) Compact() bool {
	turns, images, runes := h.size()
	if turns <= foldTurns && images <= foldImages && runes <= foldRunes {
		return false
	}
	start := len(h.msgs)
	for i, left := len(h.msgs)-1, keepTurns; i > 0 && left > 0; i-- {
		if h.msgs[i].Role == ai.RoleAssistant {
			start, left = i, left-1
		}
	}
	old, kept := h.msgs[1:min(start, len(h.msgs))], h.msgs[min(start, len(h.msgs)):]
	for i := 0; i < len(old); i++ {
		if m := old[i]; m.Role == ai.RoleAssistant {
			for _, c := range m.Calls {
				h.lines = append(h.lines, "- "+callLine(c)+" → "+resultLine(c.ID, old[i+1:]))
			}
		} else if m.Text != "" && !strings.HasPrefix(m.Text, "[app] ") {
			h.lines = append(h.lines, "- Người dùng nói: "+cut(m.Text, 300))
		}
	}
	if n := len(h.lines); n > linesKeep {
		h.lines = append([]string{"- (bỏ bớt các bước cũ hơn)"}, h.lines[n-linesKeep:]...)
	}
	h.msgs = append([]ai.Msg{{Role: ai.RoleUser, Text: h.first()}}, trim(kept)...)
	return true
}

// trim – bản chép của các lượt giữ lại: bỏ phần nghĩ thầm, chỉ giữ ảnh mới nhất, cắt kết quả dài của lượt cũ.
func trim(msgs []ai.Msg) []ai.Msg {
	out, left, turns := slices.Clone(msgs), keepImages, 0
	for i := len(out) - 1; i >= 0; i-- {
		m := &out[i]
		m.Raw = nil
		if m.Role == ai.RoleAssistant {
			turns++
			continue
		}
		m.Results = slices.Clone(m.Results)
		for k := len(m.Results) - 1; k >= 0; k-- {
			r := &m.Results[k]
			if turns >= 2 {
				r.Text = cut(r.Text, oldResult)
			}
			if len(r.Images) > left {
				r.Images, r.Text = nil, r.Text+imageGone
			}
			left -= len(r.Images)
		}
	}
	return out
}

// callLine – "run_step click “Lưu”": tên tool + thứ nhận ra được trong tham số.
func callLine(c ai.Call) string {
	var in struct {
		Step map[string]any `json:"step"`
	}
	_ = json.Unmarshal(c.Args, &in)
	if in.Step == nil {
		return c.Name + " " + cut(string(c.Args), 80)
	}
	s := fmt.Sprint(c.Name, " ", in.Step["type"])
	for _, k := range []string{"target", "findText", "text", "keys", "name", "x"} {
		if v, ok := in.Step[k]; ok {
			return s + " " + cut(fmt.Sprint(v), 60)
		}
	}
	return s
}

func resultLine(id string, after []ai.Msg) string {
	for _, m := range after {
		for _, r := range m.Results {
			if r.ID != id {
				continue
			}
			v := readRun(r.Text)
			switch {
			case v.lastCode() != "":
				return "lỗi " + v.lastCode()
			case r.IsError:
				return "lỗi: " + cut(r.Text, 80)
			case len(v.Nodes) > 0 && v.Nodes[len(v.Nodes)-1].Effect != nil:
				return "xong, tác dụng " + v.Nodes[len(v.Nodes)-1].Effect.Verdict
			}
			return "xong"
		}
	}
	return "?"
}
