package engine

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"ghosthand/internal/device"
	"ghosthand/internal/device/devicetest"
	"ghosthand/internal/model"
	"ghosthand/internal/model/modeltest"
	"ghosthand/internal/script/scripttest"
)

// burstDesk – máy giả của một cụm: đổi hiện trạng (cửa sổ, màn hình) sau node thứ n.
type burstDesk struct {
	mu       sync.Mutex
	wins     []model.WindowInfo
	displays []model.Rect
}

func (d *burstDesk) set(f func(d *burstDesk)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	f(d)
}

type burstWins struct {
	devicetest.FakeWindows
	d *burstDesk
}

func (w *burstWins) List() ([]model.WindowInfo, error) {
	w.d.mu.Lock()
	defer w.d.mu.Unlock()
	return append([]model.WindowInfo(nil), w.d.wins...), nil
}

// raise đưa cửa sổ id lên đầu + đang nhận phím.
func raise(id uint64) func(*burstDesk) {
	return func(d *burstDesk) {
		top, rest := []model.WindowInfo{}, []model.WindowInfo{}
		for _, w := range d.wins {
			if w.Front = w.ID == id; w.Front {
				top = append(top, w)
			} else {
				rest = append(rest, w)
			}
		}
		d.wins = append(top, rest...)
	}
}

func TestBurstStops(t *testing.T) {
	t.Parallel()
	form := model.WindowInfo{ID: 1, PID: 10, App: "Chrome", Title: "Form", Box: model.Rect{X: 100, Y: 100, W: 600, H: 400}}
	chat := model.WindowInfo{ID: 2, PID: 20, App: "Claude", Title: "Chat", Box: model.Rect{X: 700, Y: 100, W: 300, H: 400}}
	popup := model.WindowInfo{ID: 3, PID: 30, App: "Mail", Title: "Thư mới", Box: model.Rect{X: 0, Y: 0, W: 200, H: 100}}
	menu := model.WindowInfo{ID: 4, PID: 10, App: "Chrome", Box: model.Rect{X: 150, Y: 150, W: 80, H: 200}}
	wait := func() model.Step {
		return modeltest.Step(model.StepWait, func(s *model.Step) { s.DelayAfter = 1 })
	}
	for name, c := range map[string]struct {
		front uint64 // cửa sổ trước lúc bắt đầu (mặc định form)
		first *model.Step
		max   time.Duration
		after map[string]func(e *Engine, d *burstDesk) // theo ref node vừa xong
		why   string
		next  string
	}{
		"suôn": {},
		"cú bấm đầu kéo app đích lên trên app AI": {front: 2, first: ptr(clickAt(300, 300)), after: map[string]func(*Engine, *burstDesk){
			"n1": func(_ *Engine, d *burstDesk) { d.set(raise(1)) }}},
		"app đích lên trước hơi muộn": {front: 2, first: ptr(clickAt(300, 300)), after: map[string]func(*Engine, *burstDesk){
			"n1": func(_ *Engine, d *burstDesk) { time.AfterFunc(80*time.Millisecond, func() { d.set(raise(1)) }) }}},
		"bấm mà app khác lên": {front: 2, first: ptr(clickAt(300, 300)), after: map[string]func(*Engine, *burstDesk){
			"n1": func(_ *Engine, d *burstDesk) {
				d.set(func(d *burstDesk) { d.wins = append(d.wins, popup) })
				d.set(raise(3))
			}}, why: CutTarget, next: "s2"},
		"cửa sổ khác chen": {after: map[string]func(*Engine, *burstDesk){
			"n2": func(_ *Engine, d *burstDesk) { d.set(raise(2)) }}, why: CutTarget, next: "s3"},
		"menu xổ không tên của chính app": {after: map[string]func(*Engine, *burstDesk){
			"n2": func(_ *Engine, d *burstDesk) {
				d.set(func(d *burstDesk) { d.wins = append(d.wins, menu) })
				d.set(raise(4))
			}}},
		"cửa sổ dời": {after: map[string]func(*Engine, *burstDesk){
			"n2": func(_ *Engine, d *burstDesk) { d.set(func(d *burstDesk) { d.wins[0].Box.X += 40 }) }}, why: CutTarget, next: "s3"},
		"rút màn hình": {after: map[string]func(*Engine, *burstDesk){
			"n1": func(_ *Engine, d *burstDesk) { d.set(func(d *burstDesk) { d.displays = d.displays[:1] }) }}, why: CutTarget, next: "s2"},
		"người dùng chạm máy": {after: map[string]func(*Engine, *burstDesk){
			"n1": func(e *Engine, _ *burstDesk) { e.Pause(); e.Resume() }}, why: CutTouched, next: "s2"},
		"vừa được duyệt": {after: map[string]func(*Engine, *burstDesk){
			"n1": func(e *Engine, _ *burstDesk) { e.burst.asked = true }}, why: CutApproved, next: "s2"},
		"hết giờ": {max: time.Nanosecond, why: CutTime, next: "s2"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := &burstDesk{wins: []model.WindowInfo{form, chat}, displays: []model.Rect{fxScreen, {X: 1000, W: 1000, H: 800}}}
			d.set(raise(max(c.front, 1)))
			steps := []model.Step{wait(), wait(), wait()}
			if c.first != nil {
				steps[0] = *c.first
			}
			e := newEngine(&devicetest.FakeInput{}, scripttest.Linear(model.Script{Loops: 1, Steps: steps}), nil)
			e.wins, e.screen, e.displays = &burstWins{d: d}, fxScreen, d.displays
			e.burst.opt = &Burst{Max: 5 * time.Second, Displays: func() []model.Rect {
				d.mu.Lock()
				defer d.mu.Unlock()
				return d.displays
			}}
			if c.max > 0 {
				e.burst.opt.Max = c.max
			}
			ran := 0
			e.onNode = func(r model.StepResult) {
				ran++
				if f := c.after[r.Ref]; f != nil {
					f(e, d)
				}
			}
			if err := e.Run(context.Background()); err != nil {
				t.Fatal(err)
			}
			cut := e.Cut()
			switch {
			case c.why == "" && (cut != nil || ran != 3):
				t.Fatalf("phải chạy hết: %d node, %+v", ran, cut)
			case c.why != "" && (cut == nil || cut.Why != c.why || cut.Next != e.sc.Steps[int(c.next[1]-'1')].ID || ran != int(c.next[1]-'1')):
				t.Fatalf("cần dừng %s trước %s: %d node, %+v", c.why, c.next, ran, cut)
			}
		})
	}
}

