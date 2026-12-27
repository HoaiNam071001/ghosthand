package mcpsrv

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"ghosthand/internal/model"
)

// AI soạn bằng cách thử (bước 31c): run_step chạy MỘT node trên máy thật; thành công thì node được nối vào kịch bản nháp
// (kèm ảnh màn hình sau node) và các node sau dùng được kết quả của nó ({{n1.output…}}) nhờ nạp lại lần chạy trước
// (SeedRun) – node trước không chạy lại. Xong thì draft action=save ghi thành kịch bản để lần sau chạy không cần AI.

const defaultDraft = "nhap"

type draft struct {
	mu      sync.Mutex // giữ suốt một lần chạy / sửa nháp – hai lần gọi cùng nháp thì lần sau báo bận
	steps   []any      // node đã chạy thành công, theo thứ tự (dạng gọn như create_script)
	lastRun string     // runId của node cuối – nguồn kết quả cho node kế
	shots   [][]byte   // PNG màn hình sau từng node (nil: node giữa cụm)
}

type drafts struct {
	mu   sync.Mutex
	byID map[string]*draft
	done replays // run_step kèm id đã chạy (replay.go)
}

func (d *drafts) get(name string) *draft {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.byID == nil {
		d.byID = map[string]*draft{}
	}
	if d.byID[name] == nil {
		d.byID[name] = &draft{}
	}
	return d.byID[name]
}

func (d *drafts) drop(name string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.byID, name)
}

// hold giữ nháp cho một lần chạy / sửa (nơi gọi mở khoá d.mu); đang có lần khác thì báo bận thay vì chờ – AI phải biết có hai
// lần gọi chồng nhau.
func (d *drafts) hold(name string) (*draft, error) {
	for {
		h := d.get(name)
		if !h.mu.TryLock() {
			return nil, &codedErr{"busy", fmt.Sprintf("nháp %q đang chạy – chờ lần gọi trước xong rồi hãy gọi tiếp", name)}
		}
		if d.get(name) == h {
			return h, nil
		}
		h.mu.Unlock() // vừa được lưu / bỏ
	}
}

type draftIn struct {
	Action string `json:"action" jsonschema:"show (xem nháp) | save (ghi thành kịch bản) | reset (bỏ nháp)"`
	Draft  string `json:"draft,omitempty" jsonschema:"tên nháp (mặc định \"nhap\")"`
	Name   string `json:"name,omitempty" jsonschema:"save: tên kịch bản (mặc định = tên nháp)"`
	Path   string `json:"path,omitempty" jsonschema:"save: path file .json (bỏ trống = thư mục kịch bản của AI)"`
}

func (s *Server) addDraftTools() {
	addTool(s, KindRun, &mcp.Tool{Name: "run_step", Description: "Soạn bằng cách thử: chạy một node (step) hoặc vài node liền (steps) trên máy thật, xem kết quả + ảnh, node thành công được nối vào kịch bản nháp. " +
		"Node sau dùng được biến của node trước ({{n1.output.text}}) mà node trước không chạy lại. Lỗi → node KHÔNG vào nháp, đọc error.detail rồi gọi lại với step đã sửa. " +
		"steps: khi đã biết chắc màn hình (vd điền form); có gì lạ thì cụm dừng và báo node nào CHƯA chạy. Xong thì draft action=save – lần sau chạy không cần AI. Cần mức AI cho chạy (Cài đặt)."}, s.runStep)
	addTool(s, KindWrite, &mcp.Tool{Name: "draft", Description: "Kịch bản nháp của run_step: show (các node đã thử thành công), save (ghi thành kịch bản + thư mục ảnh từng bước cạnh file), reset (bỏ nháp, thử lại từ đầu)."}, s.draftTool)
}

func draftName(n string) string {
	if n = strings.TrimSpace(n); n != "" {
		return n
	}
	return defaultDraft
}

