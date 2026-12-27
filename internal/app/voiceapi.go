package app

import (
	"context"
	"errors"
	"log"

	"ghosthand/internal/perm"
	"ghosthand/internal/speech"
	"ghosthand/internal/store"
)

// VoiceInfo – cho Cài đặt → AI → Trợ lý → Giọng nói.
type VoiceInfo struct {
	Settings store.VoiceSettings `json:"settings"`
	Keys     []string            `json:"keys"`   // phím chọn được trên hệ này
	Engine   string              `json:"engine"` // cách nhận đang dùng thật
	Lang     string              `json:"lang"`   // tiếng nói đang dùng thật: vi | en
	Apple    bool                `json:"apple"`  // máy có bộ nhận của macOS
	Dest     string              `json:"dest"`   // nơi tiếng nói được gửi tới; "" = không rời máy
	Always   string              `json:"always"` // tiếng nghe suốt được trên máy: vi | en; "" = không có bộ nhận trên máy
	Error    string              `json:"error,omitempty"`
	Perms    []perm.Item         `json:"perms"` // quyền cần cho cách đang chọn
}

// GetVoiceInfo – cài đặt + tình trạng giọng nói.
func (a *App) GetVoiceInfo() VoiceInfo {
	s := store.CurrentSettings()
	out := VoiceInfo{Settings: s.Voice, Keys: voiceKeyIDs(), Engine: voiceEngine(s), Lang: voiceLang(s), Apple: len(perm.System{}.IDs()) > 0, Perms: []perm.Item{}}
	need := []perm.ID{perm.Microphone}
	if out.Engine == store.VoiceAPI {
		api := voiceAPI(s)
		host, local := api.Host()
		if !local {
			out.Dest = host
		}
		if err := api.Check(); err != nil {
			out.Error = err.Error()
		}
	} else {
		if !speech.AppleLocal(voiceLang(s)) {
			out.Dest = "Apple"
		}
	}
	if out.Apple {
		if out.Engine == store.VoiceApple || s.Voice.StopWord || s.Voice.Wake {
			need = append(need, perm.SpeechRecognition)
		}
		for _, id := range need {
			if it, ok := perm.Lookup(perm.System{}, id); ok {
				out.Perms = append(out.Perms, it)
			}
		}
	}
	switch l := voiceLocalSTT(s).(type) {
	case speech.API:
		out.Always = l.Lang
	case speech.Apple:
		out.Always = l.Lang
	}
	return out
}

// SetVoiceSettings lưu cài đặt giọng nói và áp dụng ngay.
func (a *App) SetVoiceSettings(v store.VoiceSettings) (store.VoiceSettings, error) {
	if _, ok := voiceKeys[v.Key]; v.Key != "" && !ok {
		return v, errors.New("phím này không dùng để nói được")
	}
	v, err := store.SetVoice(v)
	if err != nil {
		return v, err
	}
	a.voice.key.set(v.Key)
	a.voiceWatch()
	return v, nil
}

// VoiceNow – câu đang nói (event voice:event gửi mỗi lần đổi).
func (a *App) VoiceNow() VoiceState {
	a.voice.mu.Lock()
	defer a.voice.mu.Unlock()
	return VoiceState{State: a.voice.st, Next: a.voice.next, Watching: a.voice.watching}
}

// VoiceStart / VoiceStop – nút micro trong app, như giữ / thả phím.
func (a *App) VoiceStart() { a.voicePress() }
func (a *App) VoiceStop()  { a.voice.talk.Release() }

// VoiceHold – người dùng đụng vào ô chữ: thôi tự gửi.
func (a *App) VoiceHold() { a.voice.talk.Hold() }

// VoiceSend gửi câu đã xem lại (có thể đã sửa).
func (a *App) VoiceSend(text string) { a.voice.talk.SendNow(text) }

// VoiceCancel bỏ câu đang nói / đang chờ gửi, im giọng đọc.
func (a *App) VoiceCancel() {
	a.voice.mu.Lock()
	a.voice.quiet()
	a.voice.mu.Unlock()
	a.voice.talk.Cancel()
}

// TryVoiceOut đọc thử một câu bằng giọng của máy.
func (a *App) TryVoiceOut(text string) error {
	err := speech.System{Lang: voiceLang(store.CurrentSettings())}.Say(context.Background(), text)
	if err != nil {
		log.Print("giọng đọc: ", err)
		return errors.New("máy này chưa có giọng đọc dùng được")
	}
	return nil
}
