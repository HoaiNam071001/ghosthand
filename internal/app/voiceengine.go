package app

// Chọn bộ nhận giọng nói theo cài đặt (75 C1).

import (
	"context"
	"fmt"
	"strings"

	"ghosthand/internal/ai"
	"ghosthand/internal/perm"
	"ghosthand/internal/speech"
	"ghosthand/internal/store"
)

func voiceLang(s store.Settings) string {
	if s.Voice.Lang != "" {
		return s.Voice.Lang
	}
	if s.Language == "en" {
		return "en"
	}
	return "vi"
}

// voiceAPI – cấu hình gọi API; không ghi địa chỉ lẫn key thì mượn key OpenAI ở Hỏi AI.
func voiceAPI(s store.Settings) speech.API {
	v := s.Voice
	a := speech.API{BaseURL: v.BaseURL, Model: v.Model, Key: v.APIKey, Lang: voiceLang(s)}
	if a.BaseURL == "" && a.Key == "" && (s.AI.Kind == "" || s.AI.Kind == ai.KindOpenAI) && strings.TrimSpace(s.AI.BaseURL) == "" {
		a.Key = s.AI.Key
	}
	return a
}

func voiceEngine(s store.Settings) string {
	if s.Voice.Engine == "" && len(perm.System{}.IDs()) > 0 { // chỉ macOS có danh sách quyền
		return store.VoiceApple
	} else if s.Voice.Engine == "" {
		return store.VoiceAPI
	}
	return s.Voice.Engine
}

// voiceSTT – bộ nhận cho câu giữ phím.
func voiceSTT() (speech.STT, error) {
	s := store.CurrentSettings()
	if voiceEngine(s) == store.VoiceAPI {
		a := voiceAPI(s)
		c, err := withKey(context.Background(), ai.Config{Key: a.Key})
		if err != nil {
			return nil, err
		}
		a.Key = c.Key
		return a, a.Check()
	}
	st, note := (perm.System{}).Probe(perm.SpeechRecognition)
	if st == perm.Unknown {
		st, note = (perm.System{}).Request(perm.SpeechRecognition)
	}
	if st != perm.Granted {
		if note == "" {
			note = "bật Ghosthand ở System Settings → Privacy & Security → Speech Recognition"
		}
		return nil, fmt.Errorf("%w – %s", speech.ErrDenied, note)
	}
	return speech.Apple{Lang: voiceLang(s)}, nil
}

// voiceLocalSTT – bộ nhận chạy hẳn trên máy, cho việc nghe suốt; nil = không có. Tiếng Việt của macOS phải qua máy chủ Apple nên lùi về
// tiếng Anh: "stop" và "Ghosthand" vẫn nghe ra.
func voiceLocalSTT(s store.Settings) speech.STT {
	if voiceEngine(s) == store.VoiceAPI {
		if a := voiceAPI(s); a.BaseURL != "" {
			if _, local := a.Host(); local && !strings.Contains(a.Key, "{{") {
				return a
			}
		}
	}
	if st, _ := (perm.System{}).Probe(perm.SpeechRecognition); st != perm.Granted {
		return nil
	}
	for _, lang := range []string{voiceLang(s), "en"} {
		if speech.AppleLocal(lang) {
			return speech.Apple{Lang: lang, Local: true}
		}
	}
	return nil
}
