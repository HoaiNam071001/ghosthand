package screenrec

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// GHOSTHAND_REAL=1: quay thật ~5 giây vào GHOSTHAND_OUT: 1,5 s thường, 1 s đen, 1 s thường, nghỉ, 1 s nữa.
func TestRealRecord(t *testing.T) {
	if os.Getenv("GHOSTHAND_REAL") != "1" {
		t.Skip("đặt GHOSTHAND_REAL=1 để quay thật")
	}
	dir := os.Getenv("GHOSTHAND_OUT")
	if dir == "" {
		dir = t.TempDir()
	}
	path := filepath.Join(dir, "real.mp4")
	_ = os.Remove(path)
	s, err := openStream(path, 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	t0 := time.Now()
	must(s.Start(10, 10, nil))
	t.Logf("bật máy quay mất %v", time.Since(t0))
	time.Sleep(1500 * time.Millisecond)
	s.Blank(true)
	time.Sleep(time.Second)
	s.Blank(false)
	time.Sleep(time.Second)
	must(s.Err())
	s.Pause()
	time.Sleep(500 * time.Millisecond)
	must(s.Start(10, 10, nil))
	time.Sleep(time.Second)
	n, err := s.Close()
	must(err)
	info, err := os.Stat(path)
	must(err)
	t.Logf("%d khung, %d KB", n, info.Size()>>10)
}
