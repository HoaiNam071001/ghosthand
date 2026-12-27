package mcpsrv

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func typed(text string) map[string]any {
	return map[string]any{"type": "type", "text": text, "delayAfter": 0, "human": "off"}
}

func waited(ms int) map[string]any { return map[string]any{"type": "wait", "delayAfter": ms} }

// burstCall gọi run_step, trả các đoạn chữ của kết quả.
func burstCall(t *testing.T, cs *mcp.ClientSession, args map[string]any) (texts []string, isErr bool) {
	t.Helper()
	r, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "run_step", Arguments: args})
	if err != nil {
		t.Error(err)
		return nil, true
	}
	for _, c := range r.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			texts = append(texts, tc.Text)
		}
	}
	return texts, r.IsError
}

func typedLines(lines []string) int {
	return len(slices.DeleteFunc(slices.Clone(lines), func(l string) bool { return !strings.HasPrefix(l, "type ") }))
}

func draftLen(t *testing.T, cs *mcp.ClientSession) int {
	t.Helper()
	sh, isErr := call(t, cs, "draft", map[string]any{"action": "show"})
	if isErr {
		return 0
	}
	return len(sh["steps"].([]any))
}

func TestBurstAllIntoDraft(t *testing.T) {
	cs, back := connect(t)
	texts, isErr := burstCall(t, cs, map[string]any{"steps": []any{typed("a"), waited(1), typed("b"), waited(1), typed("{{n1.status}}")}})
	if isErr || !strings.Contains(texts[1], "xong 5/5") || draftLen(t, cs) != 5 || back.lastOpt.Burst == 0 || len(back.lastOpt.Nodes) != 5 {
		t.Fatalf("%v %+v", texts, back.lastOpt)
	}
	// cụm sau nối tiếp, dùng biến của cụm trước mà không chạy lại
	n := typedLines(back.in.Lines())
	if texts, isErr := burstCall(t, cs, map[string]any{"steps": []any{waited(1), typed("{{n3.status}}")}}); isErr || draftLen(t, cs) != 7 {
		t.Fatalf("%v", texts)
	}
	if got := typedLines(back.in.Lines()) - n; got != len("success") {
		t.Errorf("gõ %d phím", got)
	}
}

// Dừng giữa chừng: phần đã xong vào nháp, nói rõ node nào chưa chạy.
func TestBurstPartial(t *testing.T) {
	click := map[string]any{"type": "click", "points": []any{map[string]any{"x": 600, "y": 400}}, "delayAfter": 0} // màn giả đứng yên → effect none
	miss := map[string]any{"type": "waitImage", "findBy": "text", "findText": "không có", "timeoutMs": 1}
	for name, c := range map[string]struct {
		steps []any
		draft int
		want  []string
	}{
		"bấm không tác dụng": {[]any{waited(1), click, typed("x"), typed("y")}, 2, []string{"xong 2/4", "no_effect", "CHƯA chạy: n3 type, n4 type"}},
		"node lỗi":           {[]any{typed("x"), miss, typed("y")}, 1, []string{"xong 1/3", "n2 lỗi", "CHƯA chạy: n3 type"}},
		"node cuối lỗi":      {[]any{typed("x"), miss}, 1, []string{"xong 1/2", "n2 lỗi"}},
	} {
		t.Run(name, func(t *testing.T) {
			cs, back := connect(t)
			texts, _ := burstCall(t, cs, map[string]any{"steps": c.steps})
			for _, w := range c.want {
				if !slices.ContainsFunc(texts[1:], func(s string) bool { return strings.Contains(s, w) }) {
					t.Errorf("thiếu %q trong %v", w, texts[1:])
				}
			}
			if n := draftLen(t, cs); n != c.draft {
				t.Errorf("nháp %d node", n)
			}
			for _, l := range back.in.Lines() {
				if l == "type y" {
					t.Error("node sau chỗ dừng đã chạy")
				}
			}
		})
	}
}

