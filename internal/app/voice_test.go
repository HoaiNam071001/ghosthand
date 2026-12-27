package app

import (
	"context"
	"testing"
	"time"

	hook "github.com/robotn/gohook"

	"ghosthand/internal/agentcli"
	"ghosthand/internal/instant"
	"ghosthand/internal/speech"
	"ghosthand/internal/store"
	"ghosthand/internal/voice"
)

func voiceApp(t *testing.T) *App {
	t.Helper()
	tempHome(t)
	a := NewApp(false)
	a.startVoice()
	t.Cleanup(a.stopVoice)
	return a
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 200 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("chờ mãi không thấy: " + what)
}

func TestVoiceKeyHeldOnce(t *testing.T) {
	a := voiceApp(t)
	opened := make(chan struct{}, 10)
	a.voice.talk.Mic = func(ctx context.Context, _ func([]int16)) error {
		opened <- struct{}{}
		<-ctx.Done()
		return nil
	}
	code := voiceKeys["f7"]
	ev := hook.Event{Kind: hook.KeyDown, Rawcode: code}
	if a.feedVoice(ev) {
		t.Fatal("chưa đặt phím mà đã nhận")
	}
	a.voice.key.set("f7")
	for range 5 { // phím giữ tự lặp
		if !a.feedVoice(ev) {
			t.Fatal("phím nói phải được nhận")
		}
	}
	until(t, "nghe", func() bool { return a.voice.phase.Load() == voice.Listen })
	if len(opened) != 1 {
		t.Errorf("mở micro %d lần", len(opened))
	}
	a.feedVoice(hook.Event{Kind: hook.KeyDown, Rawcode: 1}) // bấm tổ hợp: không phải nói
	until(t, "bỏ", func() bool { return a.voice.phase.Load() == voice.Idle })
	if !a.feedVoice(hook.Event{Kind: hook.KeyUp, Rawcode: code}) {
		t.Error("thả phím nói phải được nhận")
	}
}

func TestVoiceSendWhileBusy(t *testing.T) {
	a := voiceApp(t)
	tokens := make(chan string, 1)
	if err := a.helper.Ask("claude", hang(tokens), "việc đầu", true); err != nil {
		t.Fatal(err)
	}
	<-tokens
	for _, s := range []string{"rồi đóng nó lại", "và tắt nhạc"} {
		if err := a.voiceSend(s); err != nil {
			t.Fatal(err)
		}
	}
	if got := a.VoiceNow().Next; got != "rồi đóng nó lại\nvà tắt nhạc" {
		t.Errorf("câu xếp chờ: %q", got)
	}
	if err := a.voiceSend("Dừng lại!"); err != nil {
		t.Fatal(err)
	}
	until(t, "dừng", func() bool { return !a.helper.State().Busy })
	if a.VoiceNow().Next != "" {
		t.Error("đã dừng mà câu chờ còn")
	}
}

func TestVoiceNextRunsAfter(t *testing.T) {
	a := voiceApp(t)
	setAssistant(t, "off", false) // câu chờ bị từ chối thì phải thấy được trong khung trò chuyện
	release := make(chan struct{})
	run := func(context.Context, agentcli.Job, func(agentcli.Event)) (agentcli.Reply, error) {
		<-release
		return agentcli.Reply{Text: "xong", Session: "1"}, nil
	}
	if err := a.helper.Ask("claude", run, "việc đầu", true); err != nil {
		t.Fatal(err)
	}
	if err := a.voiceSend("đọc tin mới"); err != nil {
		t.Fatal(err)
	}
	close(release)
	until(t, "câu chờ được làm", func() bool {
		l := a.helper.State().Lines
		return len(l) >= 2 && l[len(l)-2].Text == "đọc tin mới" && l[len(l)-1].Kind == "error"
	})
}

func TestVoiceRiskyNeedsClick(t *testing.T) {
	a := voiceApp(t)
	for text, want := range map[string]bool{"xoá hết ảnh trong thư mục tải về giúp tôi nhé": true, "gửi mail cho Lan": true, "mở báo cáo tháng này": false} {
		if got := a.voice.talk.Risky(text) != ""; got != want {
			t.Errorf("%q → %v", text, got)
		}
	}
	if _, err := store.SetAssistant(store.AssistantSettings{Aliases: []instant.Alias{{Name: "xoá nháp", Target: "/k/xoa.json"}}}); err != nil {
		t.Fatal(err)
	}
	if a.voice.talk.Risky("Xoá nháp.") != "" {
		t.Error("tên tắt do người dùng đặt thì chạy ngay")
	}
}

func TestVoiceSettings(t *testing.T) {
	a := voiceApp(t)
	if _, err := a.SetVoiceSettings(store.VoiceSettings{Key: "a"}); err == nil {
		t.Error("phím chữ không được làm phím nói")
	}
	if _, err := a.SetVoiceSettings(store.VoiceSettings{Key: "f12", Engine: store.VoiceAPI, BaseURL: "http://localhost:9/v1"}); err != nil {
		t.Fatal(err)
	}
	i := a.GetVoiceInfo()
	if i.Dest != "" || i.Always != "vi" || i.Error != "" || a.voice.key.code.Load() != uint32(voiceKeys["f12"]) {
		t.Errorf("%+v", i)
	}
	if _, err := a.SetVoiceSettings(store.VoiceSettings{Engine: store.VoiceAPI}); err != nil {
		t.Fatal(err)
	}
	if i := a.GetVoiceInfo(); i.Dest != "OpenAI" || i.Error == "" || a.voice.key.code.Load() != 0 {
		t.Errorf("%+v", i)
	}
	if voiceAPI(store.Settings{AI: store.AISettings{Key: "{{secret.oa}}"}}).Key != "{{secret.oa}}" || voiceAPI(store.Settings{AI: store.AISettings{Kind: "gemini", Key: "{{secret.g}}"}}).Key != "" {
		t.Error("chỉ mượn key khi Hỏi AI đang dùng OpenAI")
	}
	var _ speech.STT = voiceAPI(store.Settings{})
}
