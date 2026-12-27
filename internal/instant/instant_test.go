package instant

import (
	"testing"

	"ghosthand/internal/model"
)

var saved = []Script{
	{Name: "Báo cáo doanh thu tuần", Path: "/k/bao-cao.json"},
	{Name: "Mở mail", Path: "/k/mail.json"},
	{Name: "Trùng", Path: "/k/1.json"},
	{Name: "Trùng", Path: "/k/2.json"},
}

func TestMatch(t *testing.T) {
	aliases := []Alias{{Name: "Trang nội bộ", Target: "https://noi-bo.example"}, {Name: "sáng", Target: "/k/sang.json"}, {Name: "rỗng"}}
	cases := []struct {
		text, path, kind string
		stop, ok         bool
	}{
		{text: "Mở mail", path: "/k/mail.json", ok: true},
		{text: "  mo MAIL! ", path: "/k/mail.json", ok: true},
		{text: "chạy Báo cáo doanh thu tuần", path: "/k/bao-cao.json", ok: true},
		{text: "mở mail rồi gửi cho Lan"},
		{text: "mở mail, báo cáo doanh thu tuần"},
		{text: "trùng"},
		{text: "rỗng"},
		{text: ""},
		{text: "?!"},
		{text: "sáng", path: "/k/sang.json", ok: true},
		{text: "trang noi bo", kind: model.StepOpen, ok: true},
		{text: "Cuộn xuống", kind: model.StepScroll, ok: true},
		{text: "tai lai", kind: model.StepKey, ok: true},
		{text: "dừng lại.", stop: true, ok: true},
	}
	for _, c := range cases {
		got, ok := Match(c.text, saved, aliases)
		kind := ""
		if len(got.Step) > 0 {
			kind = got.Step[0].Type
		}
		if ok != c.ok || got.Path != c.path || got.Stop != c.stop || kind != c.kind {
			t.Errorf("%q → %+v ok=%v", c.text, got, ok)
		}
	}
}

func TestBuiltinsBuild(t *testing.T) {
	for name, build := range builtins {
		if c := build(); !c.Stop && len(c.Step) != 1 {
			t.Errorf("%s: %+v", name, c)
		}
	}
}

func TestSuggest(t *testing.T) {
	if got := Suggest("làm báo cáo doanh thu tuần này giúp tôi", saved); len(got) != 1 || got[0].Path != "/k/bao-cao.json" {
		t.Errorf("%+v", got)
	}
	if got := Suggest("gửi tin nhắn cho Lan", saved); len(got) != 0 {
		t.Errorf("%+v", got)
	}
}
