package audio

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestWAV(t *testing.T) {
	w := WAV([]int16{1, -2, 3})
	if len(w) != 44+6 || !bytes.Equal(w[:4], []byte("RIFF")) || !bytes.Equal(w[8:16], []byte("WAVEfmt ")) || !bytes.Equal(w[36:40], []byte("data")) {
		t.Fatalf("đầu file sai: % x", w)
	}
	le := binary.LittleEndian
	if le.Uint32(w[4:]) != 42 || le.Uint32(w[24:]) != Rate || le.Uint32(w[28:]) != Rate*2 || le.Uint32(w[40:]) != 6 || int16(le.Uint16(w[46:])) != -2 {
		t.Errorf("số trong đầu file sai: % x", w)
	}
}

func TestLevel(t *testing.T) {
	loud := make([]int16, 100)
	for i := range loud {
		loud[i] = 16384
	}
	if RMS(nil) != 0 || RMS(loud) != 0.5 {
		t.Errorf("RMS = %v", RMS(loud))
	}
	if Meter(0) != 0 || Meter(0.0001) != 0 || Meter(0.5) != 1 || Meter(0.0316) < 0.4 || Meter(0.0316) > 0.6 {
		t.Error("Meter sai")
	}
}
