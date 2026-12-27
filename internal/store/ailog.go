package store

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"ghosthand/internal/model"
	"ghosthand/internal/vision"
)

// Dòng thời gian của AI (76 C6): mọi lượt AI, kể cả thử từng node không vào Lịch sử chạy, mỗi mốc một dòng JSON ở
// ai-log/<ngày>.jsonl, ảnh nhỏ ở ai-log/<ngày>/. Giữ keepDays ngày. Ghi trên goroutine riêng: đĩa chậm không làm chậm lượt chạy;
// không kịp thì bỏ mốc và ghi một dòng gap nói mất bao nhiêu.

const (
	aiLogDir    = "ai-log"
	aiLogDays   = 7
	aiLogQueue  = 256
	aiLogImages = 400     // ảnh tối đa mỗi ngày (≈ 8 MB)
	aiLogSize   = 8 << 20 // quá cỡ này trong ngày thì thôi ghi
	clipShown   = 320     // bề ngang ảnh lưu
	dayFormat   = "2006-01-02"
)

// AILog – nơi ghi. Đóng gói mốc + ảnh; Clip trong mốc do đây điền tên file.
type AILog struct {
	dir  string
	in   chan aiLogItem
	mu   sync.Mutex // lost
	lost int

	// chỉ goroutine ghi dùng
	day    string
	seq    int
	images int
	size   int64
}

type aiLogItem struct {
	ev            model.RunEvent
	before, after image.Image
	do            func() // việc xen giữa các mốc (Flush, Clear)
}

// NewAILog mở nhật ký trong thư mục cấu hình base.
func NewAILog(base string) *AILog {
	l := newAILog(filepath.Join(base, aiLogDir), aiLogQueue)
	go l.serve()
	return l
}

func newAILog(dir string, queue int) *AILog {
	return &AILog{dir: dir, in: make(chan aiLogItem, queue)}
}

// Add xếp một mốc; ảnh có thể nil. Không bao giờ chờ.
func (l *AILog) Add(ev model.RunEvent, before, after image.Image) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.lost > 0 {
		select {
		case l.in <- aiLogItem{ev: model.RunEvent{At: ev.At, Kind: model.EvGap, RunID: ev.RunID, Lost: l.lost}}:
			l.lost = 0
		default:
			l.lost++
			return
		}
	}
	select {
	case l.in <- aiLogItem{ev: ev, before: before, after: after}:
	default:
		l.lost++
	}
}

// Flush chờ mọi mốc đã xếp được ghi (đọc lại, thoát app).
func (l *AILog) Flush() { _ = l.inOrder(func() error { return nil }) }

// inOrder chạy fn trên goroutine ghi, sau mọi mốc đã xếp.
func (l *AILog) inOrder(fn func() error) error {
	res := make(chan error, 1)
	t := time.After(2 * time.Second)
	select {
	case l.in <- aiLogItem{do: func() { res <- fn() }}:
	case <-t:
		return errors.New("nhật ký đang bận – thử lại sau")
	}
	select {
	case err := <-res:
		return err
	case <-t:
		return errors.New("nhật ký đang bận – thử lại sau")
	}
}

func (l *AILog) serve() {
	for it := range l.in {
		if it.do != nil {
			it.do()
			continue
		}
		if err := l.write(it); err != nil {
			log.Printf("dòng thời gian của AI: %v", err)
			l.mu.Lock()
			l.lost++
			l.mu.Unlock()
		}
	}
}

