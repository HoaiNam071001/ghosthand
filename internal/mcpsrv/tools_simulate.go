package mcpsrv

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"ghosthand/internal/annotate"
	"ghosthand/internal/engine"
	"ghosthand/internal/model"
	"ghosthand/internal/script"
)

// Chạy thử khô (bước 31c): AI kiểm tra nhánh / biến của flow trước khi chạy thật, không đụng chuột / phím / file / mạng.

const simTimeout = 15 * time.Second

type simulateIn struct {
	Path     string                    `json:"path,omitempty" jsonschema:"kịch bản đã lưu (đường dẫn hoặc tên); bỏ trống khi gửi script"`
	Script   any                       `json:"script,omitempty" jsonschema:"kịch bản tạm (dạng như create_script) – không lưu file"`
	Inputs   map[string]any            `json:"inputs,omitempty" jsonschema:"giá trị input; thiếu thì lấy mặc định"`
	Outcomes map[string]string         `json:"outcomes,omitempty" jsonschema:"{id|ref node: cổng ra node đi tới} – mặc định success. fail = node thất bại (not_found). Node điều khiển nhìn màn hình (if ảnh / chữ, switchScreen) cần cổng ở đây (true / false / case:<key>…), node điều khiển khác chạy thật theo biến"`
	Outputs  map[string]map[string]any `json:"outputs,omitempty" jsonschema:"{id|ref node: output giả} – để {{n2.output.text}} của node sau có giá trị (vd nội dung chờ chữ / đọc web)"`
	From     string                    `json:"from,omitempty" jsonschema:"id / ref node bắt đầu"`
	StopAt   string                    `json:"stopAt,omitempty" jsonschema:"id / ref node: xong node này thì dừng"`
	Look     bool                      `json:"look,omitempty" jsonschema:"nhìn màn hình lúc này: tìm thật chỗ mỗi node sẽ bấm (targets), đánh số lên màn hình cho người dùng xem, vẫn không bấm. Chỗ chỉ hiện sau một cú bấm thì chưa thấy"`
}

// simTarget – chỗ một node nhắm trên màn hình (look).
type simTarget struct {
	Ref     string      `json:"ref"`
	Box     *model.Rect `json:"box,omitempty"`
	Missing string      `json:"missing,omitempty"`
}

type simStep struct {
	Ref    string         `json:"ref"`
	Type   string         `json:"type"`
	Status string         `json:"status"`
	Port   string         `json:"port,omitempty"`
	Output map[string]any `json:"output,omitempty"`
	Error  string         `json:"error,omitempty"`
}

func (s *Server) addSimulateTools() {
	addTool(s, KindRead, &mcp.Tool{Name: "simulate_script", Description: "Chạy thử khô kịch bản: đi hết flow nhưng KHÔNG đụng máy (không chuột / phím / file / mạng / lệnh). " +
		"Node điều khiển (Nếu, Đếm, Lặp, biến, tính, xử lý chữ) chạy thật nên nhánh và biến đúng như khi chạy; node còn lại trả kết quả giả theo outcomes / outputs. " +
		"Trả đường đi đã qua (ref, cổng, output), node không bao giờ tới (unvisited), outcomes thừa (unusedOutcomes) và lỗi cấu hình / biến nếu có. Dùng trước run_script để kiểm tra nhánh."}, s.simulate)
}

