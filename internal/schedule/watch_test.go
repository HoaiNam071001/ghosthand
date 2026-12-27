package schedule

import (
	"errors"
	"testing"
	"time"

	"ghosthand/internal/model"
)

// Mỗi ký tự là một nhịp 2 s: # thấy, . không thấy, ! lỗi, b đang chạy kịch bản khác (mà thứ đó đang hiện).
func TestWatcher(t *testing.T) {
	cases := []struct {
		name, seq    string
		restS        int
		fires, fails int
	}{
		{"hiện liên tục một phút", ".." + repeat("#", 30), 10, 1, 0},
		{"có sẵn lúc bắt đầu canh", repeat("#", 10), 10, 0, 0},
		{"mất hẳn rồi hiện lại sau khoảng nghỉ", ".##" + repeat(".", 10) + "##", 10, 2, 0},
		{"nhấp nháy trong khoảng nghỉ", ".##..##..##", 60, 1, 0},
		{"đọc trượt một lần không phải là mất", ".########.########", 10, 1, 0},
		{"đang chạy việc khác: đợi xong mới tính", ".bbb##", 10, 1, 0},
		{"hiện rồi mất trong lúc chạy việc khác", ".bbb..", 10, 0, 0},
		{"lỗi không phải là mất", ".##!!!!!!##", 10, 1, 1},
		{"lỗi thoáng qua không báo", ".!!.!!.", 10, 0, 0},
	}
	for _, c := range cases {
		now, ch := time.Unix(0, 0), byte('.')
		fires, fails := 0, 0
		w := &Watcher{
			now:  func() time.Time { return now },
			Busy: func() bool { return ch == 'b' },
			Look: func(model.Schedule) (bool, error) {
				if ch == '!' {
					return false, errors.New("hỏng")
				}
				return ch == '#', nil
			},
			Fire: func(model.Schedule) { fires++ },
			Fail: func(model.Schedule, error) { fails++ },
		}
		list := []model.Schedule{{Path: "a", Watch: &model.Watch{Kind: model.WatchText, Text: "x", RestS: c.restS}}, {Path: "b", Time: "08:00"}}
		for i := range len(c.seq) {
			ch = c.seq[i]
			w.tick(list)
			now = now.Add(watchEvery)
		}
		if fires != c.fires || fails != c.fails {
			t.Errorf("%s: kích hoạt %d, báo lỗi %d; cần %d, %d", c.name, fires, fails, c.fires, c.fails)
		}
	}
}

// Nhìn chậm thì nhìn thưa; đổi cài đặt thì canh lại từ đầu.
func TestWatcherPace(t *testing.T) {
	now, looks, seen := time.Unix(0, 0), 0, false
	fires := 0
	w := &Watcher{
		now: func() time.Time { return now }, Busy: func() bool { return false }, Fail: func(model.Schedule, error) {},
		Look: func(model.Schedule) (bool, error) { looks++; now = now.Add(time.Second); return seen, nil },
		Fire: func(model.Schedule) { fires++ },
	}
	list := func(text string) []model.Schedule {
		return []model.Schedule{{Path: "a", Watch: &model.Watch{Kind: model.WatchText, Text: text}}}
	}
	for range 10 {
		w.tick(list("x"))
		now = now.Add(watchEvery)
	}
	if looks != 2 {
		t.Errorf("mỗi lần nhìn mất 1 s mà nhìn %d lần trong 20 s", looks)
	}
	seen = true
	w.tick(list("y"))
	if fires != 0 {
		t.Error("vừa đổi thứ cần canh, thứ mới có sẵn: không kích hoạt")
	}
}

func repeat(s string, n int) string {
	out := ""
	for range n {
		out += s
	}
	return out
}
