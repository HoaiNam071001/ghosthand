package device

import (
	"errors"
	"runtime"
	"sync"
	"time"
)

// ErrAppHung – app đích không trả lời lúc đọc phần tử (đang treo hoặc quá bận).
var ErrAppHung = errors.New("app không trả lời – đang treo hoặc quá bận")

// lane chạy từng việc một trên một luồng hệ điều hành riêng. Việc quá hạn (app đích treo) thì bỏ luồng đang kẹt lại đó và dựng
// luồng mới cho việc sau – một app treo không chặn mọi lần đọc về sau.
type lane struct {
	mu    sync.Mutex
	calls chan func()
	init  func() // chạy một lần trên mỗi luồng mới
	reset func() // luồng cũ còn kẹt: bỏ các đối tượng nó đang giữ, việc sau dựng lại
}

// do chờ tới lượt rồi chạy fn, tối đa limit. Lỗi (ErrAppHung) thì fn có thể còn đang chạy: nơi gọi không được đọc biến fn ghi.
func (l *lane) do(limit time.Duration, fn func()) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.calls == nil {
		l.calls = make(chan func())
		go l.serve(l.calls)
	}
	done := make(chan struct{})
	l.calls <- func() { defer close(done); fn() }
	t := time.NewTimer(limit)
	defer t.Stop()
	select {
	case <-done:
		return nil
	case <-t.C:
	}
	select { // vừa kịp xong đúng lúc hết hạn
	case <-done:
		return nil
	default:
	}
	close(l.calls) // luồng cũ thoát khi việc kẹt xong
	l.calls = nil
	if l.reset != nil {
		l.reset()
	}
	return ErrAppHung
}

func (l *lane) serve(calls <-chan func()) {
	runtime.LockOSThread() // không thả: apartment COM gắn với luồng, luồng kết thúc cùng goroutine
	if l.init != nil {
		l.init()
	}
	for f := range calls {
		f()
	}
}
