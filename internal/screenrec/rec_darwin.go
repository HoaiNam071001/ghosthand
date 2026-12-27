package screenrec

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework AVFoundation -framework AppKit -framework CoreGraphics -framework CoreMedia -framework CoreVideo -framework Foundation -framework ScreenCaptureKit
#include <stdlib.h>
#include "rec_darwin.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"
)

// Supported – hệ này quay được (macOS 12.3+).
func Supported() bool { return C.rec_supported() == 1 }

type sckStream struct{ p unsafe.Pointer }

// openStream tạo file video cho màn chứa điểm (x, y).
func openStream(path string, x, y int) (stream, error) {
	c := C.CString(path)
	defer C.free(unsafe.Pointer(c))
	p := C.rec_open(c, C.double(x), C.double(y), maxWidth, fps, C.double(holdBack.Seconds()))
	if p == nil {
		return nil, errors.New("không tạo được file video")
	}
	return &sckStream{p}, nil
}

func (s *sckStream) Start(x, y int, hide []int) error {
	pids := make([]C.int, len(hide)+1) // +1: luôn có phần tử để lấy địa chỉ
	for i, p := range hide {
		pids[i] = C.int(p)
	}
	if rc := C.rec_start(s.p, C.double(x), C.double(y), &pids[0], C.int(len(hide))); rc == 3 {
		return errNotListed
	} else if rc != 0 {
		return fmt.Errorf("ScreenCaptureKit không cho quay (mã %d)", int(rc))
	}
	return nil
}

func (s *sckStream) Blank(on bool) {
	v := C.int(0)
	if on {
		v = 1
	}
	C.rec_blank(s.p, v)
}

func (s *sckStream) Pause() { C.rec_pause(s.p) }

func (s *sckStream) Err() error {
	switch C.rec_failed(s.p) {
	case 0:
		return nil
	case 1:
		return errors.New("hệ điều hành đã ngừng quay")
	}
	return errors.New("không ghi được file video")
}

func (s *sckStream) Close() (int, error) {
	n := int(C.rec_close(s.p))
	s.p = nil
	if n < 0 {
		return 0, errors.New("không chốt được file video")
	}
	return n, nil
}
