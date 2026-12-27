// Package voice – giữ phím để nói (bước 75 C3–C5, C7): thu → nhận chữ → cho xem lại → gửi. Micro, bộ nhận và nơi gửi đều đưa vào từ
// ngoài nên thử được không cần thiết bị. Câu đang nói dở không bao giờ gây thao tác.
package voice

import (
	"context"
	"errors"
	"sync"
	"time"

	"ghosthand/internal/audio"
	"ghosthand/internal/speech"
)

// Mic mở micro, đưa từng khúc âm cho on tới khi ctx xong (audio.Record).
type Mic func(ctx context.Context, on func(pcm []int16)) error

// Các chặng của một câu nói.
const (
	Idle   = ""
	Listen = "listen" // đang thu
	Think  = "think"  // đang đổi thành chữ
	Review = "review" // chữ hiện ra, chờ tự gửi hoặc chờ người dùng
	Failed = "fail"
)

// State – cho giao diện.
type State struct {
	Phase string  `json:"phase"`
	Level float64 `json:"level"` // 0..1, độ to đang nghe
	Text  string  `json:"text,omitempty"`
	Hold  bool    `json:"hold,omitempty"`  // không tự gửi: người dùng đang sửa, hoặc câu có việc hậu quả lớn
	Risk  string  `json:"risk,omitempty"`  // từ làm câu này phải chờ người dùng bấm gửi
	Hands bool    `json:"hands,omitempty"` // bắt đầu bằng từ gọi: tự kết thúc khi ngừng nói
	Error string  `json:"error,omitempty"`
}

const (
	minHold   = 300 * time.Millisecond
	maxHold   = 60 * time.Second
	sendAfter = 1500 * time.Millisecond
	tailTime  = 200 * time.Millisecond // thả phím hay sớm hơn chữ cuối một nhịp
	thinkMax  = 45 * time.Second
	quiet     = 0.004 // RMS dưới mức này là không có tiếng nói
	handsWait = 5 * time.Second
	handsEnd  = 1200 * time.Millisecond
)

var errSilent = errors.New("không nghe thấy tiếng nói – kiểm tra micro đang chọn")

// Talk – một câu nói tại một thời điểm.
type Talk struct {
	Mic   Mic
	STT   func() (speech.STT, error)
	Risky func(text string) (word string) // "" = tự gửi được
	Send  func(text string) error
	On    func(State) // gọi lần lượt đúng thứ tự; không được gọi ngược lại Talk

	out    sync.Mutex // giữ thứ tự On: vạch mức tiếng về muộn không được đè lên chặng sau
	mu     sync.Mutex
	st     State
	gen    int // tăng mỗi câu mới / huỷ: việc nền của câu cũ thấy số khác thì bỏ
	since  time.Time
	stop   context.CancelFunc
	timer  *time.Timer
	shown  bool
	pcm    []int16
	loud   float64
	spoken int // mẫu đã thu lúc nghe tiếng nói gần nhất (rảnh tay)
}

func (t *Talk) State() State {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.st
}

// set đổi trạng thái (đang giữ khoá) rồi nhả khoá và báo.
func (t *Talk) set(s State) {
	t.st = s
	t.out.Lock()
	defer t.out.Unlock()
	t.mu.Unlock()
	if t.On != nil {
		t.On(s)
	}
}

func (t *Talk) clear() {
	t.gen++
	if t.stop != nil {
		t.stop()
		t.stop = nil
	}
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
	t.pcm, t.loud, t.spoken, t.shown = nil, 0, 0, false
}

// Press – phím vừa xuống (người gọi bỏ các lần phím giữ tự lặp).
func (t *Talk) Press() { t.begin(false) }

// Hands – bắt đầu bằng từ gọi: ngừng nói thì tự kết thúc.
func (t *Talk) Hands() { t.begin(true) }

func (t *Talk) begin(hands bool) {
	t.mu.Lock()
	if t.stop != nil {
		t.mu.Unlock()
		return
	}
	t.clear()
	gen := t.gen
	ctx, cancel := context.WithCancel(context.Background())
	t.stop, t.since = cancel, time.Now()
	st := State{Phase: Listen, Hands: hands}
	t.timer = time.AfterFunc(maxHold, func() { t.end(gen) })
	go func() {
		if err := t.Mic(ctx, func(pcm []int16) { t.heard(gen, pcm) }); err != nil {
			t.fail(gen, err)
		}
	}()
	if hands {
		t.shown = true
		t.set(st)
		return
	}
	// chạm nhẹ một cái không phải nói: chờ qua ngưỡng mới hiện gì ra
	time.AfterFunc(minHold, func() {
		t.mu.Lock()
		if t.gen != gen || t.stop == nil {
			t.mu.Unlock()
			return
		}
		t.shown = true
		t.set(st)
	})
	t.mu.Unlock()
}

