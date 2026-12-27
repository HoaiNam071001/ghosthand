// Package instant – lệnh làm ngay, không hỏi AI (bước 74 C12): cả câu trùng tên một kịch bản đã lưu, một tên tắt người dùng đặt,
// hoặc vài lệnh có sẵn. Chỉ khớp nguyên câu: "mở mail rồi gửi cho Lan" không khớp "mở mail" nên vẫn để AI lo.
package instant

import (
	"runtime"
	"slices"
	"strings"
	"unicode"

	"ghosthand/internal/model"
	"ghosthand/internal/textop"
)

// Script – một kịch bản đã lưu.
type Script struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// Alias – tên tắt: Target là file kịch bản (.json), địa chỉ web hoặc tên app.
type Alias struct {
	Name   string `json:"name"`
	Target string `json:"target"`
}

// Command – việc cần làm: đúng một trong ba.
type Command struct {
	Path string       // chạy kịch bản đã lưu
	Stop bool         // dừng mọi thứ
	Name string       // tên hiện cho người dùng
	Step []model.Step // chạy vài node có sẵn
}

// Match tìm lệnh khớp nguyên câu. Hai kịch bản trùng tên thì không đoán.
func Match(text string, scripts []Script, aliases []Alias) (Command, bool) {
	q := norm(text)
	if q == "" {
		return Command{}, false
	}
	for _, a := range aliases {
		if same(q, a.Name) {
			return target(a)
		}
	}
	for name, build := range builtins {
		if same(q, name) {
			c := build()
			c.Name = name
			return c, true
		}
	}
	rest := q
	for _, verb := range []string{"chạy kịch bản ", "chạy ", "run "} {
		if r, ok := strings.CutPrefix(q, verb); ok {
			rest = r
			break
		}
	}
	hit := slices.DeleteFunc(slices.Clone(scripts), func(s Script) bool { return !same(q, s.Name) && !same(rest, s.Name) })
	if len(hit) != 1 {
		return Command{}, false
	}
	return Command{Path: hit[0].Path, Name: hit[0].Name}, true
}

func target(a Alias) (Command, bool) {
	t := strings.TrimSpace(a.Target)
	if t == "" {
		return Command{}, false
	}
	if strings.HasSuffix(strings.ToLower(t), ".json") {
		return Command{Path: t, Name: a.Name}, true
	}
	return Command{Name: a.Name, Step: steps(model.StepOpen, func(s *model.Step) { s.Target = t })}, true
}

var builtins = map[string]func() Command{
	"dừng":       func() Command { return Command{Stop: true} },
	"dừng lại":   func() Command { return Command{Stop: true} },
	"stop":       func() Command { return Command{Stop: true} },
	"cuộn xuống": func() Command { return Command{Step: scroll("down")} },
	"cuộn lên":   func() Command { return Command{Step: scroll("up")} },
	"tải lại":    func() Command { return Command{Step: key("r", mainKey())} },
	"tab kế":     func() Command { return Command{Step: key("tab", "ctrl")} },
	"tab trước":  func() Command { return Command{Step: key("tab", "ctrl", "shift")} },
	"đóng tab":   func() Command { return Command{Step: key("w", mainKey())} },
	// giao diện tiếng Anh
	"scroll down":  func() Command { return Command{Step: scroll("down")} },
	"scroll up":    func() Command { return Command{Step: scroll("up")} },
	"reload":       func() Command { return Command{Step: key("r", mainKey())} },
	"next tab":     func() Command { return Command{Step: key("tab", "ctrl")} },
	"previous tab": func() Command { return Command{Step: key("tab", "ctrl", "shift")} },
	"close tab":    func() Command { return Command{Step: key("w", mainKey())} },
}

func mainKey() string {
	if runtime.GOOS == "darwin" {
		return "cmd"
	}
	return "ctrl"
}

func steps(kind string, set func(*model.Step)) []model.Step {
	s, err := model.NewStep(kind)
	if err != nil {
		return nil
	}
	s.Ref = "n1"
	set(&s)
	return []model.Step{s}
}

func key(k string, mods ...string) []model.Step {
	return steps(model.StepKey, func(s *model.Step) { s.Keys, s.Modifiers = []string{k}, mods })
}

func scroll(dir string) []model.Step {
	return steps(model.StepScroll, func(s *model.Step) { s.Direction, s.Amount = dir, 5 })
}

// norm – chữ thường, bỏ dấu câu, gọn khoảng trắng.
func norm(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsPunct(r) || unicode.IsSymbol(r) {
			return ' '
		}
		return unicode.ToLower(r)
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

// same – q (đã norm) là name; người dùng gõ hoàn toàn không dấu thì so không dấu ("cuon xuong").
func same(q, name string) bool {
	n := norm(name)
	return n != "" && (q == n || q == textop.StripAccents(q) && q == textop.StripAccents(n))
}

const suggestMax = 3

// Suggest – kịch bản đã có mà tên gần với việc đang gõ: chạy lại thì khỏi tốn AI. Khớp từ ít nhất 60 % số chữ của tên.
func Suggest(text string, scripts []Script) []Script {
	words := strings.Fields(textop.StripAccents(norm(text)))
	if len(words) < 2 {
		return []Script{}
	}
	type scored struct {
		s Script
		p float64
	}
	var hits []scored
	for _, s := range scripts {
		name := strings.Fields(textop.StripAccents(norm(s.Name)))
		n := 0
		for _, w := range name {
			if slices.Contains(words, w) {
				n++
			}
		}
		if n >= 2 && float64(n) >= 0.6*float64(len(name)) {
			hits = append(hits, scored{s, float64(n) / float64(len(name))})
		}
	}
	slices.SortStableFunc(hits, func(a, b scored) int {
		switch {
		case a.p > b.p:
			return -1
		case a.p < b.p:
			return 1
		}
		return 0
	})
	out := []Script{}
	for _, h := range hits[:min(len(hits), suggestMax)] {
		out = append(out, h.s)
	}
	return out
}
