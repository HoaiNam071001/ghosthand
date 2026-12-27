package store

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ghosthand/internal/model"
)

func evAt(t time.Time, ref string) model.RunEvent {
	return model.RunEvent{At: t, Kind: model.EvNode, RunID: "r", Ref: ref}
}

func TestAILog(t *testing.T) {
	base := t.TempDir()
	l := NewAILog(base)
	day1 := time.Date(2026, 12, 27, 10, 0, 0, 0, time.Local)
	img := image.NewRGBA(image.Rect(0, 0, 640, 400))
	ev := evAt(day1, "n1")
	ev.Clip = &model.Clip{X: 50, Y: 50}
	l.Add(ev, img, img)
	l.Add(evAt(day1, "n2"), nil, nil)
	d := day1.Format(dayFormat)
	evs, err := l.Events(d)
	if err != nil || len(evs) != 2 || evs[0].Clip == nil || evs[0].Clip.After == "" || evs[1].Seq != 2 {
		t.Fatalf("%+v, %v", evs, err)
	}
	if s, err := l.Image(d, evs[0].Clip.Before); err != nil || !strings.HasPrefix(s, "data:image/jpeg") {
		t.Errorf("ảnh: %v", err)
	}
	for _, bad := range []string{"../x", "a/b.jpg", ""} {
		if _, err := l.Image(d, bad); err == nil {
			t.Errorf("tên ảnh %q phải bị chặn", bad)
		}
	}
	if _, err := l.Events("../2026"); err == nil {
		t.Error("ngày lạ phải bị chặn")
	}

	// app tắt giữa lúc ghi rồi mở lại: đếm tiếp, dòng dở không nuốt mốc mới
	p := filepath.Join(base, aiLogDir, d+".jsonl")
	b, _ := os.ReadFile(p)
	os.WriteFile(p, append(b, `{"seq":3,"ki`...), 0o600)
	l = NewAILog(base)
	l.Add(evAt(day1, "n4"), nil, nil)
	if evs, _ = l.Events(d); len(evs) != 3 || evs[2].Ref != "n4" || evs[2].Seq != 3 {
		t.Errorf("mở lại: %+v", evs)
	}

	// chỉ giữ 7 ngày
	for i := 1; i <= 9; i++ {
		l.Add(evAt(day1.AddDate(0, 0, i), "x"), nil, nil)
	}
	l.Flush()
	if days := l.Days(); len(days) != aiLogDays || days[0] != "2027-01-05" {
		t.Errorf("%v", days)
	}
	if _, err := os.Stat(filepath.Join(base, aiLogDir, d)); err == nil {
		t.Error("ảnh ngày cũ chưa dọn")
	}

	if err := l.Clear(); err != nil || len(l.Days()) != 0 {
		t.Errorf("xoá: %v, còn %v", err, l.Days())
	}
	l.Add(evAt(day1.AddDate(0, 0, 9), "sau"), nil, nil)
	if evs, _ = l.Events("2027-01-05"); len(evs) != 1 {
		t.Errorf("xoá xong phải ghi tiếp được: %+v", evs)
	}
}

// Hàng đợi đầy: không chờ, mốc sau báo đã mất bao nhiêu.
func TestAILogGap(t *testing.T) {
	l := newAILog(t.TempDir(), 2)
	now := time.Now()
	for range 5 {
		l.Add(evAt(now, "n"), nil, nil)
	}
	go l.serve()
	l.Flush()
	l.Add(evAt(now, "cuối"), nil, nil)
	evs, err := l.Events(now.Format(dayFormat))
	if err != nil || len(evs) != 4 || evs[2].Kind != model.EvGap || evs[2].Lost != 3 || evs[3].Ref != "cuối" {
		t.Errorf("%+v, %v", evs, err)
	}
}
