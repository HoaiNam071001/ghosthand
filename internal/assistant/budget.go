package assistant

import (
	"errors"
	"fmt"
	"math"

	"ghosthand/internal/ai"
)

// Budget – trần tiền (bước 74 C8). Kiểm trước mỗi lần hỏi model, nên vượt nhiều nhất là tiền của một lần.
type Budget struct {
	Task, Day float64                // USD; 0 = không đặt
	Today     float64                // đã dùng hôm nay trước việc này
	Record    func(ai.Usage) float64 // ghi sổ, trả tiền của lần này
	Warn      func(text string)      // báo một lần khi tới 80 %
	used      float64
	warned    bool
}

// Spend dùng cho Loop.Spend.
func (b *Budget) Spend(u ai.Usage) float64 {
	usd := b.Record(u)
	b.used += usd
	if share := b.share(); share >= 0.8 && share < 1 && !b.warned && b.Warn != nil {
		b.warned = true
		b.Warn(fmt.Sprintf("Đã dùng khoảng %.0f %% số tiền cho phép.", math.Floor(share*100)))
	}
	return usd
}

func (b *Budget) share() float64 {
	s := 0.0
	if b.Task > 0 {
		s = b.used / b.Task
	}
	if b.Day > 0 {
		s = max(s, (b.Today+b.used)/b.Day)
	}
	return s
}

// Allow dùng cho Loop.Allow.
func (b *Budget) Allow() error {
	switch {
	case b.Task > 0 && b.used >= b.Task:
		return fmt.Errorf("việc này đã dùng hết %.2f USD cho phép nên dừng – đổi trần ở Cài đặt → AI → Trợ lý", b.Task)
	case b.Day > 0 && b.Today+b.used >= b.Day:
		return errors.New("hôm nay đã dùng hết số tiền cho phép – đổi trần ở Cài đặt → AI → Trợ lý")
	}
	return nil
}
