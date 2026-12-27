package device

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// App treo: việc đó lỗi đúng hạn, việc ngay sau vẫn chạy được trên luồng mới, luồng cũ thoát khi app tỉnh lại.
func TestLaneAbandonsHungCall(t *testing.T) {
	var inits, resets atomic.Int32
	l := &lane{init: func() { inits.Add(1) }, reset: func() { resets.Add(1) }}
	if err := l.do(time.Second, func() {}); err != nil {
		t.Fatal(err)
	}
	wake, gone := make(chan struct{}), make(chan struct{})
	start := time.Now()
	if err := l.do(30*time.Millisecond, func() { <-wake; close(gone) }); !errors.Is(err, ErrAppHung) {
		t.Fatalf("app treo: %v", err)
	}
	ran := false
	if err := l.do(time.Second, func() { ran = true }); err != nil || !ran {
		t.Errorf("việc sau app treo: %v, chạy %v", err, ran)
	}
	if d := time.Since(start); d > 500*time.Millisecond {
		t.Errorf("mất %v", d)
	}
	if inits.Load() != 2 || resets.Load() != 1 {
		t.Errorf("dựng %d luồng, dọn %d lần", inits.Load(), resets.Load())
	}
	close(wake)
	select {
	case <-gone:
	case <-time.After(time.Second):
		t.Error("việc cũ không chạy nốt")
	}
}

func TestLaneOneAtATime(t *testing.T) {
	l := &lane{}
	var busy, bad atomic.Int32
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			_ = l.do(time.Second, func() {
				if busy.Add(1) > 1 {
					bad.Add(1)
				}
				time.Sleep(time.Millisecond)
				busy.Add(-1)
			})
		})
	}
	wg.Wait()
	if bad.Load() > 0 {
		t.Error("các việc chạy chồng nhau")
	}
}
