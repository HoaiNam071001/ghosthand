package model

import "testing"

func TestRankWindows(t *testing.T) {
	ws := []WindowInfo{
		{ID: 1, App: "Google Chrome", Title: "Hộp thư - Google Chrome"},
		{ID: 2, App: "Google Chrome", Title: "Zalo"},
		{ID: 3, App: "Zalo", Title: "Tin nhắn"},
		{ID: 4, App: "Zalo", Title: "Cuộc gọi"},
		{ID: 5, App: "Notes", Title: ""},
		{ID: 6, App: "Notes", Title: "Ghi chú"},
		{ID: 7, App: "Finder", Title: "Tải về", Minimized: true},
	}
	for q, want := range map[string][]uint64{
		"#4": {4}, "#99": nil, "": nil, "  ": nil,
		"zalo":          {2},    // đúng cả tiêu đề hơn đúng tên app
		"Google Chrome": {1, 2}, // hai cửa sổ cùng app
		"google chrome": {1, 2},
		"tin nhan":      {3}, // bỏ dấu
		"chrome":        {1}, // tiêu đề kết thúc bằng
		"cuoc":          {4},
		"notes":         {6}, // bỏ cửa sổ phụ không tiêu đề
		"tải về":        nil, // thu nhỏ
		"#abc":          nil,
	} {
		var got []uint64
		for _, w := range RankWindows(ws, q) {
			got = append(got, w.ID)
		}
		if len(got) != len(want) {
			t.Errorf("%q: %v, cần %v", q, got, want)
			continue
		}
		for i := range got {
			if got[i] != want[i] {
				t.Errorf("%q: %v, cần %v", q, got, want)
			}
		}
	}
	if s := WindowList(ws, 2); s != `Google Chrome – "Hộp thư - Google Chrome" #1; Google Chrome – "Zalo" #2; … còn 5` {
		t.Error(s)
	}
}
