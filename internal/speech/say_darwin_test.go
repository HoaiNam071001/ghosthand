package speech

import "testing"

func TestVoiceOf(t *testing.T) {
	list := "Albert              en_US    # Hello!\nBad News            en_US    # Hi\nLinh                vi_VN    # Xin chào!\n"
	if voiceOf(list, "vi") != "Linh" || voiceOf(list, "en") != "Albert" || voiceOf(list, "fr") != "" {
		t.Error("chọn giọng sai")
	}
}
