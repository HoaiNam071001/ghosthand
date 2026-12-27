package mcpsrv

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sort"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Chọn tool cho từng loại AI (bước 31b2). /mcp chạy stateless nên tên client không nhớ được giữa các request:
// proxy `--mcp` đọc clientInfo.name lúc initialize rồi gắn header ClientHeader vào mọi request sau; client nối HTTP
// thì thêm ?client=<tên> vào URL. Không biết tên → dùng mặc định chung.

// ClientHeader – header chứa tên loại AI (do proxy stdio gắn).
const ClientHeader = "X-Ghosthand-Client"

// RunHeader – mã lượt của trợ lý trong app (bước 74), proxy stdio lấy từ biến môi trường agentcli.RunEnv.
const RunHeader = "X-Ghosthand-Run"

type runTokenKey struct{}

// runToken – mã lượt trợ lý của request ("" = AI nối từ ngoài).
func runToken(ctx context.Context) string {
	t, _ := ctx.Value(runTokenKey{}).(string)
	return t
}

// assistantTools – trợ lý chỉ thấy nhóm này: đủ để nhìn, làm, soát, và bớt chữ gửi đi mỗi lượt.
var assistantTools = []string{"run_step", "draft", "describe_screen", "screenshot", "list_windows", "get_step_types", "suggest_selector",
	"screen_changes", "wait_run", "stop_run", "list_scripts", "run_script"}

// allowed – client có token = trợ lý trong app.
func (s *Server) allowed(client, token, tool string) bool {
	return s.back.ToolAllowed(client, tool) && (token == "" || slices.Contains(assistantTools, tool))
}

// Nhóm tool – nhãn trong Cài đặt.
const (
	KindRead   = "read"   // chỉ đọc / kiểm tra
	KindWrite  = "write"  // sửa kịch bản
	KindRun    = "run"    // chạy trên máy thật (chuột / phím)
	KindScreen = "screen" // nhìn màn hình
	KindApp    = "app"    // mở trong app
)

// ToolInfo – một tool trong bảng Cài đặt.
type ToolInfo struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	Desc string `json:"desc"`
}

// Access – ai được gọi tool nào (Backend).
type access struct {
	mu    sync.Mutex
	tools []ToolInfo
	seen  map[string]bool
}

// addTool đăng ký tool vào server và vào bảng tool của Cài đặt (một nơi duy nhất – tool mới tự có dòng).
func addTool[In, Out any](s *Server, kind string, t *mcp.Tool, h mcp.ToolHandlerFor[In, Out]) {
	if t.Annotations == nil {
		t.Annotations = annotationsFor(kind, t.Name)
	}
	mcp.AddTool(s.mcp, t, h)
	s.acc.tools = append(s.acc.tools, ToolInfo{Name: t.Name, Kind: kind, Desc: t.Description})
}

// Tools – mọi tool của server, theo thứ tự đăng ký.
func (s *Server) Tools() []ToolInfo { return slices.Clone(s.acc.tools) }

// Clients – tên các loại AI đã kết nối từ lúc mở app (cho Cài đặt chọn ghi đè), theo chữ cái.
func (s *Server) Clients() []string {
	s.acc.mu.Lock()
	defer s.acc.mu.Unlock()
	out := make([]string, 0, len(s.acc.seen))
	for c := range s.acc.seen {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

func (s *Server) noteClient(name string) {
	if name == "" {
		return
	}
	s.acc.mu.Lock()
	defer s.acc.mu.Unlock()
	if s.acc.seen == nil {
		s.acc.seen = map[string]bool{}
	}
	s.acc.seen[name] = true
}

// clientName – tên loại AI của request: header (proxy) → ?client= đã được Handler đưa vào header.
func clientName(req mcp.Request) string {
	if ex := req.GetExtra(); ex != nil {
		if c := ex.Header.Get(ClientHeader); c != "" {
			return c
		}
	}
	if ss, ok := req.GetSession().(*mcp.ServerSession); ok && ss != nil { // nối trong tiến trình (InProcess): phiên nhớ tên
		if p := ss.InitializeParams(); p != nil && p.ClientInfo != nil {
			return p.ClientInfo.Name
		}
	}
	return ""
}

// AssistantClient – tên trợ lý trong app ở nhật ký lệnh AI và bảng chọn tool.
const AssistantClient = "tro-ly"

// InProcess nối thẳng vào server trong cùng tiến trình cho trợ lý tự gọi nhà cung cấp AI (bước 74 C2), mang mã lượt token như header
// RunHeader: cùng tool, cùng mọi chốt như AI nối từ ngoài. Đóng phiên trả về để ngắt.
func (s *Server) InProcess(ctx context.Context, token string) (*mcp.ClientSession, error) {
	if !s.back.Enabled() {
		return nil, errors.New("AI đang Tắt – bật ở Cài đặt → AI")
	}
	ct, st := mcp.NewInMemoryTransports()
	if _, err := s.mcp.Connect(context.WithValue(ctx, runTokenKey{}, token), st, nil); err != nil {
		return nil, err
	}
	return mcp.NewClient(&mcp.Implementation{Name: AssistantClient}, nil).Connect(ctx, ct, nil)
}

// middleware: ghi nhận client, lọc tools/list, từ chối tools/call tool bị tắt.
func (s *Server) accessMiddleware(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		client, token := clientName(req), runToken(ctx)
		if ex := req.GetExtra(); ex != nil && ex.Header.Get(RunHeader) != "" {
			token = ex.Header.Get(RunHeader)
			ctx = context.WithValue(ctx, runTokenKey{}, token)
		}
		switch p := req.GetParams().(type) {
		case *mcp.InitializeParams:
			if p.ClientInfo != nil {
				s.noteClient(p.ClientInfo.Name)
			}
		case *mcp.CallToolParamsRaw:
			if method == "tools/call" {
				s.noteClient(client)
				if !s.allowed(client, token, p.Name) {
					r, _, _ := ok(map[string]any{"code": "tool_disabled",
						"error": "Tool " + p.Name + " đang bị tắt cho AI này trong Cài đặt của app Ghosthand – hỏi người dùng nếu cần bật."})
					r.IsError = true
					return r, nil
				}
			}
		}
		res, err := next(ctx, method, req)
		if r, ok := res.(*mcp.ListToolsResult); ok && err == nil && method == "tools/list" {
			s.noteClient(client)
			r.Tools = slices.DeleteFunc(slices.Clone(r.Tools), func(t *mcp.Tool) bool { return !s.allowed(client, token, t.Name) })
		}
		return res, err
	}
}

// withClient – ?client=<tên> (client nối thẳng HTTP) thành header như proxy stdio, nếu chưa có.
func withClient(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if q := r.URL.Query().Get("client"); q != "" && r.Header.Get(ClientHeader) == "" {
			r.Header.Set(ClientHeader, q)
		}
		next.ServeHTTP(w, r)
	})
}
