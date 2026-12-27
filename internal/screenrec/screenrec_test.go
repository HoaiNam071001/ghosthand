package screenrec

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

type fakeStream struct {
	mu     *sync.Mutex
	log    *[]string
	path   string
	err    error // Err
	start  error
	frames int
}

func (f *fakeStream) add(s string) { *f.log = append(*f.log, s) }
func (f *fakeStream) lock() func() { f.mu.Lock(); return f.mu.Unlock }
func (f *fakeStream) Start(_, _ int, hide []int) error {
	defer f.lock()()
	if f.start != nil {
		return f.start
	}
	f.add(fmt.Sprintf("start%v", hide))
	return nil
}
func (f *fakeStream) Blank(on bool) {
	defer f.lock()()
	if s := fmt.Sprintf("đen %v", on); len(*f.log) == 0 || (*f.log)[len(*f.log)-1] != s {
		f.add(s)
	}
}
func (f *fakeStream) Pause()     { defer f.lock()(); f.add("nghỉ") }
func (f *fakeStream) Err() error { defer f.lock()(); return f.err }
func (f *fakeStream) Close() (int, error) {
	defer f.lock()()
	f.add("chốt")
	return f.frames, nil
}

type rig struct {
	*Recorder
	mu     sync.Mutex
	log    []string
	st     *fakeStream
	secret bool
	hide   []int
	hidErr error
	free   uint64
	opened int
	seen   []bool
}

func newRig(t *testing.T) *rig {
	g := &rig{Recorder: New(t.TempDir()), free: 100 << 30}
	g.Secret = func() bool { defer g.lock()(); return g.secret }
	g.Hidden = func() ([]int, error) { defer g.lock()(); return g.hide, g.hidErr }
	g.At = func() (int, int) { return 5, 5 }
	g.Free = func(string) (uint64, error) { defer g.lock()(); return g.free, nil }
	g.On = func(on bool) { defer g.lock()(); g.seen = append(g.seen, on) }
	g.open = func(path string, _, _ int) (stream, error) {
		defer g.lock()()
		g.opened++
		g.st = &fakeStream{mu: &g.mu, log: &g.log, path: path, frames: 3}
		return g.st, os.WriteFile(path, []byte("x"), 0o600)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { g.Serve(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return g
}

func (g *rig) lock() func() { g.mu.Lock(); return g.mu.Unlock }

// set đổi tình hình rồi để máy quay chạy d.
func (g *rig) set(d time.Duration, f func()) {
	g.mu.Lock()
	f()
	g.mu.Unlock()
	time.Sleep(d)
	synctest.Wait()
}

func (g *rig) run(on bool, d time.Duration) {
	g.Run(on)
	time.Sleep(d)
	synctest.Wait()
}

func (g *rig) count(s string) (n int) {
	for _, l := range g.log {
		if l == s {
			n++
		}
	}
	return
}

func TestOneTaskOneFile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newRig(t)
		g.run(true, 3*time.Second)
		g.run(false, 20*time.Second) // AI nghĩ
		g.run(true, 2*time.Second)
		if len(Videos(g.Dir)) != 0 {
			t.Fatal("chưa xong việc đã có file")
		}
		g.run(false, 3*time.Minute)
		if g.opened != 1 || g.count("start[]") != 2 || g.count("nghỉ") != 2 || g.count("chốt") != 1 {
			t.Fatalf("mở %d file, %v", g.opened, g.log)
		}
		if vs := Videos(g.Dir); len(vs) != 1 {
			t.Fatalf("video: %v", vs)
		}
		if !slices.Equal(g.seen, []bool{true, false, true, false}) {
			t.Fatalf("nhãn đang quay: %v", g.seen)
		}
		if left, _ := filepath.Glob(filepath.Join(g.Dir, "*"+partExt)); len(left) > 0 {
			t.Fatal("còn file dở")
		}
	})
}

func TestBlackOnPassword(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newRig(t)
		g.run(true, time.Second)
		g.set(time.Second, func() { g.secret = true })
		if last := g.log[len(g.log)-1]; last != "đen true" {
			t.Fatalf("đang ở ô mật khẩu mà %v", g.log)
		}
		g.set(time.Second, func() { g.secret = false })
		if last := g.log[len(g.log)-1]; last != "đen false" {
			t.Fatalf("rời ô rồi mà %v", g.log)
		}
	})
}

