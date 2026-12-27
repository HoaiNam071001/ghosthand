package mcphost

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestClientConfigs(t *testing.T) {
	cs := ClientConfigs(`C:\Program Files\AC\ghosthand.exe`, 0, "")
	for _, c := range cs {
		if strings.HasPrefix(c.Text, "{") && !json.Valid([]byte(c.Text)) {
			t.Errorf("%s: JSON hỏng: %s", c.Client, c.Text)
		}
		if !strings.Contains(c.Text, "--mcp") {
			t.Errorf("%s: thiếu --mcp", c.Client)
		}
	}
	if !strings.Contains(cs[1].Text, `"C:\Program Files\AC\ghosthand.exe" --mcp`) {
		t.Errorf("Claude Code: %s", cs[1].Text)
	}
	cs = ClientConfigs("/a/ghosthand", 47800, "tok")
	if last := cs[len(cs)-1]; !strings.Contains(last.Text, "http://127.0.0.1:47800/mcp") || !strings.Contains(last.Text, "Bearer tok") {
		t.Errorf("http: %+v", last)
	}
}
