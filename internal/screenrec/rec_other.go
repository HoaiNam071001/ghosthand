//go:build !darwin

package screenrec

import "errors"

// Supported – chưa làm cho hệ này (Windows cần Graphics Capture + Media Foundation, để bước riêng).
func Supported() bool { return false }

func openStream(string, int, int) (stream, error) {
	return nil, errors.New("chưa quay màn hình được trên hệ này")
}
