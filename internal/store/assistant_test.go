package store

import (
	"math"
	"strings"
	"testing"
	"time"

	"ghosthand/internal/ai"
)

func TestAIPriceAndUsage(t *testing.T) {
	tempConfig(t)
	p := AIPrice{In: 2, Cached: 0.2, Out: 10}
	u := ai.Usage{In: 1_000_000, CachedIn: 500_000, Out: 100_000}
	if got := p.Cost(u); math.Abs(got-2.1) > 1e-9 {
		t.Error(got)
	}
	if (AIPrice{In: 2}).Cost(u) != 0 {
		t.Error("thiếu giá ra thì không tính tiền")
	}
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.Local)
	_, _ = AddAIUsage(now.AddDate(0, 0, -40), u, 9)
	_, _ = AddAIUsage(now, u, 1)
	if d, err := AddAIUsage(now, u, 1.5); err != nil || d.USD != 2.5 || AIUsageOn(now).In != 2_000_000 {
		t.Errorf("%+v %v", d, err)
	}
	if days, _, _ := loadUsage(); len(days) != 1 {
		t.Error("ngày quá cũ phải bỏ", days)
	}
}

func TestAssistantNotes(t *testing.T) {
	tempConfig(t)
	for _, bad := range []string{"", " ", strings.Repeat("a", 201), "mật khẩu mail: abc123", "password = x", "sk-abcdefghijklmnopqrstuv", "khoá AbCd1234EfGh5678IjKl90"} {
		if _, err := AddAssistantNote(bad); err == nil {
			t.Errorf("phải từ chối %q", bad)
		}
	}
	for _, good := range []string{"Lan = lan@x.vn trong Outlook", "báo cáo ở https://docs.google.com/spreadsheets/bao-cao-thang", "đừng nhập mật khẩu hộ tôi"} {
		if _, err := AddAssistantNote(good); err != nil {
			t.Errorf("%q: %v", good, err)
		}
	}
	list, err := RemoveAssistantNote("Lan = lan@x.vn trong Outlook")
	if err != nil || len(list) != 2 || len(AssistantNotes()) != 2 {
		t.Error(list, err)
	}
	for i := range notesMax {
		_, err = AddAssistantNote(strings.Repeat("b", i+1))
	}
	if err == nil {
		t.Error("quá 30 điều phải từ chối")
	}
}

func TestAssistantMoney(t *testing.T) {
	if _, err := (AssistantSettings{TaskUSD: 1}).Clean(); err == nil {
		t.Error("đặt trần mà chưa có giá thì không giữ được trần")
	}
	if _, err := (AssistantSettings{Agent: AgentAPI, TaskUSD: 1, Price: AIPrice{In: 1, Out: 5}}).Clean(); err != nil {
		t.Error(err)
	}
	if _, err := (AssistantSettings{DayUSD: math.NaN()}).Clean(); err == nil {
		t.Error("NaN")
	}
}

func tempConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(k, dir)
	}
}
