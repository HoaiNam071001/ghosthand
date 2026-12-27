package mcphost

import (
	"encoding/json"
	"strings"
	"testing"
)

const testExe = `/Applications/A <&> "B"/ghosthand`

// Nối rồi gỡ phải ra đúng từng byte file ban đầu.
func TestRoundTripJSON(t *testing.T) {
	files := map[string]string{
		"rỗng {}":               `{}`,
		"{} có khoảng trắng":    "{ }\n",
		"{} nhiều dòng":         "{\n}\n",
		"chưa có mcpServers":    "{\n  \"theme\": \"dark\",\n  \"n\": 12345678901234567890\n}\n",
		"mcpServers rỗng":       "{\n  \"mcpServers\": {},\n  \"z\": 1\n}",
		"mcpServers rỗng hai":   "{\n  \"mcpServers\": {\n  }\n}",
		"có server khác":        "{\n    \"mcpServers\": {\n        \"khac\": {\n            \"command\": \"x\"\n        }\n    },\n    \"b\": [1, 2.50, 1e400],\n    \"a\": null\n}\n",
		"tab":                   "{\n\t\"mcpServers\": {\n\t\t\"khac\": {\"command\": \"x\"}\n\t}\n}\n",
		"một dòng":              `{"z":1,"mcpServers":{"khac":{"command":"a\"{,:"}},"a":2}`,
		"một dòng chưa có":      `{"z":1}`,
		"BOM":                   "\xef\xbb\xbf{\n  \"z\": 1\n}\n",
		"CRLF":                  "{\r\n  \"z\": 1,\r\n  \"mcpServers\": {\r\n    \"k\": {}\r\n  }\r\n}\r\n",
		"dấu phẩy đứng trước":   "{\n  \"z\": 1\n , \"y\": 2\n}",
		"tên có ký tự thoát":    `{"mcpServers": {"gh\u006fsthand2": {"command": "x"}}}`,
		"khoá lồng cùng tên":    `{"projects": {"/a": {"mcpServers": {"ghosthand": {"command": "y"}}}}, "mcpServers": {}}`,
		"khối ngoài cùng trống": "\n\n{}\n\n",
	}
	f := jsonServers{path: []string{"mcpServers"}, entry: claudeCodeEntry}
	for name, src := range files {
		roundTrip(t, name, f, src, func(b []byte) {
			if !json.Valid([]byte(strings.TrimPrefix(string(b), string(utf8BOM)))) {
				t.Errorf("%s: JSON hỏng:\n%s", name, b)
			}
			if strings.Contains(src, "\r\n") && strings.Count(string(b), "\n") != strings.Count(string(b), "\r\n") {
				t.Errorf("%s: lẫn kiểu xuống dòng: %q", name, b)
			}
		})
	}
}

func TestRoundTripTOML(t *testing.T) {
	files := map[string]string{
		"rỗng":                    "",
		"có khối khác":            "model = \"x\"\n\n[mcp_servers.khac]\ncommand = \"y\"\nargs = [\n  \"a\", # [mcp_servers.ghosthand]\n  [\"b\"],\n]\n",
		"không xuống dòng cuối":   "a = 1",
		"CRLF":                    "a = 1\r\n[b]\r\nc = 'd'\r\n",
		"chuỗi nhiều dòng":        "s = \"\"\"\n[mcp_servers.ghosthand]\ncommand = \"giả\" \\\"\"\"\n\"\"\"\n[t]\nx = '''\n['''\n",
		"kết bằng dòng trống":     "a = 1\n\n\n",
		"chỉ ghi chú":             "# ghi chú\n",
		"tên bảng có nháy":        "[projects.\"/a.b/c d\"]\ntrust = \"trusted\"\n",
		"chuỗi kết bằng dấu nháy": "s = \"\"\"a\"\"\"\"\nb = 1\n",
	}
	for name, src := range files {
		roundTrip(t, name, tomlFormat{}, src, func([]byte) {})
	}
}

func roundTrip(t *testing.T, name string, f format, src string, check func([]byte)) {
	t.Helper()
	if got, err := f.read([]byte(src)); err != nil || got != nil {
		t.Errorf("%s: đọc trước khi nối = %+v, %v", name, got, err)
		return
	}
	with, err := f.set([]byte(src), testExe)
	if err != nil {
		t.Errorf("%s: nối: %v", name, err)
		return
	}
	check(with)
	if got, err := f.read(with); err != nil || got == nil || got.command != testExe {
		t.Errorf("%s: đọc lại = %+v, %v\n%s", name, got, err, with)
	}
	if again, err := f.set(with, testExe); err != nil || string(again) != string(with) {
		t.Errorf("%s: nối lần hai đổi file (%v):\n%s\n---\n%s", name, err, with, again)
	}
	back, err := f.remove(with)
	if err != nil || string(back) != src {
		t.Errorf("%s: gỡ (%v)\ngốc  %q\ncòn  %q\nnối  %q", name, err, src, back, with)
	}
}

