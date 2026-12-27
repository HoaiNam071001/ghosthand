package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"ghosthand/internal/device"
	"ghosthand/internal/doctor"
	"ghosthand/internal/engine"
	"ghosthand/internal/model"
	"ghosthand/internal/selfcheck"
)

// Tự thử nhìn – tìm – bấm (bước 76 C3): `ghosthand self-check` → POST /self-check. Cửa sổ chính hiện màn SelfCheckScreen
// (event "selfcheck:show"), engine chạy thẳng bằng thiết bị thật chứ không qua session: session sẽ thu cửa sổ về thanh mini.
// Chỉ dòng lệnh gọi được, không có tool MCP, nên lượt AI vẫn không bấm được vào cửa sổ Ghosthand.

var errSelfChecking = errors.New("đang tự thử rồi – chờ xong đã")

// selfChecking – lượt thử đang mở; giao diện báo lại qua SelfCheckReady / SelfCheckPressed.
type selfChecking struct {
	mu      sync.Mutex
	on      bool
	ready   chan struct{}
	pressed bool
}

// SelfCheckReady – màn thử đã vẽ xong nút.
func (a *App) SelfCheckReady() {
	a.selfTry.mu.Lock()
	defer a.selfTry.mu.Unlock()
	if a.selfTry.ready != nil {
		close(a.selfTry.ready)
		a.selfTry.ready = nil
	}
}

// SelfCheckPressed – nút trên màn thử nhận được cú bấm.
func (a *App) SelfCheckPressed() {
	a.selfTry.mu.Lock()
	defer a.selfTry.mu.Unlock()
	a.selfTry.pressed = true
}

func (a *App) selfCheck(ctx context.Context) ([]doctor.Check, error) {
	if a.sess.Running() != "" {
		return nil, errors.New("đang chạy kịch bản – dừng lại rồi thử")
	}
	a.mu.Lock()
	mode := a.mode
	a.mu.Unlock()
	if mode == ModeOverlay {
		return nil, errors.New("đang chọn vùng trên màn hình – đóng lại rồi thử")
	}
	a.selfTry.mu.Lock()
	if a.selfTry.on {
		a.selfTry.mu.Unlock()
		return nil, errSelfChecking
	}
	a.selfTry.on, a.selfTry.pressed = true, false
	a.selfTry.mu.Unlock()
	defer func() {
		a.selfTry.mu.Lock()
		a.selfTry.on = false
		a.selfTry.mu.Unlock()
	}()
	mx, my := device.Location()
	cs := selfcheck.Run(ctx, selfcheck.Stage{
		Show: a.showSelfCheck,
		Pressed: func() bool {
			a.selfTry.mu.Lock()
			defer a.selfTry.mu.Unlock()
			return a.selfTry.pressed
		},
		Play: func(ctx context.Context, sc model.Script, on func(model.StepResult)) error {
			return engine.New(device.RobotgoInput{}, sc, engine.Options{Screen: device.MainScreen(), Displays: device.Displays(), OnNode: on}).Run(ctx)
		},
		Close: func() {
			_ = device.RobotgoInput{}.Move(mx, my) // trả chuột về chỗ cũ
			a.closeSelfCheck(mode)
		},
	})
	logChecks(cs)
	return cs, nil
}

// showSelfCheck đưa cửa sổ chính lên trên mọi app, chờ màn thử vẽ xong, trả khung cửa sổ.
func (a *App) showSelfCheck(ctx context.Context, t selfcheck.Target) (model.Rect, error) {
	ready := make(chan struct{})
	a.selfTry.mu.Lock()
	a.selfTry.ready = ready
	a.selfTry.mu.Unlock()
	if err := a.SetWindowMode(ModeMain); err != nil {
		return model.Rect{}, err
	}
	a.showMain()
	runtime.WindowSetAlwaysOnTop(a.ctx, true)
	// app vừa mở thì trang chưa nghe event – phát lại tới khi màn thử trả lời
	again := time.NewTicker(300 * time.Millisecond)
	defer again.Stop()
	give := time.After(10 * time.Second)
	for {
		a.emit("selfcheck:show", t)
		select {
		case <-ready:
			time.Sleep(300 * time.Millisecond) // hiệu ứng hiện cửa sổ
			return ownWindow()
		case <-again.C:
		case <-give:
			return model.Rect{}, errors.New("cửa sổ mẫu không hiện sau 10 giây")
		case <-ctx.Done():
			return model.Rect{}, ctx.Err()
		}
	}
}

func (a *App) closeSelfCheck(mode string) {
	runtime.WindowSetAlwaysOnTop(a.ctx, false)
	_ = a.SetWindowMode(mode)
	a.emit("selfcheck:close", mode)
	a.mu.Lock()
	hide := a.background
	a.mu.Unlock()
	if hide {
		runtime.WindowHide(a.ctx)
	}
}

func ownWindow() (model.Rect, error) {
	wins, err := device.SystemWindows{}.List()
	if err != nil {
		return model.Rect{}, err
	}
	for _, w := range wins {
		if w.PID == os.Getpid() && !w.Minimized && w.Box.W > 200 && w.Box.H > 200 {
			return w.Box, nil
		}
	}
	return model.Rect{}, errors.New("không thấy cửa sổ của Ghosthand trên màn hình")
}

func (a *App) handleSelfCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	cs, err := a.selfCheck(r.Context())
	if err != nil {
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(cs)
}
