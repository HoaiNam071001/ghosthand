package screenrec

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	ext     = ".mp4"
	partExt = ".part.mp4" // đang quay; còn sót khi app tắt đột ngột (không mở xem được)
	keepFor = 7 * 24 * time.Hour
	maxAll  = 2 << 30
	stamp   = "2006-01-02-150405"
)

var fileName = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-\d{6}\.mp4$`)

// Video – một đoạn đã quay.
type Video struct {
	Name  string    `json:"name"`
	At    time.Time `json:"at"` // lúc bắt đầu
	Bytes int64     `json:"bytes"`
}

// Videos – mọi đoạn đã quay xong trong dir, mới nhất trước.
func Videos(dir string) []Video {
	out := []Video{}
	es, _ := os.ReadDir(dir)
	for _, e := range es {
		if !fileName.MatchString(e.Name()) {
			continue
		}
		at, err := time.ParseInLocation(stamp, strings.TrimSuffix(e.Name(), ext), time.Local)
		info, err2 := e.Info()
		if err != nil || err2 != nil {
			continue
		}
		out = append(out, Video{e.Name(), at, info.Size()})
	}
	slices.SortFunc(out, func(a, b Video) int { return b.At.Compare(a.At) })
	return out
}

// Path – đường dẫn thật của một đoạn; tên lấy từ giao diện nên chỉ nhận đúng dạng tên app đặt.
func Path(dir, name string) (string, error) {
	if !fileName.MatchString(name) {
		return "", errors.New("tên video không hợp lệ")
	}
	p := filepath.Join(dir, name)
	_, err := os.Stat(p)
	return p, err
}

// prune xoá đoạn quá 7 ngày, rồi xoá từ cũ nhất tới khi tổng (cộng thêm extra byte của đoạn đang quay) không quá trần.
func prune(dir string, now time.Time, extra int64) {
	sum := extra
	for _, v := range Videos(dir) {
		sum += v.Bytes
		if now.Sub(v.At) > keepFor || sum > maxAll {
			sum -= v.Bytes
			_ = os.Remove(filepath.Join(dir, v.Name))
		}
	}
}

// dropParts dọn đoạn quay dở của lần app tắt đột ngột.
func dropParts(dir string) {
	left, _ := filepath.Glob(filepath.Join(dir, "*"+partExt))
	for _, p := range left {
		_ = os.Remove(p)
	}
}

// Clear xoá mọi đoạn đã quay xong.
func Clear(dir string) error {
	var errs []error
	for _, v := range Videos(dir) {
		if err := os.Remove(filepath.Join(dir, v.Name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
