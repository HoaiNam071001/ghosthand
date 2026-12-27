package policy

import (
	"testing"

	"ghosthand/internal/model"
	"ghosthand/internal/risk"
)

var (
	notes = App{"com.apple.Notes", "Ghi chú"}
	chat  = App{`C:\Program Files\Zalo\Zalo.exe`, "Zalo"}
)

func TestDecide(t *testing.T) {
	click := func(apps ...App) Action { return Action{Class: Click, OnApp: true, Apps: apps} }
	web := func(host string) Action { return Action{Class: Open, Web: true, Host: host} }
	risky := click(notes)
	risky.Risk = risk.High
	for name, c := range map[string]struct {
		r    Rules
		a    Action
		want Do
	}{
		"không luật":                    {Rules{}, click(), Allow},
		"app cấm":                       {Rules{DenyApps: []App{{Name: "com.apple.notes"}}}, click(notes), Deny},
		"cấm theo tên app":              {Rules{DenyApps: []App{{Name: "ghi chú"}}}, click(notes), Deny},
		"cấm theo exe":                  {Rules{DenyApps: []App{{Name: "zalo"}}}, click(chat), Deny},
		"cấm theo mã app":               {Rules{DenyApps: []App{{ID: "com.apple.Notes", Name: "Notes"}}}, click(notes), Deny},
		"exe cùng tên, khác thư mục":    {Rules{DenyApps: []App{{ID: `D:\Zalo\ZALO.exe`, Name: "Zalo PC"}}}, click(chat), Deny},
		"app khác":                      {Rules{DenyApps: []App{{Name: "com.apple.notes"}}}, click(chat), Allow},
		"app ẩn":                        {Rules{HideApps: []App{{Name: "Zalo"}}}, click(chat), Deny},
		"không biết app":                {Rules{DenyApps: []App{{Name: "x"}}}, click(), Deny},
		"app rỗng":                      {Rules{DenyApps: []App{{Name: "x"}}}, click(App{}), Deny},
		"kéo: đích thả là app cấm":      {Rules{DenyApps: []App{{Name: "zalo.exe"}}}, click(notes, chat), Deny},
		"ngoài danh sách":               {Rules{OnlyApps: []App{{Name: "zalo"}}}, click(notes), Deny},
		"trong danh sách":               {Rules{OnlyApps: []App{{Name: "zalo"}}}, click(chat), Allow},
		"cấm thắng hỏi":                 {Rules{Deny: []Class{Click}, Ask: []Class{Click}}, click(notes), Deny},
		"cấm thắng cho":                 {Rules{OnlyApps: []App{{Name: "zalo"}}, DenyApps: []App{{Name: "zalo"}}}, click(chat), Deny},
		"hỏi theo loại":                 {Rules{Ask: []Class{Click}}, click(notes), Ask},
		"hậu quả lớn":                   {Rules{}, risky, Ask},
		"hậu quả lớn, đã tắt":           {Rules{SkipRisky: true}, risky, Allow},
		"lệnh khi có luật app":          {Rules{DenyApps: []App{{Name: "x"}}}, Action{Class: Shell}, Ask},
		"lệnh khi không có luật":        {Rules{}, Action{Class: Shell}, Allow},
		"trang cấm":                     {Rules{DenyHosts: []string{"bank.vn"}}, web("bank.vn"), Deny},
		"trang con":                     {Rules{DenyHosts: []string{"bank.vn"}}, web("ib.bank.vn"), Deny},
		"trang trùng đuôi":              {Rules{DenyHosts: []string{"bank.vn"}}, web("mybank.vn"), Allow},
		"trang ngoài danh sách":         {Rules{OnlyHosts: []string{"*.shop.vn"}}, web("bank.vn"), Deny},
		"không đọc được trang":          {Rules{OnlyHosts: []string{"shop.vn"}}, web(""), Deny},
		"không đọc được, chỉ có cấm":    {Rules{DenyHosts: []string{"shop.vn"}}, web(""), Allow},
		"luật app không đụng node HTTP": {Rules{DenyApps: []App{{Name: "x"}}}, Action{Class: URL, Web: true, Host: "a.vn"}, Allow},
	} {
		if v := c.r.Decide(c.a); v.Do != c.want || v.Do != Allow && v.Rule == "" {
			t.Errorf("%s: %+v", name, v)
		}
	}
}

// Mọi loại node hành động phải được khai nhóm – loại mới mà quên thì luật bỏ lọt.
func TestClassesCoverSteps(t *testing.T) {
	for _, typ := range model.StepTypes {
		if _, ok := classes[typ]; !ok && !model.IsControl(typ) {
			t.Errorf("node %q chưa khai trong policy/classify.go", typ)
		}
	}
}

func TestCleanAndHost(t *testing.T) {
	r, err := Rules{DenyApps: []App{{Name: " a "}, {Name: ""}, {Name: "a"}}, DenyHosts: []string{"https://bank.vn/dang-nhap"}, Ask: []Class{Shell}}.Clean()
	if err != nil || len(r.DenyApps) != 1 || !r.DeniedHost("x.bank.vn") || r.DeniedHost("shop.vn") {
		t.Errorf("%+v %v", r, err)
	}
	if _, err := (Rules{Deny: []Class{"bay"}}).Clean(); err == nil {
		t.Error("loại lạ phải lỗi")
	}
	if _, err := (Rules{DenyHosts: []string{"ftp://x"}}).Clean(); err == nil {
		t.Error("trang lạ phải lỗi")
	}
	for in, want := range map[string]string{"https://A.vn:8080/x": "a.vn", "a.vn/x": "a.vn", "file:///tmp/a": "", "mailto://x": ""} {
		if got := HostOf(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
