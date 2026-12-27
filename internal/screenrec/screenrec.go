// Package screenrec quay lại màn hình trong lúc AI chạy (76 C7): tắt sẵn, chỉ macOS. Các lượt liền nhau của một việc nằm chung một
// file; giữa hai lượt thì ngừng lấy hình. Ô mật khẩu → màu đen, app người dùng ẩn với AI → không có trong hình.
package screenrec

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const (
	maxWidth = 1280
	fps      = 10
	// holdBack – khung hình chờ chừng này rồi mới vào file; phải dài hơn pollEach cộng một lần dò (~ vài chục ms).
	holdBack = 450 * time.Millisecond
	pollEach = 200 * time.Millisecond
	// linger – quay thêm sau khi lượt xong, đủ để khung cuối qua được holdBack.
	linger    = 600 * time.Millisecond
	idleClose = 2 * time.Minute // không có lượt nào nữa thì chốt file
	diskEach  = 10 * time.Second
	lowDisk   = 1 << 30
	maxOne    = 500 << 20 // một file dài hơn thì chốt, lượt sau mở file mới
)

var (
	errLowDisk = errors.New("ổ đĩa sắp đầy")
	// errNotListed – app phải giấu vừa mở, hệ chưa liệt kê nên chưa loại khỏi hình được; thử lại sau.
	errNotListed = errors.New("chưa giấu được app vừa mở")
)

type stream interface {
	Start(x, y int, hide []int) error // bắt đầu, quay tiếp sau Pause, hoặc đổi danh sách app phải giấu
	Blank(on bool)
	Pause()
	Err() error
	Close() (frames int, err error)
}

// Recorder – máy quay của app. Điền trường rồi gọi Serve trên một goroutine.
type Recorder struct {
	Dir    string
	Secret func() bool                  // đang đứng ở ô mật khẩu
	Hidden func() ([]int, error)        // tiến trình đang có cửa sổ mà AI không được nhìn; lỗi = không biết → đen
	At     func() (x, y int)            // điểm nằm trên màn cần quay
	Free   func(string) (uint64, error) // chỗ trống của ổ đĩa
	On     func(recording bool)

	open func(path string, x, y int) (stream, error)
	cmds chan cmd

	st       stream
	part     string
	live     bool // đang lấy hình
	want     bool // có lượt đang chạy
	restAt   time.Time
	closeAt  time.Time
	diskAt   time.Time
	hide     []int
	finished bool // đã hỏng, hết chỗ hoặc người dùng bấm ngừng ở menu của hệ: không quay lại trong việc này
}

type cmd struct {
	run  bool
	stop chan struct{} // chốt file ngay, đóng kênh khi xong
}

// New – máy quay thật ghi vào dir.
func New(dir string) *Recorder {
	return &Recorder{Dir: dir, open: openStream, cmds: make(chan cmd, 16)}
}

// Run – AI bắt đầu (true) hay ngừng (false) thao tác. Không chờ.
func (r *Recorder) Run(on bool) {
	select {
	case r.cmds <- cmd{run: on}:
	default: // đang kẹt ở hệ điều hành; lần đổi sau báo lại
	}
}

// Finish chốt file đang quay, chờ tối đa wait.
func (r *Recorder) Finish(wait time.Duration) {
	done := make(chan struct{})
	t := time.After(wait)
	select {
	case r.cmds <- cmd{stop: done}:
	case <-t:
		return
	}
	select {
	case <-done:
	case <-t:
	}
}

// Serve chạy tới khi ctx xong. Thoát app thì gọi Finish trước.
func (r *Recorder) Serve(ctx context.Context) {
	dropParts(r.Dir)
	prune(r.Dir, time.Now(), 0)
	tick := time.NewTicker(pollEach)
	defer tick.Stop()
	for {
		var beat <-chan time.Time // không có gì để canh thì không thức dậy
		if r.st != nil || r.want {
			beat = tick.C
		}
		select {
		case <-ctx.Done():
			r.finish()
			return
		case c := <-r.cmds:
			if c.stop != nil {
				r.finish()
				r.want, r.finished = false, false
				close(c.stop)
				continue
			}
			r.set(c.run)
			r.step(time.Now())
		case <-beat:
			r.step(time.Now())
		}
	}
}

