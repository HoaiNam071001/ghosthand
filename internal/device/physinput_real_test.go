package device

import (
	"context"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

// GHOSTHAND_REAL=1: cảm biến thật tạo được, dừng gọn, và thao tác của chính engine không bị tính là người chạm.
func TestRealPhysicalIgnoresEngine(t *testing.T) {
	if os.Getenv("GHOSTHAND_REAL") != "1" {
		t.Skip("đặt GHOSTHAND_REAL=1 để chạy với chuột thật")
	}
	ctx, cancel := context.WithCancel(context.Background())
	var seen atomic.Int32
	done := make(chan error, 1)
	go func() { done <- WatchPhysical(ctx, func(PhysEvent) { seen.Add(1) }) }()
	time.Sleep(300 * time.Millisecond)
	in := RobotgoInput{}
	x, y := in.Location()
	for i := range 5 {
		if err := in.Move(x+10*i, y); err != nil {
			t.Fatal(err)
		}
	}
	in.Move(x, y)
	in.KeyToggle("f18", true, nil)
	in.KeyToggle("f18", false, nil)
	time.Sleep(200 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("không dừng khi ctx xong")
	}
	if n := seen.Load(); n != 0 {
		t.Errorf("%d sự kiện của engine bị coi là vật lý", n)
	}
}
