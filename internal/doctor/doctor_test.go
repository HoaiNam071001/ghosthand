package doctor

import (
	"context"
	"errors"
	"image"
	"image/color"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"ghosthand/internal/mcphost"
	"ghosthand/internal/perm"
)

func TestRunHangingProbe(t *testing.T) {
	free := make(chan struct{})
	defer close(free)
	var at atomic.Int32
	screen := func(id string) Probe {
		return Probe{ID: id, Screen: true, Run: func(context.Context) Check {
			if at.Add(1) > 1 {
				t.Error("mục đụng màn hình phải chạy lần lượt")
			}
			time.Sleep(5 * time.Millisecond)
			at.Add(-1)
			return Check{State: OK}
		}}
	}
	start := time.Now()
	cs := run(context.Background(), []Probe{
		{ID: "treo", Run: func(context.Context) Check { <-free; return Check{State: OK} }},
		screen("a"), screen("b"),
		{ID: "vỡ", Run: func(context.Context) Check { panic("x") }},
		{ID: "ổn", Run: func(context.Context) Check { return Check{State: OK} }},
	}, 60*time.Millisecond)
	if d := time.Since(start); d > time.Second {
		t.Errorf("mục treo kéo cả lệnh: %v", d)
	}
	var got []string
	for _, c := range cs {
		got = append(got, c.ID+":"+string(c.State))
	}
	if want := []string{"treo:fail", "a:ok", "b:ok", "vỡ:fail", "ổn:ok"}; !slices.Equal(got, want) {
		t.Errorf("%v", got)
	}
	if !Failed(cs) || len(Problems(cs)) != 2 {
		t.Error("Failed / Problems")
	}
}

func TestCaptureStates(t *testing.T) {
	black := image.NewRGBA(image.Rect(0, 0, 200, 100))
	for i := 3; i < len(black.Pix); i += 4 {
		black.Pix[i] = 255
	}
	lit := image.NewRGBA(black.Rect)
	for x := range 200 {
		for y := range 6 { // chỉ thanh menu sáng
			lit.Set(x, y, color.White)
		}
	}
	for _, tc := range []struct {
		name    string
		granted bool
		img     image.Image
		err     error
		want    State
	}{{"chưa có quyền", false, nil, errors.New("không được gọi"), Skip}, {"đen", true, black, nil, Fail}, {"có hình", true, lit, nil, OK}, {"lỗi", true, nil, errors.New("x"), Fail}} {
		if got := Capture(tc.granted, func() (image.Image, error) { return tc.img, tc.err }).Run(context.Background()); got.State != tc.want {
			t.Errorf("%s: %+v", tc.name, got)
		}
	}
}

func TestOtherProbes(t *testing.T) {
	ctx := context.Background()
	noWin := errors.New("không cửa sổ")
	for _, tc := range []struct {
		name string
		p    Probe
		want State
	}{
		{"đọc đúng", OCR(func(image.Image) ([]string, error) { return []string{"Ghosthand  2468"}, nil }), OK},
		{"đọc sai", OCR(func(image.Image) ([]string, error) { return []string{"Gh0st"}, nil }), Warn},
		{"cây", Tree(true, func() (int, error) { return 5, nil }), OK},
		{"cây rỗng", Tree(true, func() (int, error) { return 0, nil }), Warn},
		{"không cửa sổ", Tree(true, func() (int, error) { return 0, noWin }, noWin), Skip},
		{"thiếu trợ năng", Tree(false, nil), Skip},
		{"đang tắt", Call("mcp", "", false, nil, ""), Skip},
		{"cổng hỏng", Call("api", "", true, func(context.Context) error { return errors.New("x") }, ""), Fail},
		{"app AI trỏ sai", Hosts(func() ([]mcphost.Info, error) { return []mcphost.Info{{Name: "Codex", State: mcphost.Missing}}, nil }), Fail},
		{"bản mới", Update(func(context.Context) (string, error) { return "9.0", nil }), Warn},
		{"mất mạng", Update(func(context.Context) (string, error) { return "", errors.New("x") }), Skip},
		{"ổ đĩa thư mục lạ", Disk("/không/có"), Skip},
	} {
		if got := tc.p.Run(ctx); got.State != tc.want {
			t.Errorf("%s: %+v", tc.name, got)
		}
	}
	if _, err := freeSpace(t.TempDir()); err != nil {
		t.Errorf("đọc chỗ trống: %v", err)
	}
	cs := PermChecks([]perm.Item{{ID: perm.Accessibility, State: perm.Denied, Hint: "bật ở đây"}, {ID: perm.Notifications, Manual: true}, {ID: perm.AutoChrome, State: perm.Unknown}})
	if len(cs) != 2 || cs[0].State != Fail || cs[0].Fix != "bật ở đây" || cs[1].State != Skip {
		t.Errorf("quyền: %+v", cs)
	}
}
