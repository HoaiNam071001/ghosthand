// Package audio thu tiếng từ micro (bước 75 C2). Âm thanh chỉ nằm trong bộ nhớ, không ghi ra file nào.
package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
)

// Rate – mọi nơi dùng 16 kHz, một kênh, 16 bit: đủ cho nhận giọng nói và là cỡ whisper dùng.
const Rate = 16000

var (
	ErrDenied = errors.New("chưa được phép dùng micro")
	ErrNoMic  = errors.New("không mở được micro – kiểm tra micro đã cắm và không bị app khác giữ riêng")
)

// WAV gói mẫu âm thành file .wav trong bộ nhớ.
func WAV(pcm []int16) []byte {
	var b bytes.Buffer
	size := uint32(len(pcm) * 2)
	b.WriteString("RIFF")
	put := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	put(36 + size)
	b.WriteString("WAVEfmt ")
	put(uint32(16))
	put([]uint16{1, 1}) // PCM, một kênh
	put([]uint32{Rate, Rate * 2})
	put([]uint16{2, 16})
	b.WriteString("data")
	put(size)
	put(pcm)
	return b.Bytes()
}

// RMS – độ to trung bình 0..1.
func RMS(pcm []int16) float64 {
	if len(pcm) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range pcm {
		f := float64(v) / 32768
		sum += f * f
	}
	return math.Sqrt(sum / float64(len(pcm)))
}

// Meter đổi RMS thành 0..1 cho vạch hiện mức tiếng: -50 dB là im, -10 dB là đầy.
func Meter(rms float64) float64 {
	if rms <= 0 {
		return 0
	}
	return min(1, max(0, (20*math.Log10(rms)+50)/40))
}
