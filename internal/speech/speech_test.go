package speech

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPhrases(t *testing.T) {
	for s, want := range map[string]bool{"Dừng!": true, "dừng lại.": true, "Thôi, dừng lại": true, "Stop. Stop.": true, "thôi": true, "": false,
		"dừng xe trước cổng": false, "đừng dừng": false, "bài hát này có chữ dừng lại": false} {
		if IsStop(s) != want {
			t.Errorf("IsStop(%q) = %v", s, !want)
		}
	}
	for s, want := range map[string]bool{"Ghosthand ơi": true, "ghost hand": true, "Hey, Ghost-Hand!": true, "good hand": false, "": false} {
		if IsWake(s) != want {
			t.Errorf("IsWake(%q) = %v", s, !want)
		}
	}
	for s, want := range map[string]string{" [âm nhạc] ": "", "♪♪": "", "...": "", "mở  mail (tiếng gõ)": "mở mail"} {
		if got := Clean(s); got != want {
			t.Errorf("Clean(%q) = %q", s, got)
		}
	}
}

func TestAPI(t *testing.T) {
	var form map[string][]string
	var auth, file string
	reply := `{"text":" Mở báo cáo tháng này. "}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/transcriptions" {
			t.Errorf("đường dẫn %s", r.URL.Path)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
			return
		}
		form, auth = r.MultipartForm.Value, r.Header.Get("Authorization")
		f, h, err := r.FormFile("file")
		if err != nil {
			t.Error(err)
			return
		}
		b, _ := io.ReadAll(f)
		file = h.Filename + " " + string(b[:4])
		if auth == "Bearer sai" {
			w.WriteHeader(401)
			_, _ = io.WriteString(w, `{"error":{"message":"key hỏng"}}`)
			return
		}
		_, _ = io.WriteString(w, reply)
	}))
	defer srv.Close()
	pcm := make([]int16, 100)
	a := API{BaseURL: srv.URL + "/v1/", Key: "k", Lang: "vi"}
	got, err := a.Transcribe(context.Background(), pcm)
	if err != nil || got != "Mở báo cáo tháng này." {
		t.Fatalf("%q %v", got, err)
	}
	if auth != "Bearer k" || file != "lenh.wav RIFF" || form["model"][0] != APIModel || form["prompt"] == nil || form["language"] != nil {
		t.Errorf("%s %s %v", auth, file, form)
	}
	a.Model = "whisper-large-v3"
	if _, err := a.Transcribe(context.Background(), pcm); err != nil || form["language"][0] != "vi" || form["prompt"] != nil {
		t.Errorf("%v %v", form, err)
	}
	a.Key = "sai"
	if _, err := a.Transcribe(context.Background(), pcm); err == nil || !strings.Contains(err.Error(), "key hỏng") {
		t.Errorf("%v", err)
	}
	a.Key, reply = "", `<html>`
	if _, err := a.Transcribe(context.Background(), pcm); err == nil {
		t.Error("trả về lạ phải báo")
	}
	if err := (API{}).Check(); err == nil {
		t.Error("OpenAI không key phải báo")
	}
	for u, want := range map[string]bool{"": false, "http://localhost:8080/v1": true, "http://127.0.0.1:1": true, "http://192.168.1.4": false, "https://api.groq.com/openai/v1": false} {
		if _, local := (API{BaseURL: u}).Host(); local != want {
			t.Errorf("%q local=%v", u, local)
		}
	}
}