// Trỏ lại exe khác thì giữ env và những gì người dùng tự thêm.
func TestRepointKeepsExtras(t *testing.T) {
	f := jsonServers{path: []string{"mcpServers"}, entry: stdioEntry}
	got, err := f.set([]byte(`{"mcpServers": {"ghosthand": {"env": {"A": "1"}, "command": "/cu"}, "x": {}}}`), "/moi")
	if want := `{"mcpServers": {"ghosthand": {"env": {"A": "1"}, "command": "/moi", "args": ["--mcp"]}, "x": {}}}`; err != nil || string(got) != want {
		t.Errorf("JSON: %s, %v", got, err)
	}
	got, err = f.set([]byte(`{"mcpServers": {"ghosthand": {"url": "http://a"}}}`), "/moi")
	if err != nil || strings.Contains(string(got), "url") || !strings.Contains(string(got), `"/moi"`) {
		t.Errorf("URL → exe: %s, %v", got, err)
	}
	src := "[mcp_servers.ghosthand]\ncommand = '/cu' # cũ\nargs = [\"--mcp\"]\n\n[mcp_servers.ghosthand.env]\nA = \"1\"\n\n[khac]\nb = 1\n"
	got, err = tomlSet([]byte(src), "/moi")
	if want := strings.Replace(src, "'/cu' # cũ", `"/moi"`, 1); err != nil || string(got) != want {
		t.Errorf("TOML: %s, %v", got, err)
	}
	if got, err = tomlRemove(got); err != nil || string(got) != "\n[khac]\nb = 1\n" {
		t.Errorf("gỡ cả bảng con: %q, %v", got, err)
	}
	// app khác thêm bảng ngay sau, không có dòng trống → hai dòng không dính vào nhau
	if got, _ = tomlRemove([]byte("a = 1\n[mcp_servers.ghosthand]\ncommand = \"/x\"\n[b]\n")); string(got) != "a = 1\n[b]\n" {
		t.Errorf("gỡ ở giữa: %q", got)
	}
}

func TestRefuseUnknownShape(t *testing.T) {
	f := jsonServers{path: []string{"mcpServers"}, entry: stdioEntry}
	for _, src := range []string{"{hỏng", "{\n  // ghi chú\n  \"a\": 1\n}", `{"a": 1,}`, `[]`, `{"mcpServers": []}`, `{"mcpServers": null}`} {
		if out, err := f.set([]byte(src), testExe); !isManual(err) {
			t.Errorf("JSON %s: %s, %v", src, out, err)
		}
	}
	for _, src := range []string{"a = \"\"\"\nhở", "a = [1,\n", "mcp_servers = {}", "[mcp_servers]\nghosthand = { command = \"x\" }",
		"[mcp_servers.ghosthand]\ncommand = \"x\"\n[khac]\n[mcp_servers.ghosthand.env]\na = 1", "chữ thường"} {
		if out, err := tomlSet([]byte(src), testExe); !isManual(err) {
			t.Errorf("TOML %q: %s, %v", src, out, err)
		}
	}
}

func TestOpenCodeVersions(t *testing.T) {
	v1 := "{\n  \"mcp\": {\n    \"x\": {\"type\": \"local\", \"command\": [\"a\"]}\n  }\n}"
	v2 := "{\n  \"mcp\": {\n    \"servers\": {}\n  }\n}"
	for name, src := range map[string]string{"v1": v1, "v2": v2, "v1 có server tên servers": `{"mcp": {"servers": {"type": "local", "command": ["a"]}}}`} {
		roundTrip(t, name, openCode{}, src, func(b []byte) {
			if v2 := name == "v2"; strings.Contains(string(b), `"enabled"`) == v2 {
				t.Errorf("%s: %s", name, b)
			}
		})
	}
	for _, src := range []string{"", "{}", `{"mcp": {}}`} {
		if _, err := (openCode{}).set([]byte(src), testExe); err != errUnknownVersion {
			t.Errorf("%q: %v", src, err)
		}
	}
}