func (l *AILog) write(it aiLogItem) error {
	day := it.ev.At.Format(dayFormat)
	if day != l.day {
		if err := l.openDay(day); err != nil {
			return err
		}
	}
	if l.size > aiLogSize {
		return nil
	}
	ev := it.ev
	ev.Seq = l.seq + 1
	if ev.Clip != nil {
		c := *ev.Clip // bản của người gọi không đổi
		if c.Before = l.saveImage(it.before, ev.Seq, "a"); c.Before == "" {
			ev.Clip = nil
		} else {
			c.After = l.saveImage(it.after, ev.Seq, "b")
			ev.Clip = &c
		}
	}
	b, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(l.file(day), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	n, err := f.Write(append(b, '\n'))
	l.seq, l.size = ev.Seq, l.size+int64(n)
	return errors.Join(err, f.Close())
}

func (l *AILog) file(day string) string { return filepath.Join(l.dir, day+".jsonl") }

// openDay – sang ngày mới (hoặc vừa mở app): đếm tiếp số thứ tự, dọn ngày cũ.
func (l *AILog) openDay(day string) error {
	if err := os.MkdirAll(filepath.Join(l.dir, day), 0o700); err != nil {
		return err
	}
	evs, err := readAILog(l.file(day))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	l.day, l.seq, l.images, l.size = day, 0, 0, 0
	if len(evs) > 0 {
		l.seq = evs[len(evs)-1].Seq
	}
	if b, err := os.ReadFile(l.file(day)); err == nil {
		if l.size = int64(len(b)); l.size > 0 && b[len(b)-1] != '\n' { // app tắt giữa lúc ghi: đóng dòng dở lại
			if err := os.WriteFile(l.file(day), append(b, '\n'), 0o600); err != nil {
				return err
			}
		}
	}
	if shots, err := os.ReadDir(filepath.Join(l.dir, day)); err == nil {
		l.images = len(shots)
	}
	old := slices.DeleteFunc(l.Days(), func(d string) bool { return d == day })
	for _, d := range old[min(len(old), aiLogDays-1):] {
		_ = l.remove(d)
	}
	return nil
}

func (l *AILog) saveImage(img image.Image, seq int, side string) string {
	if img == nil || l.images >= aiLogImages {
		return ""
	}
	name := fmt.Sprintf("%05d-%s.jpg", seq, side)
	f, err := os.OpenFile(filepath.Join(l.dir, l.day, name), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return ""
	}
	if err := errors.Join(jpeg.Encode(f, vision.Shrink(img, clipShown), &jpeg.Options{Quality: 75}), f.Close()); err != nil {
		os.Remove(f.Name())
		return ""
	}
	l.images++
	return name
}

// Days – các ngày có nhật ký, mới nhất trước.
func (l *AILog) Days() []string {
	files, _ := filepath.Glob(filepath.Join(l.dir, "*.jsonl"))
	out := []string{}
	for _, f := range files {
		if d := strings.TrimSuffix(filepath.Base(f), ".jsonl"); validDay(d) {
			out = append(out, d)
		}
	}
	slices.Sort(out)
	slices.Reverse(out)
	return out
}

// Events – các mốc của một ngày, cũ trước.
func (l *AILog) Events(day string) ([]model.RunEvent, error) {
	if !validDay(day) {
		return nil, errors.New("ngày không hợp lệ")
	}
	l.Flush()
	evs, err := readAILog(l.file(day))
	if errors.Is(err, fs.ErrNotExist) {
		return []model.RunEvent{}, nil
	}
	return evs, err
}

// Image – ảnh nhỏ dạng data URL.
func (l *AILog) Image(day, name string) (string, error) {
	if !validDay(day) {
		return "", errors.New("ngày không hợp lệ")
	}
	if err := safeName(name); err != nil {
		return "", err
	}
	b, err := os.ReadFile(filepath.Join(l.dir, day, name))
	if err != nil {
		return "", fmt.Errorf("không đọc được ảnh: %w", err)
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b), nil
}

// Clear xoá mọi ngày. Lượt AI đang chạy ghi tiếp vào nhật ký mới.
func (l *AILog) Clear() error {
	return l.inOrder(func() error {
		l.day = "" // mốc kế tiếp mở lại thư mục
		var errs []error
		for _, d := range l.Days() {
			errs = append(errs, l.remove(d))
		}
		return errors.Join(errs...)
	})
}

func (l *AILog) remove(day string) error {
	return errors.Join(os.RemoveAll(filepath.Join(l.dir, day)), os.Remove(l.file(day)))
}

func validDay(d string) bool {
	_, err := time.Parse(dayFormat, d)
	return err == nil
}

// readAILog bỏ qua dòng hỏng (app tắt đột ngột giữa lúc ghi).
func readAILog(path string) ([]model.RunEvent, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := []model.RunEvent{}
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var ev model.RunEvent
		if json.Unmarshal(sc.Bytes(), &ev) == nil {
			out = append(out, ev)
		}
	}
	return out, sc.Err()
}
