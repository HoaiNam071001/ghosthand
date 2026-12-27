package schedule

import (
	"context"
	"time"

	"ghosthand/internal/model"
)

// Canh màn hình (76 C11): kích hoạt lúc thứ cần canh chuyển từ không thấy sang thấy.

const (
	watchEvery = 2 * time.Second
	watchLoad  = 10 // nghỉ gấp chừng này lần thời gian vừa nhìn: đọc chữ mất 0,5 s thì 5 s sau mới nhìn lại
	goneAfter  = 2  // số lần liền không thấy mới coi là mất – đọc chữ thỉnh thoảng trượt một lần
	errsBefore = 3  // số lần lỗi liền trước khi báo
)

// Watcher canh mọi hẹn giờ có Watch. Mọi hàm gọi trên một goroutine (Run).
type Watcher struct {
	// Look – thứ của s có đang trên màn hình không; lỗi = không biết.
	Look func(s model.Schedule) (bool, error)
	// Busy – đang chạy kịch bản: không nhìn. Thứ hiện ra trong lúc đó và còn đấy khi chạy xong thì vẫn được tính.
	Busy func() bool
	Fire func(s model.Schedule)
	// Fail – không nhìn được nhiều lần liền; mỗi lỗi báo một lần.
	Fail func(s model.Schedule, err error)

	now  func() time.Time
	eyes map[string]*eye
}

type eye struct {
	watch  model.Watch // đổi cài đặt thì canh lại từ đầu
	known  bool        // đã nhìn được lần nào chưa: thứ có sẵn lúc bắt đầu canh thì không kích hoạt
	seen   bool
	misses int
	next   time.Time // sớm nhất được nhìn lại
	fired  time.Time
	errs   int
	told   string
}

// Run canh tới khi ctx huỷ.
func (w *Watcher) Run(ctx context.Context, load func() []model.Schedule) {
	tick := time.NewTicker(watchEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			w.tick(load())
		}
	}
}

func (w *Watcher) tick(list []model.Schedule) {
	if w.now == nil {
		w.now = time.Now
	}
	eyes := make(map[string]*eye, len(list))
	for _, s := range list {
		if s.Watch == nil {
			continue
		}
		e := w.eyes[s.Path]
		if e == nil || e.watch != *s.Watch {
			e = &eye{watch: *s.Watch}
		}
		eyes[s.Path] = e
	}
	w.eyes = eyes
	for _, s := range list {
		if e := eyes[s.Path]; e != nil && s.Watch != nil && !w.now().Before(e.next) && !w.Busy() {
			w.look(s, e)
		}
	}
}

func (w *Watcher) look(s model.Schedule, e *eye) {
	start := w.now()
	seen, err := w.Look(s)
	now := w.now()
	e.next = now.Add(max(0, watchLoad*now.Sub(start)))
	if err != nil {
		if e.errs++; e.errs >= errsBefore && e.told != err.Error() {
			e.told = err.Error()
			w.Fail(s, err)
		}
		return
	}
	e.errs, e.told = 0, ""
	if !seen {
		if e.misses++; e.misses >= goneAfter || !e.known {
			e.seen = false
		}
		e.known = true
		return
	}
	fire := e.known && !e.seen && (e.fired.IsZero() || now.Sub(e.fired) >= s.Watch.Rest())
	e.known, e.seen, e.misses = true, true, 0
	if fire {
		e.fired = now
		w.Fire(s)
	}
}
