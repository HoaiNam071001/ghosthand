package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	"ghosthand/internal/assistant"
	"ghosthand/internal/audio"
	"ghosthand/internal/device"
	"ghosthand/internal/instant"
	"ghosthand/internal/perm"
	"ghosthand/internal/risk"
	"ghosthand/internal/session"
	"ghosthand/internal/speech"
	"ghosthand/internal/store"
	"ghosthand/internal/voice"
)

// Giọng nói (bước 75): nối phím giữ, micro, bộ nhận, trợ lý và giọng đọc. Máy trạng thái của một câu nói ở internal/voice.

type voiceBox struct {
	key   voiceKey
	talk  *voice.Talk
	ops   chan func() // nhấn / thả / huỷ từ luồng nghe phím: làm lần lượt đúng thứ tự mà không giữ luồng đó
	phase phaseBox

	mu       sync.Mutex
	st       voice.State
	next     string // câu nói thêm lúc trợ lý đang bận: làm ngay sau việc này
	wasBusy  bool
	hush     context.CancelFunc // đang đọc câu trả lời
	watching string             // "" | watchStop | watchWake
	watchEnd context.CancelFunc
}

func (b *voiceBox) do(f func()) {
	select {
	case b.ops <- f:
	default: // luồng làm đang kẹt; bỏ phím còn hơn treo mọi phím tắt
	}
}

type phaseBox struct{ v atomic.Value }

func (p *phaseBox) Load() string {
	s, _ := p.v.Load().(string)
	return s
}

const (
	watchStop = "stop"
	watchWake = "wake"
)

// VoiceState – event voice:event.
type VoiceState struct {
	voice.State
	Next     string `json:"next,omitempty"`     // câu đang xếp chờ
	Watching string `json:"watching,omitempty"` // micro đang mở suốt để nghe "dừng" / từ gọi
}

func (a *App) startVoice() {
	a.voice.talk = &voice.Talk{
		Mic: a.voiceMic, STT: voiceSTT, Send: a.voiceSend, On: a.onVoice,
		Risky: func(text string) string {
			if _, ok := instant.Match(text, savedScripts(), store.CurrentSettings().Assistant.Aliases); ok {
				return "" // người dùng tự đặt tên này, chạy ngay như gõ tay
			}
			_, word := risk.Sentence(text)
			return word
		},
	}
	a.voice.ops = make(chan func(), 32)
	go func() {
		for f := range a.voice.ops {
			f()
		}
	}()
	a.voice.key.set(store.CurrentSettings().Voice.Key)
	a.voiceWatch()
}

func (a *App) stopVoice() {
	if a.voice.talk == nil {
		return
	}
	a.voice.talk.Cancel()
	a.voice.mu.Lock()
	defer a.voice.mu.Unlock()
	a.voice.quiet()
	a.voice.unwatch()
}

func (b *voiceBox) quiet() {
	if b.hush != nil {
		b.hush()
		b.hush = nil
	}
}

func (b *voiceBox) unwatch() {
	if b.watchEnd != nil {
		b.watchEnd()
	}
	b.watchEnd, b.watching = nil, ""
}

// voicePress – phím nói vừa xuống.
func (a *App) voicePress() {
	a.mu.Lock()
	overlay := a.mode == ModeOverlay
	a.mu.Unlock()
	if overlay { // đang chọn vùng / điểm
		return
	}
	a.voice.mu.Lock()
	a.voice.quiet()
	a.voice.mu.Unlock()
	a.voice.talk.Press()
}

// voiceMic mở micro khi đã có quyền. Chưa hỏi bao giờ thì hỏi, và báo người dùng nói lại: lúc hộp hỏi đang hiện thì chỉ thu được im lặng.
func (a *App) voiceMic(ctx context.Context, on func([]int16)) error {
	switch st, note := (perm.System{}).Probe(perm.Microphone); st {
	case perm.Unknown:
		go perm.System{}.Request(perm.Microphone)
		return errors.New("macOS đang hỏi quyền micro – cho phép rồi giữ phím nói lại")
	case perm.Denied:
		if note == "" {
			note = "bật Ghosthand ở System Settings → Privacy & Security → Microphone"
		}
		return fmt.Errorf("%w – %s", audio.ErrDenied, note)
	}
	return audio.Record(ctx, on)
}

// onVoice – mỗi lần câu nói đổi trạng thái (voice.Talk.On: không gọi ngược lại Talk ở đây).
func (a *App) onVoice(st voice.State) {
	b := &a.voice
	b.mu.Lock()
	began := st.Phase == voice.Listen && b.st.Phase != voice.Listen
	changed := st.Phase != b.st.Phase
	b.st = st
	b.phase.v.Store(st.Phase)
	b.mu.Unlock()
	a.emitVoice()
	if began {
		go a.voiceStage()
	}
	if changed {
		go a.voiceWatch()
	}
}

func (a *App) emitVoice() {
	b := &a.voice
	b.mu.Lock()
	ev := VoiceState{State: b.st, Next: b.next, Watching: b.watching}
	b.mu.Unlock()
	a.emitUI("voice:event", ev) // không qua hub: chương trình nghe API không được thấy câu người dùng nói
}

// voiceStage – đang ở app khác thì thu về thanh mini và trả bàn phím cho app đó; đang ở Ghosthand thì khung trợ lý tự mở.
func (a *App) voiceStage() {
	if a.ctx == nil {
		return
	}
	a.keepOpen()
	if front, err := device.OwnFront(); err == nil && !front {
		_ = a.stageRun(nil)
	}
	a.mu.Lock()
	bar := a.mode == ModeMinibar
	a.mu.Unlock()
	a.emitUI("voice:stage", bar)
}

// voiceSend giao câu vừa nói. Trợ lý đang bận thì xếp lại làm ngay sau, trừ "dừng".
func (a *App) voiceSend(text string) error {
	text = strings.TrimSpace(text)
	if speech.IsStop(text) {
		a.stopByVoice()
		return nil
	}
	if a.helper.State().Busy {
		a.voice.mu.Lock()
		a.voice.next = strings.TrimSpace(a.voice.next + "\n" + text)
		a.voice.mu.Unlock()
		return nil
	}
	return a.AskAssistant(text, false)
}

func (a *App) stopByVoice() {
	a.sess.StopWith(session.StopByVoice)
	a.stopHelper()
}

// stopHelper – người dùng dừng trợ lý: câu đang xếp chờ cũng bỏ.
func (a *App) stopHelper() {
	a.voice.mu.Lock()
	a.voice.next = ""
	a.voice.mu.Unlock()
	a.helper.Stop()
}

// voiceOnAssistant – trợ lý đổi trạng thái: vừa xong thì làm câu đang chờ, không có thì đọc câu trả lời.
func (a *App) voiceOnAssistant(s assistant.State) {
	b := &a.voice
	b.mu.Lock()
	done, turned := b.wasBusy && !s.Busy, b.wasBusy != s.Busy
	b.wasBusy = s.Busy
	next := ""
	if done {
		next, b.next = b.next, ""
	}
	b.mu.Unlock()
	if turned {
		go a.voiceWatch()
	}
	switch {
	case next != "":
		go func() {
			if err := a.AskAssistant(next, false); err != nil {
				a.helper.Note(next, assistant.LineError, err.Error())
			}
		}()
	case done && store.CurrentSettings().Voice.ReadAloud && len(s.Lines) > 0:
		if l := s.Lines[len(s.Lines)-1]; l.Kind == assistant.LineSay {
			go a.readAloud(l.Text)
		}
	}
}
