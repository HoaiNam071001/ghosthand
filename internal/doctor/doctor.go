// Package doctor – tự khám (bước 76 C1): gom mọi điều kiện để Ghosthand chạy được thành một danh sách có cách sửa. Dùng ở
// `ghosthand doctor`, Cài đặt → Quyền và tool MCP check_permissions. Không bật hộp thoại, không đụng chuột / phím.
package doctor

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// State – kết quả một mục.
type State string

const (
	OK   State = "ok"
	Warn State = "warn" // chạy được nhưng dễ vấp
	Fail State = "fail"
	Skip State = "skip" // không kiểm tra được lúc này (thiếu quyền, đang tắt…)
)

// Check – một dòng kết quả. Msg không chứa tên app / nội dung màn hình (AI cũng đọc danh sách này).
type Check struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State State  `json:"state"`
	Msg   string `json:"msg,omitempty"`
	Fix   string `json:"fix,omitempty"`
	Ms    int64  `json:"ms"`
}

// Probe – một mục cần khám. Screen: đụng tới màn hình / cây phần tử → chạy lần lượt (ScreenCaptureKit gọi song song dễ lỗi).
type Probe struct {
	ID, Name string
	Screen   bool
	Limit    time.Duration                   // 0 = probeLimit
	Run      func(ctx context.Context) Check // chỉ cần điền State, Msg, Fix
}

const probeLimit = 3 * time.Second

// Run khám mọi mục, trả theo thứ tự truyền vào. Mục treo thì báo hỏng sau 3 s và bỏ lại, không kéo cả lệnh.
func Run(ctx context.Context, probes []Probe) []Check { return run(ctx, probes, probeLimit) }

func run(ctx context.Context, probes []Probe, limit time.Duration) []Check {
	out := make([]Check, len(probes))
	var wg sync.WaitGroup
	var screen []int
	for i, p := range probes {
		if p.Screen {
			screen = append(screen, i)
			continue
		}
		wg.Go(func() { out[i] = one(ctx, p, limit) })
	}
	wg.Go(func() {
		for _, i := range screen {
			out[i] = one(ctx, probes[i], limit)
		}
	})
	wg.Wait()
	return out
}

func one(ctx context.Context, p Probe, limit time.Duration) Check {
	if p.Limit > 0 {
		limit = p.Limit
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	start := time.Now()
	done := make(chan Check, 1) // có đệm: mục treo xong muộn thì goroutine vẫn thoát được
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- Check{State: Fail, Msg: fmt.Sprintf("lỗi khi kiểm tra: %v", r)}
			}
		}()
		done <- p.Run(ctx)
	}()
	var c Check
	select {
	case c = <-done:
	case <-ctx.Done():
		c = Check{State: Fail, Msg: fmt.Sprintf("không trả lời sau %g giây", limit.Seconds()), Fix: "đóng app đang treo, hoặc mở lại Ghosthand rồi kiểm tra lại"}
	}
	c.ID, c.Name, c.Ms = p.ID, p.Name, time.Since(start).Milliseconds()
	return c
}

// Failed – có mục hỏng (mã thoát của `ghosthand doctor`).
func Failed(cs []Check) bool {
	for _, c := range cs {
		if c.State == Fail {
			return true
		}
	}
	return false
}

// Problems – chỉ mục hỏng / cảnh báo (check_permissions – giữ kết quả cho AI ngắn).
func Problems(cs []Check) []Check {
	out := []Check{}
	for _, c := range cs {
		if c.State == Fail || c.State == Warn {
			out = append(out, c)
		}
	}
	return out
}
