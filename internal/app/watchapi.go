package app

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ghosthand/internal/aiview"
	"ghosthand/internal/device"
	"ghosthand/internal/engine"
	"ghosthand/internal/model"
	"ghosthand/internal/notify"
	"ghosthand/internal/policy"
	"ghosthand/internal/schedule"
	"ghosthand/internal/script"
	"ghosthand/internal/store"
	"ghosthand/internal/toast"
)

// Canh màn hình (bước 76 C11): hẹn giờ có Watch thì kích hoạt khi thấy một thứ hiện ra (schedule.Watcher + engine.Sight).
// Mặc định chỉ báo; bật Run thì chạy kịch bản như hẹn giờ thường.

func (a *App) startWatcher(ctx context.Context) {
	l := looker{sights: map[string]sighting{}, view: aiview.New(ownWindows)}
	w := &schedule.Watcher{
		Look: l.look,
		Busy: func() bool { return a.sess.Running() != "" },
		Fire: a.fireWatch,
		Fail: func(s model.Schedule, err error) {
			if !errors.Is(err, engine.ErrDark) {
				a.emit("schedule:error", ScheduleError{Path: s.Path, Error: "không canh được: " + err.Error()})
			}
		},
	}
	go w.Run(ctx, store.Schedules)
}

// ownWindows – bỏ cửa sổ của chính app khỏi ảnh: chữ cần canh nằm sẵn trong hộp Hẹn giờ và màn soạn.
func ownWindows() policy.Rules {
	wins, _ := device.SystemWindows{}.List() // đọc lỗi thì View.Capture báo khi tự đọc lại
	for _, w := range wins {
		if w.PID == os.Getpid() {
			return policy.Rules{HideApps: []policy.App{{ID: w.AppID, Name: w.App}}}
		}
	}
	return policy.Rules{}
}

// looker giữ Sight giữa các lần nhìn (nhớ ảnh lần trước); đổi cài đặt hoặc sửa file kịch bản thì dựng lại.
type looker struct {
	view   aiview.View
	sights map[string]sighting
}

type sighting struct {
	watch  model.Watch
	preset string
	mod    time.Time
	sight  *engine.Sight
}

func (l looker) look(s model.Schedule) (bool, error) {
	st, err := os.Stat(s.Path)
	if err != nil {
		return false, errors.New("không thấy file kịch bản")
	}
	if !device.ScreenCaptureAllowed() { // chụp lúc chưa có quyền thì macOS bật hộp thoại
		return false, errors.New("chưa có quyền Ghi màn hình")
	}
	c, ok := l.sights[s.Path]
	if !ok || c.watch != *s.Watch || c.preset != s.Preset || !c.mod.Equal(st.ModTime()) {
		c = sighting{watch: *s.Watch, preset: s.Preset, mod: st.ModTime()}
		if c.sight, err = l.sightOf(s); err != nil {
			return false, err
		}
		l.sights[s.Path] = c
	}
	return c.sight.Look()
}

func (l looker) sightOf(s model.Schedule) (*engine.Sight, error) {
	sc, err := store.ReadScriptFile(s.Path)
	if err != nil {
		return nil, err
	}
	step, err := s.Watch.Step(sc.Steps)
	if err != nil {
		return nil, err
	}
	values, err := presetValues(s.Path, s.Preset)
	if err != nil {
		return nil, err
	}
	for i, in := range sc.Inputs {
		if v, ok := values[in.Key]; ok {
			sc.Inputs[i].Default = v
		}
	}
	if s.Watch.Kind == model.WatchNode {
		if step, err = script.WithInputDefaults(sc, step); err != nil {
			return nil, err
		}
	}
	return engine.New(nil, sc, engine.Options{Screen: device.MainScreen(), Displays: device.Displays(), View: &l.view}).NewSight(step), nil
}

// fireWatch – vừa thấy: chạy kịch bản hoặc báo.
func (a *App) fireWatch(s model.Schedule) {
	log.Printf("canh màn hình: đã thấy (%s, %s)", s.Watch.Kind, map[bool]string{true: "chạy", false: "báo"}[s.Watch.Run])
	if s.Watch.Run {
		a.fireSchedule(s)
		return
	}
	name := strings.TrimSuffix(filepath.Base(s.Path), filepath.Ext(s.Path))
	text := "👀 Đã thấy " + watchName(*s.Watch) + " – " + name
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := (toast.System{}).Show(ctx, "Ghosthand", text); err != nil {
			a.emit("schedule:error", ScheduleError{Path: s.Path, Error: text})
		}
	}()
	a.sendNotify(s, notify.Message{Text: text, Fields: map[string]any{"script": name, "path": s.Path, "state": "seen"}})
}

func watchName(w model.Watch) string {
	switch {
	case w.Kind == model.WatchNode:
		return "thứ cần canh"
	case w.Kind == model.WatchWindow && w.Text == "":
		return "cửa sổ của " + w.App
	case w.Kind == model.WatchWindow:
		return "cửa sổ “" + w.Text + "”"
	}
	return "chữ “" + w.Text + "”"
}

// watchReady – kiểm tra lúc lưu: node cần canh có thật và canh được.
func watchReady(s model.Schedule) error {
	if s.Watch == nil {
		return nil
	}
	sc, err := store.ReadScriptFile(s.Path)
	if err != nil {
		return err
	}
	_, err = s.Watch.Step(sc.Steps)
	return err
}