func TestBurstLimits(t *testing.T) {
	cs, back := connect(t)
	many := make([]any, burstMaxNodes+1)
	for i := range many {
		many[i] = waited(1)
	}
	with := func(s map[string]any, k string, v any) map[string]any { s[k] = v; return s }
	for name, c := range map[string]struct {
		args map[string]any
		want string
	}{
		"quá số node":    {map[string]any{"steps": many}, "tối đa 12"},
		"chữ quá dài":    {map[string]any{"steps": []any{typed(strings.Repeat("a", 300)), typed(strings.Repeat("b", 300))}}, "ký tự"},
		"chờ quá lâu":    {map[string]any{"steps": []any{waited(burstNodeMs + 1)}}, "chờ / giữ"},
		"nhấn quá nhiều": {map[string]any{"steps": []any{map[string]any{"type": "click", "clicks": 9, "points": []any{map[string]any{"x": 600, "y": 400}}}}}, "nhấn quá"},
		"chạy lệnh":      {map[string]any{"steps": []any{typed("a"), map[string]any{"type": "shell", "script": "ls"}}}, "(shell)"},
		"mở app":         {map[string]any{"steps": []any{typed("a"), map[string]any{"type": "open", "target": "Notes"}}}, "(open)"},
		"thử lại":        {map[string]any{"steps": []any{with(typed("a"), "retry", map[string]any{"count": 2, "delayMs": 10})}}, "retry"},
		"cả step, steps": {map[string]any{"step": typed("a"), "steps": []any{typed("a")}}, "đúng một"},
		"không gì cả":    {map[string]any{}, "đúng một"},
	} {
		if texts, isErr := burstCall(t, cs, c.args); !isErr || !strings.Contains(texts[0], c.want) {
			t.Errorf("%s: phải bị từ chối vì %q: %v", name, c.want, texts)
		}
	}
	if l := back.in.Lines(); len(l) != 0 {
		t.Errorf("chưa được chạy gì: %v", l)
	}
}

func TestRunStepSameID(t *testing.T) {
	cs, back := connect(t)
	args := map[string]any{"id": "a1", "steps": []any{typed("x"), typed("y")}}
	var wg sync.WaitGroup
	for range 3 { // client quá giờ gửi lại trong lúc lần đầu còn chạy
		wg.Add(1)
		go func() {
			defer wg.Done()
			if texts, isErr := burstCall(t, cs, args); isErr || !strings.Contains(strings.Join(texts, " "), "xong 2/2") {
				t.Errorf("%v", texts)
			}
		}()
	}
	wg.Wait()
	if n := typedLines(back.in.Lines()); n != 2 || draftLen(t, cs) != 2 {
		t.Fatalf("gõ %d lần, nháp %d node", n, draftLen(t, cs))
	}
	if out, isErr := call(t, cs, "run_step", map[string]any{"id": "a1", "step": typed("z")}); !isErr || out["code"] != "id_conflict" {
		t.Fatalf("%v", out)
	}
	// lời gọi sai chưa chạy gì thì sửa lại dùng tiếp id được
	if out, isErr := call(t, cs, "run_step", map[string]any{"id": "a2", "step": map[string]any{"type": "click"}}); !isErr {
		t.Fatalf("%v", out)
	}
	if out, isErr := call(t, cs, "run_step", map[string]any{"id": "a2", "step": typed("z")}); isErr {
		t.Fatalf("%v", out)
	}
}

// Hai lần gọi chồng nhau cùng nháp: một chạy, một báo bận – nháp không lẫn.
func TestRunStepBusyDraft(t *testing.T) {
	cs, _ := connect(t)
	codes := make(chan any, 2)
	for range 2 {
		go func() {
			out, _ := call(t, cs, "run_step", map[string]any{"step": waited(400)})
			codes <- out["code"]
		}()
	}
	a, b := <-codes, <-codes
	if (a == nil) == (b == nil) || (a != "busy" && b != "busy") || draftLen(t, cs) != 1 {
		t.Fatalf("%v %v, nháp %d", a, b, draftLen(t, cs))
	}
}