func (s *Server) draftTool(_ context.Context, _ *mcp.CallToolRequest, in draftIn) (*mcp.CallToolResult, any, error) {
	name := draftName(in.Draft)
	d, err := s.drafts.hold(name)
	if err != nil {
		return fail(err)
	}
	defer d.mu.Unlock()
	switch in.Action {
	case "show":
		sc, err := s.draftScript(name, d)
		if err != nil {
			return fail(err)
		}
		type row struct{ Ref, Type string }
		rows := []row{}
		for _, st := range sc.Steps {
			rows = append(rows, row{st.Ref, st.Type})
		}
		return ok(map[string]any{"draft": name, "steps": rows, "nextRef": fmt.Sprintf("n%d", len(rows)+1)})
	case "reset":
		s.drafts.drop(name)
		s.drafts.done.forget(name)
		return ok(map[string]any{"draft": name, "reset": true})
	case "save":
		return s.saveDraft(name, d, in)
	}
	return fail(fmt.Errorf("action %q không hợp lệ – show | save | reset", in.Action))
}

func (s *Server) draftScript(name string, d *draft) (model.Script, error) {
	if len(d.steps) == 0 {
		return model.Script{}, fmt.Errorf("nháp %q chưa có node nào – dùng run_step", name)
	}
	return s.parseScript(map[string]any{"name": name, "steps": d.steps})
}

// AssistantDraft – tên nháp trợ lý trong app dùng (lời nhắc ghi sẵn, bước 74).
const AssistantDraft = "tro-ly"

// Draft – kịch bản nháp name để app lưu; nháp trống trả lỗi.
func (s *Server) Draft(name string) (model.Script, error) {
	d, err := s.drafts.hold(name)
	if err != nil {
		return model.Script{}, err
	}
	defer d.mu.Unlock()
	return s.draftScript(name, d)
}

// DraftSize – số node trong nháp name; -1 = đang chạy dở.
func (s *Server) DraftSize(name string) int {
	d := s.drafts.get(name)
	if !d.mu.TryLock() {
		return -1
	}
	defer d.mu.Unlock()
	return len(d.steps)
}

// DropDraft – việc mới của trợ lý bắt đầu với nháp trống.
func (s *Server) DropDraft(name string) {
	s.drafts.drop(name)
	s.drafts.done.forget(name)
}

func (s *Server) saveDraft(name string, d *draft, in draftIn) (*mcp.CallToolResult, any, error) {
	scName := strings.TrimSpace(in.Name)
	if scName == "" {
		scName = name
	}
	sc, err := s.draftScript(scName, d)
	if err != nil {
		return fail(err)
	}
	sc.Meta = &model.ScriptMeta{CreatedBy: model.CreatedByAI}
	path, err := s.newPath(in.Path, sc.Name)
	if err != nil {
		return fail(err)
	}
	rev, err := s.back.WriteScript(path, sc, -1)
	if err != nil {
		return fail(err)
	}
	out := map[string]any{"path": path, "revision": rev, "steps": len(sc.Steps)}
	if dir := shotsFolder(path); dir != "" {
		if n := writeShots(dir, sc, d.shots); n > 0 {
			out["shotsDir"], out["shots"] = dir, n
		}
	}
	s.drafts.drop(name)
	return ok(out)
}

// shotsFolder – thư mục ảnh từng bước cạnh file kịch bản: "<tên> (ảnh các bước)".
func shotsFolder(path string) string {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	return filepath.Join(filepath.Dir(path), base+" (ảnh các bước)")
}

// writeShots ghi ảnh sau từng node: <ref>.png (n1.png…). Lỗi ghi ảnh không làm hỏng việc lưu kịch bản.
func writeShots(dir string, sc model.Script, shots [][]byte) int {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0
	}
	n := 0
	for i, b := range shots {
		if i >= len(sc.Steps) || b == nil {
			continue
		}
		if os.WriteFile(filepath.Join(dir, sc.Steps[i].Ref+".png"), b, 0o644) == nil {
			n++
		}
	}
	return n
}