func (r *Recorder) set(run bool) {
	if run == r.want {
		return
	}
	r.want = run
	now := time.Now()
	if !run {
		r.restAt, r.closeAt = now.Add(linger), now.Add(idleClose)
	} else if now.After(r.closeAt) { // việc mới
		r.finished = false
	}
}

func (r *Recorder) step(now time.Time) {
	switch {
	case r.want && r.finished, !r.want && r.st == nil:
		return
	case r.st == nil:
		if err := r.begin(now); err != nil {
			r.fail(err)
			return
		}
	}
	if err := r.st.Err(); err != nil {
		r.fail(err)
		return
	}
	switch {
	case !r.want && now.After(r.closeAt):
		r.finish()
		return
	case !r.want && now.After(r.restAt):
		if r.live {
			r.guard() // nhịp cuối: khung sắp vào file cũng phải qua một lần dò
			r.rest()
		}
		return
	}
	if !r.guard() {
		return
	}
	if now.After(r.diskAt) {
		r.diskAt = now.Add(diskEach)
		r.checkSize(now)
	}
}

func (r *Recorder) begin(now time.Time) error {
	if err := os.MkdirAll(r.Dir, 0o700); err != nil {
		return err
	}
	prune(r.Dir, now, 0)
	if free, err := r.Free(r.Dir); err == nil && free < lowDisk {
		return errLowDisk
	}
	r.part = filepath.Join(r.Dir, now.Format(stamp)+partExt)
	x, y := r.At()
	st, err := r.open(r.part, x, y)
	if err != nil {
		return err
	}
	r.st, r.diskAt = st, now.Add(diskEach)
	return nil
}

// guard dò ô mật khẩu và app bị giấu, bật / đổi / tô đen theo đó. false = máy quay vừa hỏng.
func (r *Recorder) guard() bool {
	hide, err := r.Hidden()
	secret := err != nil || r.Secret()
	fresh := err == nil && slices.ContainsFunc(hide, func(p int) bool { return !slices.Contains(r.hide, p) })
	if secret || fresh && r.live {
		r.st.Blank(true)
	}
	if err == nil && (fresh || !r.live) {
		x, y := r.At()
		if e := r.st.Start(x, y, hide); e != nil {
			if !errors.Is(e, errNotListed) {
				r.fail(e)
				return false
			}
			return true // vẫn đen (hoặc chưa quay), nhịp sau thử lại
		}
		r.hide = hide
		if !r.live {
			r.live = true
			r.On(true)
		}
	}
	if !secret {
		r.st.Blank(false)
	}
	return true
}

func (r *Recorder) rest() {
	r.st.Pause()
	r.live, r.hide = false, nil
	r.On(false)
}

// checkSize – giữ trần dung lượng; file dài quá thì chốt, nhịp sau tự mở file mới.
func (r *Recorder) checkSize(now time.Time) {
	var size int64
	if info, err := os.Stat(r.part); err == nil {
		size = info.Size()
	}
	prune(r.Dir, now, size)
	if free, err := r.Free(r.Dir); err == nil && free < lowDisk {
		r.fail(errLowDisk)
	} else if size > maxOne {
		r.finish()
	}
}

func (r *Recorder) fail(err error) {
	log.Printf("quay màn hình: %v", err) // lượt chạy không bị ảnh hưởng
	r.finish()
	r.finished = true
}

func (r *Recorder) finish() {
	if r.st == nil {
		return
	}
	n, err := r.st.Close()
	if r.live {
		r.On(false)
	}
	r.st, r.live, r.hide = nil, false, nil
	if err != nil || n == 0 {
		if err != nil {
			log.Printf("quay màn hình: %v", err)
		}
		_ = os.Remove(r.part)
		return
	}
	final := r.part[:len(r.part)-len(partExt)] + ext
	if err := os.Rename(r.part, final); err != nil {
		log.Printf("quay màn hình: %v", err)
	}
	_ = os.Chmod(final, 0o600)
}