func (t *Talk) heard(gen int, pcm []int16) {
	rms := audio.RMS(pcm)
	t.mu.Lock()
	if t.gen != gen {
		t.mu.Unlock()
		return
	}
	t.pcm = append(t.pcm, pcm...)
	t.loud = max(t.loud, rms)
	if rms >= max(quiet, t.loud/8) {
		t.spoken = len(t.pcm)
	}
	st := t.st
	if !t.shown || st.Phase != Listen {
		t.mu.Unlock()
		return
	}
	still := time.Duration(len(t.pcm)-t.spoken) * time.Second / audio.Rate
	st.Level = audio.Meter(rms)
	any := t.loud >= quiet
	t.set(st)
	if st.Hands && (any && still >= handsEnd || !any && still >= handsWait) {
		go t.end(gen)
	}
}

// Release – phím vừa thả.
func (t *Talk) Release() {
	t.mu.Lock()
	if t.stop == nil || t.st.Hands {
		t.mu.Unlock()
		return
	}
	gen := t.gen
	if time.Since(t.since) < minHold {
		t.clear()
		t.set(State{})
		return
	}
	time.AfterFunc(tailTime, func() { t.end(gen) })
	t.mu.Unlock()
}

// end ngừng thu và đổi thành chữ.
func (t *Talk) end(gen int) {
	t.mu.Lock()
	if t.gen != gen || t.stop == nil {
		t.mu.Unlock()
		return
	}
	pcm, loud, hands := t.pcm, t.loud, t.st.Hands
	t.clear()
	gen = t.gen
	if loud < quiet {
		if hands { // gọi nhầm rồi im
			t.set(State{})
			return
		}
		t.set(State{Phase: Failed, Error: errSilent.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), thinkMax)
	t.set(State{Phase: Think})
	go func() {
		defer cancel()
		text, err := t.read(ctx, pcm)
		if err != nil {
			t.fail(gen, err)
			return
		}
		t.review(gen, text)
	}()
}

func (t *Talk) read(ctx context.Context, pcm []int16) (string, error) {
	s, err := t.STT()
	if err != nil {
		return "", err
	}
	text, err := s.Transcribe(ctx, pcm)
	if err == nil && text == "" {
		err = errors.New("không nghe ra lời nào – nói lại gần micro hơn")
	}
	return text, err
}

func (t *Talk) fail(gen int, err error) {
	t.mu.Lock()
	if t.gen != gen {
		t.mu.Unlock()
		return
	}
	t.clear()
	t.set(State{Phase: Failed, Error: err.Error()})
}

func (t *Talk) review(gen int, text string) {
	t.mu.Lock()
	if t.gen != gen {
		t.mu.Unlock()
		return
	}
	st := State{Phase: Review, Text: text}
	if t.Risky != nil {
		st.Risk = t.Risky(text)
	}
	if st.Hold = st.Risk != ""; !st.Hold {
		t.timer = time.AfterFunc(sendAfter, func() { t.deliver(gen, text) })
	}
	t.set(st)
}

// Hold – người dùng đụng vào ô chữ: thôi tự gửi.
func (t *Talk) Hold() {
	t.mu.Lock()
	if t.st.Phase != Review || t.st.Hold {
		t.mu.Unlock()
		return
	}
	if t.timer != nil {
		t.timer.Stop()
	}
	t.gen++ // hẹn giờ có thể vừa nổ
	st := t.st
	st.Hold = true
	t.set(st)
}

// SendNow gửi câu người dùng đã xem (có thể đã sửa).
func (t *Talk) SendNow(text string) {
	t.mu.Lock()
	if t.st.Phase != Review {
		t.mu.Unlock()
		return
	}
	t.clear()
	gen := t.gen
	t.mu.Unlock()
	t.deliver(gen, text)
}

func (t *Talk) deliver(gen int, text string) {
	t.mu.Lock()
	if t.gen != gen {
		t.mu.Unlock()
		return
	}
	t.clear()
	t.mu.Unlock()
	err := t.Send(text)
	t.mu.Lock()
	if err != nil { // giữ câu lại để sửa hoặc gửi lại
		t.set(State{Phase: Review, Text: text, Hold: true, Error: err.Error()})
		return
	}
	t.set(State{})
}

// Cancel bỏ câu đang nói / đang chờ gửi.
func (t *Talk) Cancel() {
	t.mu.Lock()
	t.clear()
	t.set(State{})
}
