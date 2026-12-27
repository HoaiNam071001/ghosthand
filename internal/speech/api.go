package speech

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ghosthand/internal/ai"
	"ghosthand/internal/audio"
)

// APIModel – model nhận giọng của OpenAI. whisper-1 và gpt-4o-*-transcribe ngừng ngày 2027-02-26.
const (
	APIModel   = "gpt-transcribe"
	openaiBase = "https://api.openai.com/v1"
)

// API – POST /audio/transcriptions kiểu OpenAI: OpenAI, Groq, hoặc máy chủ whisper chạy trên máy (whisper.cpp, faster-whisper).
type API struct {
	BaseURL string // "" = OpenAI
	Model   string // "" = APIModel
	Key     string // có thể trống với máy chủ trên máy
	Lang    string // vi | en
	HC      *http.Client
}

// Host – nơi tiếng nói được gửi tới, để nói cho người dùng biết; local = ngay trên máy này.
func (a API) Host() (host string, local bool) {
	if strings.TrimSpace(a.BaseURL) == "" {
		return "OpenAI", false
	}
	u, err := url.Parse(strings.TrimSpace(a.BaseURL))
	if err != nil || u.Host == "" {
		return a.BaseURL, false
	}
	ip := net.ParseIP(u.Hostname())
	return u.Host, u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())
}

// Check báo cấu hình thiếu trước khi mở micro.
func (a API) Check() error {
	if strings.TrimSpace(a.BaseURL) == "" && a.Key == "" {
		return errors.New("nhận giọng qua OpenAI cần key – chọn key ở Cài đặt → AI → Trợ lý → Giọng nói")
	}
	return nil
}

var hints = map[string]string{
	"vi": "Lệnh tiếng Việt cho trợ lý máy tính, có lẫn tên app tiếng Anh: Ghosthand, Chrome, Excel, Zalo.",
	"en": "A command for a computer assistant, with app names: Ghosthand, Chrome, Excel, Zalo.",
}

func (a API) Transcribe(ctx context.Context, pcm []int16) (string, error) {
	if err := a.Check(); err != nil {
		return "", err
	}
	base, model := strings.TrimRight(strings.TrimSpace(a.BaseURL), "/"), strings.TrimSpace(a.Model)
	if base == "" {
		base = openaiBase
	}
	if model == "" {
		model = APIModel
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	fields := [][2]string{{"model", model}, {"response_format", "json"}}
	if model == APIModel { // model này không nhận language, chỉ nhận lời gợi ý
		fields = append(fields, [2]string{"prompt", hints[a.Lang]})
	} else if a.Lang != "" {
		fields = append(fields, [2]string{"language", a.Lang})
	}
	for _, f := range fields {
		if err := w.WriteField(f[0], f[1]); err != nil {
			return "", err
		}
	}
	part, err := w.CreateFormFile("file", "lenh.wav")
	if err != nil {
		return "", err
	}
	_, _ = part.Write(audio.WAV(pcm))
	_ = w.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/audio/transcriptions", &body)
	if err != nil {
		return "", errors.New("địa chỉ nhận giọng nói không hợp lệ")
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	if a.Key != "" {
		req.Header.Set("Authorization", "Bearer "+a.Key)
	}
	hc := a.HC
	if hc == nil {
		hc = &http.Client{Timeout: 40 * time.Second}
	}
	raw, err := ai.Send(ctx, hc, req)
	if err != nil {
		return "", err
	}
	var out struct {
		Text *string `json:"text"`
	}
	if json.Unmarshal(raw, &out) != nil || out.Text == nil {
		return "", errors.New("máy chủ nhận giọng nói trả về dạng lạ – kiểm tra địa chỉ")
	}
	return Clean(*out.Text), nil
}