func (s *Server) simulate(ctx context.Context, req *mcp.CallToolRequest, in simulateIn) (*mcp.CallToolResult, any, error) {
	opt := engine.Options{}
	if in.Look {
		if !s.back.ToolAllowed(clientName(req), "describe_screen") { // nhìn màn hình qua đường này cũng là nhìn
			return fail(errors.New("look: người dùng không cho AI này nhìn màn hình – bỏ look, hoặc hỏi người dùng"))
		}
		var err error
		if opt, err = s.back.LookOptions(); err != nil {
			return fail(err)
		}
		s.back.NoteCapture()
	}
	sc, err := s.simSource(in)
	if err != nil {
		return fail(err)
	}
	sim := &engine.Simulate{Outcomes: map[string]string{}, Outputs: map[string]map[string]any{}}
	for k, port := range in.Outcomes {
		id := nodeID(sc, k)
		st, found := stepByID(sc, id)
		if !found {
			return fail(fmt.Errorf("outcomes: không có node %q", k))
		}
		if !model.HasPort(st, port) {
			return fail(fmt.Errorf("outcomes: node %s (%s) không có cổng %q", st.Ref, st.Type, port))
		}
		sim.Outcomes[id] = port
	}
	for k, o := range in.Outputs {
		id := nodeID(sc, k)
		if _, found := stepByID(sc, id); !found {
			return fail(fmt.Errorf("outputs: không có node %q", k))
		}
		sim.Outputs[id] = o
	}
	resolved, err := script.ResolveInputs(sc, in.Inputs)
	if err != nil {
		return fail(err)
	}
	resolved.Loops = 1
	if from := nodeID(resolved, in.From); from != "" {
		resolved = script.RunFrom(resolved, from, false)
	}
	var screen model.Rect
	for _, d := range s.back.Displays() {
		if d.Main {
			screen = d.Rect
		}
	}
	secrets := map[string]string{}
	for _, n := range s.back.SecretNames() {
		secrets[n] = "(bí mật)"
	}
	var path []simStep
	byID := map[string]model.Step{}
	for _, st := range resolved.Steps {
		byID[st.ID] = st
	}
	var aims simAims
	if in.Look {
		sim.OnTarget = aims.add
	} else {
		opt.Screen = screen
	}
	opt.Simulate, opt.Secrets, opt.StopAt = sim, secrets, nodeID(resolved, in.StopAt)
	opt.OnNode = func(r model.StepResult) {
		ss := simStep{Ref: r.Ref, Type: byID[r.NodeID].Type, Status: r.Status, Port: r.Port, Output: trimOutput(r.Output)}
		if r.Error != nil {
			ss.Error = r.Error.Message
		}
		path = append(path, ss)
	}
	eng := engine.New(nil, resolved, opt)
	rctx, cancel := context.WithTimeout(ctx, simTimeout)
	defer cancel()
	runErr := eng.Run(rctx)

	seen := map[string]bool{}
	for _, p := range path {
		seen[p.Ref] = true
	}
	unvisited, unused := []string{}, []string{}
	for _, st := range resolved.Steps {
		if !seen[st.Ref] && st.Enabled {
			unvisited = append(unvisited, st.Ref)
		}
	}
	for id := range sim.Outcomes {
		if ref := byID[id].Ref; !seen[ref] {
			unused = append(unused, ref)
		}
	}
	slices.Sort(unused)
	out := map[string]any{"path": path, "visited": len(path), "unvisited": unvisited, "ok": runErr == nil}
	if len(unused) > 0 {
		out["unusedOutcomes"] = unused
	}
	if runErr != nil {
		out["error"] = errorBody(runErr)
	}
	if in.Look {
		out["targets"] = aims.list
		if len(aims.shapes) > 0 {
			if err := s.back.ShowTargets(aims.shapes); err != nil {
				out["note"] = "không đánh số được lên màn hình: " + err.Error()
			}
		}
	}
	if eng.Reached() {
		out["reached"] = true
	}
	return ok(out)
}

// simAims – chỗ các node nhắm (mỗi node một lần, node trong vòng lặp lấy lần đầu) + số thứ tự vẽ lên màn hình.
type simAims struct {
	list   []simTarget
	shapes []annotate.Shape
}

func (a *simAims) add(t engine.SimTarget) {
	if slices.ContainsFunc(a.list, func(x simTarget) bool { return x.Ref == t.Ref }) {
		return
	}
	if t.Missing != "" {
		a.list = append(a.list, simTarget{Ref: t.Ref, Missing: t.Missing})
		return
	}
	a.list = append(a.list, simTarget{Ref: t.Ref, Box: &t.Box})
	if t.Press && len(a.shapes) < annotate.MaxShapes {
		a.shapes = append(a.shapes, annotate.Shape{Kind: annotate.Circle, Box: t.Box, Step: len(a.shapes) + 1})
	}
}

// simSource – kịch bản cần thử: file đã lưu hoặc kịch bản tạm AI gửi.
func (s *Server) simSource(in simulateIn) (model.Script, error) {
	switch {
	case in.Script != nil && in.Path != "":
		return model.Script{}, errors.New("chỉ gửi một trong path hoặc script")
	case in.Script != nil:
		return s.parseScript(in.Script)
	}
	path, err := s.resolvePath(in.Path)
	if err != nil {
		return model.Script{}, err
	}
	sc, _, err := s.back.ReadScript(path)
	return sc, err
}

func stepByID(sc model.Script, id string) (model.Step, bool) {
	i := slices.IndexFunc(sc.Steps, func(s model.Step) bool { return s.ID == id })
	if i < 0 {
		return model.Step{}, false
	}
	return sc.Steps[i], true
}

// trimOutput – output gọn cho AI: bỏ khoá chung (thời gian) và cắt chuỗi dài.
func trimOutput(o map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range o {
		if k == "startedAt" || k == "durationMs" {
			continue
		}
		if str, isStr := v.(string); isStr && len([]rune(str)) > 200 {
			v = string([]rune(str)[:200]) + "…"
		}
		out[k] = v
	}
	return out
}