// Bấm không tác dụng thì node sau (dựa trên cú bấm đó) không chạy – trừ khi đang gõ vào chính ô đã focus sẵn.
func TestBurstAfterIdleClick(t *testing.T) {
	t.Parallel()
	win := model.WindowInfo{ID: 1, PID: 10, App: "Chrome", Title: "Form", Front: true, Box: model.Rect{X: 100, Y: 100, W: 600, H: 400}}
	for name, c := range map[string]struct {
		focus model.Rect
		typed bool
	}{
		"không biết ô nào focus": {},
		"ô khác đang focus":      {focus: model.Rect{X: 260, Y: 400, W: 200, H: 30}},
		"cả trang đang focus":    {focus: win.Box},
		"chính ô vừa bấm":        {focus: model.Rect{X: 260, Y: 285, W: 200, H: 30}, typed: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in := &devicetest.FakeInput{}
			e := newEngine(in, scripttest.Linear(model.Script{Loops: 1, Steps: []model.Step{clickAt(300, 300), modeltest.Step(model.StepText, func(s *model.Step) { s.Text = "z" })}}), nil)
			e.scr, e.watchClicks, e.screen, e.displays = &liveScreen{in: in, paint: still}, true, fxScreen, []model.Rect{fxScreen}
			e.wins = &devicetest.FakeWindows{Wins: []model.WindowInfo{win}}
			e.entry = func() device.Entry { return device.Entry{State: device.EntryClear, Box: c.focus} }
			e.burst.opt = &Burst{Max: 5 * time.Second, Displays: func() []model.Rect { return nil }}
			if err := e.Run(context.Background()); err != nil {
				t.Fatal(err)
			}
			if got := slices.Contains(in.Lines(), "type z"); got != c.typed || (e.Cut() == nil) != c.typed || !c.typed && e.Cut().Why != CutNoEffect {
				t.Fatalf("gõ %v, dừng %+v", got, e.Cut())
			}
		})
	}
}

func ptr[T any](v T) *T { return &v }