func TestStartsBlackWhenAlreadyInPassword(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newRig(t)
		g.set(0, func() { g.secret = true })
		g.run(true, time.Second)
		if !slices.Equal(g.log, []string{"đen true", "start[]", "đen true"}) {
			t.Fatalf("%v", g.log)
		}
	})
}

func TestHiddenApp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newRig(t)
		g.set(0, func() { g.hide = []int{7} })
		g.run(true, time.Second)
		if g.log[0] != "start[7]" {
			t.Fatalf("%v", g.log)
		}
		g.set(time.Second, func() { g.log, g.hide, g.st.start = nil, []int{7, 9}, errNotListed }) // app vừa mở, hệ chưa liệt kê
		if !slices.Equal(g.log, []string{"đen true"}) {
			t.Fatalf("chưa giấu được mà %v", g.log)
		}
		g.set(pollEach, func() { g.st.start = nil })
		if !slices.Equal(g.log, []string{"đen true", "start[7 9]", "đen false"}) {
			t.Fatalf("%v", g.log)
		}
		g.set(pollEach, func() { g.hidErr = errors.New("hỏng") }) // không biết cửa sổ nào phải giấu
		if last := g.log[len(g.log)-1]; last != "đen true" {
			t.Fatalf("%v", g.log)
		}
	})
}

func TestBrokenStreamStaysOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newRig(t)
		g.run(true, time.Second)
		g.set(time.Second, func() { g.st.err = errors.New("người dùng bấm dừng ở menu hệ") })
		g.run(false, 5*time.Second)
		g.run(true, 5*time.Second)
		if g.opened != 1 || len(Videos(g.Dir)) != 1 {
			t.Fatalf("mở lại %d lần, %d video", g.opened, len(Videos(g.Dir)))
		}
		g.run(false, idleClose+time.Second)
		g.run(true, time.Second)
		if g.opened != 2 {
			t.Fatal("việc sau phải quay lại")
		}
	})
}

func TestLowDisk(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newRig(t)
		g.set(0, func() { g.free = lowDisk - 1 })
		g.run(true, time.Second)
		if g.opened != 0 {
			t.Fatal("ổ đầy vẫn quay")
		}
		g.set(0, func() { g.free = 100 << 30 })
		g.run(false, idleClose+time.Second)
		g.run(true, time.Second)
		g.set(diskEach+time.Second, func() { g.free = 0 })
		if g.opened != 1 || g.count("chốt") != 1 {
			t.Fatalf("mở %d, %v", g.opened, g.log)
		}
	})
}

func TestFinishNow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newRig(t)
		g.run(true, time.Second)
		g.Finish(time.Second)
		if len(Videos(g.Dir)) != 1 {
			t.Fatal("chưa chốt")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if g.opened != 1 {
			t.Fatal("tắt rồi vẫn quay")
		}
	})
}

func TestPrune(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local)
	put := func(at time.Time, size int64) {
		p := filepath.Join(dir, at.Format(stamp)+ext)
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(p, size); err != nil { // file thưa, không tốn đĩa
			t.Fatal(err)
		}
	}
	put(now.Add(-8*24*time.Hour), 1)
	put(now.Add(-3*time.Hour), 1<<30)
	put(now.Add(-2*time.Hour), 1<<30)
	put(now.Add(-1*time.Hour), 600<<20)
	_ = os.WriteFile(filepath.Join(dir, "ghi-chú.mp4"), nil, 0o600) // không phải của app
	prune(dir, now, 100<<20)
	var got []string
	for _, v := range Videos(dir) {
		got = append(got, v.At.Format("15"))
	}
	if strings.Join(got, " ") != "11 10" {
		t.Fatalf("còn %v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "ghi-chú.mp4")); err != nil {
		t.Fatal("xoá nhầm file lạ")
	}
}

func TestPathRejectsOddNames(t *testing.T) {
	for _, n := range []string{"../settings.json", "a.mp4", "2026-12-27-120000.part.mp4", ""} {
		if _, err := Path(t.TempDir(), n); err == nil {
			t.Errorf("%q phải bị từ chối", n)
		}
	}
}
