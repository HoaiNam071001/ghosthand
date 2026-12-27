package voice

import (
	"context"
	"time"

	"ghosthand/internal/audio"
	"ghosthand/internal/speech"
)

const (
	watchSpan = 1500 * time.Millisecond
	watchHop  = 500 * time.Millisecond
)

// Watch nghe liên tục cho tới khi hit trả true hoặc ctx xong: mỗi nửa giây nhận chữ của 1,5 giây gần nhất, đoạn im thì bỏ qua. Bộ nhận
// PHẢI chạy trên máy: đây là micro mở suốt, không được gửi đi đâu. Chữ không khớp bị bỏ ngay, không ghi lại.
func Watch(ctx context.Context, mic Mic, stt speech.STT, hit func(text string) bool) (bool, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	span, hop := int(audio.Rate*watchSpan/time.Second), int(audio.Rate*watchHop/time.Second)
	windows := make(chan []int16, 1)
	found := make(chan bool, 1)
	go func() {
		defer close(found)
		for w := range windows {
			if text, err := stt.Transcribe(ctx, w); err == nil && hit(text) {
				found <- true
				cancel()
				return
			}
		}
	}()
	var buf []int16
	fresh := 0
	err := mic(ctx, func(pcm []int16) {
		buf = append(buf, pcm...)
		fresh += len(pcm)
		if len(buf) > span {
			buf = append([]int16(nil), buf[len(buf)-span:]...)
		}
		if fresh < hop || audio.RMS(buf) < quiet {
			return
		}
		fresh = 0
		select {
		case windows <- append([]int16(nil), buf...):
		default: // bộ nhận chưa xong đoạn trước
		}
	})
	close(windows)
	return <-found, err
}
