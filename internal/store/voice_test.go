package store

import "testing"

func TestVoiceClean(t *testing.T) {
	v, err := VoiceSettings{Engine: VoiceAPI, BaseURL: " http://localhost:8080/v1 ", APIKey: "{{secret.groq}}", Lang: "vi"}.Clean()
	if err != nil || v.BaseURL != "http://localhost:8080/v1" {
		t.Errorf("%+v %v", v, err)
	}
	for _, bad := range []VoiceSettings{{Engine: "x"}, {Lang: "fr"}, {BaseURL: "ftp://a"}, {APIKey: "sk-that"}} {
		if _, err := bad.Clean(); err == nil {
			t.Errorf("%+v phải bị từ chối", bad)
		}
	}
}
