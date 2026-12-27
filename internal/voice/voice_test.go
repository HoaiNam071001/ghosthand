package voice

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"ghosthand/internal/audio"
	"ghosthand/internal/speech"
)

type fakeSTT struct {
	text string
	err  error
	n    int
	slow time.Duration
}

func (f *fakeSTT) Transcribe(ctx context.Context, pcm []int16) (string, error) {
	f.n++
	time.Sleep(f.slow)
	return f.text, f.err
}

func tone(d time.Duration, amp int16) []int16 {
	pcm := make([]int16, int(audio.Rate*d/time.Second))
	for i := range pcm {
		pcm[i] = amp
		if i%2 == 0 {
			pcm[i] = -amp
		}
	}
	return pcm
}

// mic giả: mỗi 50 ms một khúc, to theo amp(thời gian đã thu).
func fakeMic(open *int, amp func(at time.Duration) int16) Mic {
	return func(ctx context.Context, on func([]int16)) error {
		*open++
		defer func() { *open-- }()
		for at := time.Duration(0); ; at += 50 * time.Millisecond {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(50 * time.Millisecond):
				on(tone(50*time.Millisecond, amp(at)))
			}
		}
	}
}

func loud(time.Duration) int16 { return 6000 }

type rig struct {
	*Talk
	stt  *fakeSTT
	mu   sync.Mutex
	out  []string
	seen []string
	open int
}

// pass cho thời gian trôi rồi chờ mọi việc nền đứng yên.
func pass(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

func newRig(text string, amp func(time.Duration) int16) *rig {
	r := &rig{stt: &fakeSTT{text: text}}
	r.Talk = &Talk{Mic: fakeMic(&r.open, amp), STT: func() (speech.STT, error) { return r.stt, nil },
		Risky: func(s string) string {
			if strings.Contains(s, "xoá") {
				return "xoá"
			}
			return ""
		},
		Send: func(s string) error { r.mu.Lock(); defer r.mu.Unlock(); r.out = append(r.out, s); return nil },
		On: func(s State) {
			if n := len(r.seen); n == 0 || r.seen[n-1] != s.Phase {
				r.seen = append(r.seen, s.Phase)
			}
		}}
	return r
}

func (r *rig) sent() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.out
}

func (r *rig) hold(d time.Duration) {
	r.Press()
	pass(d)
	r.Release()
}

func TestTalkSendsOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig("mở mail", loud)
		r.hold(900 * time.Millisecond)
		pass(300 * time.Millisecond)
		if r.open != 0 {
			t.Error("thả phím mà micro còn mở")
		}
		if s := r.State(); s.Phase != Review || s.Text != "mở mail" || len(r.sent()) != 0 {
			t.Fatalf("%+v %v", s, r.sent())
		}
		pass(3 * time.Second)
		if len(r.sent()) != 1 || r.sent()[0] != "mở mail" || r.State().Phase != Idle {
			t.Fatalf("%v %+v", r.sent(), r.State())
		}
		if got := strings.Join(r.seen, ","); got != "listen,think,review," {
			t.Errorf("các chặng: %s", got)
		}
	})
}

func TestTalkTapAndNoise(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig("gì đó", loud)
		r.hold(200 * time.Millisecond)
		pass(5 * time.Second)
		if r.stt.n != 0 || len(r.sent()) != 0 || r.open != 0 || strings.Join(r.seen, "") != "" {
			t.Errorf("chạm nhẹ mà vẫn làm: %v %v", r.seen, r.sent())
		}
		r = newRig("gì đó", func(time.Duration) int16 { return 20 })
		r.hold(time.Second)
		pass(5 * time.Second)
		if r.stt.n != 0 || r.State().Phase != Failed {
			t.Errorf("im lặng: gọi bộ nhận %d lần, %+v", r.stt.n, r.State())
		}
		r = newRig("", loud) // có tiếng nhưng không ra lời
		r.hold(time.Second)
		pass(5 * time.Second)
		if len(r.sent()) != 0 || r.State().Phase != Failed {
			t.Errorf("%+v", r.State())
		}
	})
}

func TestTalkRiskyWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig("xoá hết ảnh", loud)
		r.hold(time.Second)
		pass(time.Minute)
		if s := r.State(); len(r.sent()) != 0 || !s.Hold || s.Risk != "xoá" {
			t.Fatalf("%v %+v", r.sent(), s)
		}
		r.SendNow("xoá ảnh mờ")
		synctest.Wait()
		if len(r.sent()) != 1 || r.sent()[0] != "xoá ảnh mờ" {
			t.Error(r.sent())
		}
	})
}

func TestTalkTouchCancelRefuse(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig("mở mail", loud)
		r.hold(time.Second)
		pass(time.Second)
		r.Hold()
		pass(time.Minute)
		if len(r.sent()) != 0 || !r.State().Hold {
			t.Fatal("đụng vào ô chữ mà vẫn tự gửi")
		}
		r.Cancel()
		r.SendNow("muộn")
		if len(r.sent()) != 0 || r.State().Phase != Idle {
			t.Fatal("đã bỏ mà vẫn gửi được")
		}
		// huỷ lúc bộ nhận còn đang làm: chữ về muộn bị bỏ
		r.stt.slow = 5 * time.Second
		r.hold(time.Second)
		pass(time.Second)
		r.Cancel()
		pass(time.Minute)
		if len(r.sent()) != 0 || r.State().Phase != Idle {
			t.Fatal("chữ của câu đã bỏ vẫn hiện")
		}
		// nơi nhận từ chối: giữ câu lại
		r.stt.slow = 0
		r.Send = func(string) error { return errors.New("AI đang Tắt") }
		r.hold(time.Second)
		pass(10 * time.Second)
		if s := r.State(); s.Phase != Review || s.Text != "mở mail" || s.Error == "" || !s.Hold {
			t.Errorf("%+v", s)
		}
	})
}

func TestTalkLimits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig("dài", loud)
		r.Press()
		pass(70 * time.Second)
		if r.open != 0 || len(r.sent()) != 1 {
			t.Errorf("quá 60 giây: micro %d, gửi %v", r.open, r.sent())
		}
		r.Release()
		r = newRig("", loud)
		r.Mic = func(context.Context, func([]int16)) error { return audio.ErrNoMic }
		r.hold(time.Second)
		if s := r.State(); s.Phase != Failed || s.Error != audio.ErrNoMic.Error() {
			t.Errorf("%+v", s)
		}
	})
}

func TestHandsFree(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig("mở lịch", func(at time.Duration) int16 {
			if at < 2*time.Second {
				return 6000
			}
			return 30
		})
		r.Hands()
		pass(10 * time.Second)
		if len(r.sent()) != 1 || r.open != 0 {
			t.Errorf("ngừng nói phải tự gửi: %v", r.sent())
		}
		r = newRig("x", func(time.Duration) int16 { return 30 })
		r.Hands()
		pass(10 * time.Second)
		if r.State().Phase != Idle || r.open != 0 || r.stt.n != 0 {
			t.Errorf("gọi rồi im: %+v", r.State())
		}
	})
}

func TestWatch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		open := 0
		stt := &fakeSTT{text: "dừng lại"}
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		ok, err := Watch(ctx, fakeMic(&open, loud), stt, speech.IsStop)
		synctest.Wait()
		if !ok || err != nil || stt.n != 1 || open != 0 {
			t.Errorf("%v %v %d", ok, err, stt.n)
		}
		stt = &fakeSTT{text: "chuyện khác", slow: 700 * time.Millisecond}
		ctx, cancel2 := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel2()
		if ok, _ := Watch(ctx, fakeMic(&open, loud), stt, speech.IsStop); ok || stt.n < 5 {
			t.Errorf("%v %d", ok, stt.n)
		}
		stt = &fakeSTT{text: "dừng"}
		ctx, cancel3 := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel3()
		if ok, _ := Watch(ctx, fakeMic(&open, func(time.Duration) int16 { return 20 }), stt, speech.IsStop); ok || stt.n != 0 {
			t.Error("phòng im mà vẫn gọi bộ nhận")
		}
	})
}
