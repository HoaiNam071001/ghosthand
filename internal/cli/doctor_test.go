package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ghosthand/internal/doctor"
	"ghosthand/internal/store"
)

func TestDoctorCommand(t *testing.T) {
	checks := []doctor.Check{{ID: "ocr", Name: "Đọc chữ", State: doctor.OK}, {ID: "capture", Name: "Chụp màn hình", State: doctor.Fail, Msg: "đen", Fix: "bật quyền"}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/doctor" || r.URL.Path == "/self-check" && r.Method == "POST" {
			_ = json.NewEncoder(w).Encode(checks)
		}
	}))
	defer srv.Close()
	port := 0
	if _, p, ok := strings.Cut(srv.URL, "127.0.0.1:"); ok {
		_ = json.Unmarshal([]byte(p), &port)
	}
	c := &Client{HTTP: srv.Client(), Info: func() (store.APIInfo, error) { return store.APIInfo{Port: port}, nil }}
	var out, errOut bytes.Buffer
	if code := Main([]string{"doctor"}, c, &out, &errOut); code != ExitFail || !strings.Contains(out.String(), "✗ Chụp màn hình: đen") || !strings.Contains(out.String(), "→ bật quyền") {
		t.Errorf("có mục hỏng: %d\n%s%s", code, &out, &errOut)
	}
	checks = checks[:1]
	out.Reset()
	if code := Main([]string{"self-check"}, c, &out, &errOut); code != ExitOK || !strings.Contains(out.String(), "Nhìn, tìm, bấm đều chạy") {
		t.Errorf("self-check: %d %s", code, &out)
	}
	out.Reset()
	if code := Main([]string{"doctor", "--json"}, c, &out, &errOut); code != ExitOK || !json.Valid(out.Bytes()) {
		t.Errorf("--json: %d %s", code, &out)
	}
	if code := Main([]string{"doctor", "--la"}, c, &out, &errOut); code != ExitUsage {
		t.Errorf("cờ lạ: %d", code)
	}
}

// App chưa mở: không tự mở, vẫn khám phần không cần app và nói rõ.
func TestDoctorOffline(t *testing.T) {
	c := &Client{HTTP: http.DefaultClient, Info: func() (store.APIInfo, error) { return store.APIInfo{}, nil },
		Launch: func() error { t.Error("doctor không được tự mở app"); return nil }}
	var out, errOut bytes.Buffer
	c.Doctor(false, &out, &errOut)
	if s := out.String(); !strings.Contains(s, "app chưa mở") || !strings.Contains(s, "Ổ đĩa") {
		t.Errorf("%s%s", s, &errOut)
	}
}
