package app

// Micro nghe suốt (75 C5, C7) và giọng đọc (C6) – hai thứ không được chạy cùng lúc.

import (
	"context"

	"ghosthand/internal/audio"
	"ghosthand/internal/perm"
	"ghosthand/internal/speech"
	"ghosthand/internal/store"
	"ghosthand/internal/voice"
)

func (a *App) readAloud(text string) {
	ctx, cancel := context.WithCancel(context.Background())
	b := &a.voice
	b.mu.Lock()
	b.quiet()
	b.hush = cancel
	b.mu.Unlock()
	a.voiceWatch() // không nghe trong lúc đọc: micro sẽ nghe lại chính giọng này
	_ = speech.System{Lang: voiceLang(store.CurrentSettings())}.Say(ctx, text)
	b.mu.Lock()
	if ctx.Err() == nil { // chưa bị câu khác thay
		b.hush = nil
	}
	b.mu.Unlock()
	cancel()
	a.voiceWatch()
}

// voiceWatch bật / tắt micro nghe suốt theo tình hình hiện tại.
func (a *App) voiceWatch() {
	s := store.CurrentSettings()
	a.mu.Lock()
	hidden := a.background
	a.mu.Unlock()
	b := &a.voice
	b.mu.Lock()
	want := ""
	switch {
	case b.hush != nil || b.st.Phase == voice.Listen || a.ctx == nil || a.ctx.Err() != nil:
	case b.wasBusy && s.Voice.StopWord:
		want = watchStop
	case !b.wasBusy && s.Voice.Wake && !hidden && (b.st.Phase == voice.Idle || b.st.Phase == voice.Failed):
		want = watchWake
	}
	var stt speech.STT
	if want != "" {
		if stt = voiceLocalSTT(s); stt == nil {
			want = ""
		} else if st, _ := (perm.System{}).Probe(perm.Microphone); st != perm.Granted && st != perm.NotNeeded {
			want = "" // chỉ hỏi quyền khi người dùng bấm nói hoặc bấm Cấp quyền, không bật hộp hỏi giữa chừng
		}
	}
	if want == b.watching {
		b.mu.Unlock()
		return
	}
	b.unwatch()
	if want != "" {
		ctx, cancel := context.WithCancel(a.ctx)
		b.watching, b.watchEnd = want, cancel
		go a.watch(ctx, want, stt)
	}
	b.mu.Unlock()
	a.emitVoice()
}

func (a *App) watch(ctx context.Context, kind string, stt speech.STT) {
	match := speech.IsStop
	if kind == watchWake {
		match = speech.IsWake
	}
	ok, _ := voice.Watch(ctx, audio.Record, stt, match)
	if !ok || ctx.Err() != nil {
		return
	}
	a.voice.mu.Lock()
	a.voice.unwatch()
	a.voice.mu.Unlock()
	if kind == watchStop {
		a.stopByVoice()
		return
	}
	a.voice.talk.Hands()
}
