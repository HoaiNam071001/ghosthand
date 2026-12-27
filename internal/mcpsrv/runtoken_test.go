package mcpsrv

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"ghosthand/internal/session"
	"ghosthand/internal/store"
)

// Lời gọi kèm mã lượt của trợ lý trong app: chỉ thấy nhóm tool nhỏ, mã đi tới tận lượt chạy.
func TestAssistantToken(t *testing.T) {
	back := &fakeBackend{dir: t.TempDir(), revs: store.NewRevisions(), settings: store.MCPSettings{Enabled: true, OffTools: []string{"screenshot"}}}
	back.sess, back.in = fakeSession()
	srv := New(back)
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set(RunHeader, "ma-luot")
		srv.Handler().ServeHTTP(w, r)
	})
	list := post(t, h, "/mcp", "claude-code", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	for tool, want := range map[string]bool{"run_step": true, "describe_screen": true, "update_app": false, "create_script": false, "screenshot": false} {
		if strings.Contains(list, `"name":"`+tool+`"`) != want {
			t.Errorf("%s: muốn %v", tool, want)
		}
	}
	if got := post(t, h, "/mcp", "", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"update_app","arguments":{}}}`); !strings.Contains(got, "tool_disabled") {
		t.Errorf("tool ngoài nhóm phải bị từ chối: %s", got)
	}
	step := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"run_step","arguments":{"draft":"tro-ly","step":{"type":"type","text":"a","delayAfter":0}}}}`
	if got := post(t, h, "/mcp", "", step); back.lastOpt.Token != "ma-luot" {
		t.Errorf("run_step không mang mã lượt: %+v %s", back.lastOpt, got)
	}
	if n := srv.DraftSize(AssistantDraft); n != 1 {
		t.Errorf("nháp có %d bước", n)
	}
	if sc, err := srv.Draft(AssistantDraft); err != nil || len(sc.Steps) != 1 {
		t.Errorf("%+v %v", sc, err)
	}
	srv.DropDraft(AssistantDraft)
	if _, err := srv.Draft(AssistantDraft); err == nil || srv.DraftSize(AssistantDraft) != 0 {
		t.Error("nháp đã bỏ mà vẫn còn")
	}
	back.lastOpt = session.Options{}
	post(t, srv.Handler(), "/mcp", "", step)
	if back.lastOpt.Token != "" || runToken(context.Background()) != "" {
		t.Errorf("AI nối từ ngoài không được có mã lượt: %+v", back.lastOpt)
	}
}
