package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"ghosthand/internal/ai"
)

// AIPrice – USD cho 1 triệu token, người dùng tự nhập (giá các hãng đổi luôn, viết cứng là sai).
type AIPrice struct {
	In     float64 `json:"in,omitempty"`
	Cached float64 `json:"cached,omitempty"` // phần đọc lại từ cache; 0 = tính như In
	Out    float64 `json:"out,omitempty"`
}

// Known – đủ để tính tiền.
func (p AIPrice) Known() bool { return p.In > 0 && p.Out > 0 }

// Cost – tiền ước tính. Phần ghi cache tính như token thường nên có thể thấp hơn hoá đơn một chút.
func (p AIPrice) Cost(u ai.Usage) float64 {
	if !p.Known() {
		return 0
	}
	cached := p.Cached
	if cached == 0 {
		cached = p.In
	}
	return (float64(u.In-u.CachedIn)*p.In + float64(u.CachedIn)*cached + float64(u.Out)*p.Out) / 1e6
}

// AIUsage – trợ lý đã dùng trong một ngày.
type AIUsage struct {
	In       int     `json:"in"`
	CachedIn int     `json:"cachedIn"`
	Out      int     `json:"out"`
	USD      float64 `json:"usd"`
}

const (
	usageFile = "ai-usage.json"
	usageDays = 31
	dayLayout = "2006-01-02"
)

var usageMu sync.Mutex

func loadUsage() (map[string]AIUsage, string, error) {
	days := map[string]AIUsage{}
	dir, err := ConfigDir()
	if err != nil {
		return days, "", err
	}
	path := filepath.Join(dir, usageFile)
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &days) // file hỏng: đếm lại từ đầu
	}
	if days == nil {
		days = map[string]AIUsage{}
	}
	return days, path, nil
}

// AddAIUsage cộng một lần gọi vào hôm nay, trả tổng cả ngày.
func AddAIUsage(now time.Time, u ai.Usage, usd float64) (AIUsage, error) {
	usageMu.Lock()
	defer usageMu.Unlock()
	days, path, err := loadUsage()
	if err != nil {
		return AIUsage{}, err
	}
	key := now.Format(dayLayout)
	d := days[key]
	d.In, d.CachedIn, d.Out, d.USD = d.In+u.In, d.CachedIn+u.CachedIn, d.Out+u.Out, d.USD+usd
	days[key] = d
	oldest := now.AddDate(0, 0, -usageDays).Format(dayLayout)
	for k := range days {
		if k < oldest {
			delete(days, k)
		}
	}
	b, err := json.Marshal(days)
	if err != nil {
		return d, err
	}
	return d, WriteFileAtomic(path, b)
}

// AIUsageOn – tổng của ngày chứa now.
func AIUsageOn(now time.Time) AIUsage {
	usageMu.Lock()
	defer usageMu.Unlock()
	days, _, _ := loadUsage()
	return days[now.Format(dayLayout)]
}
