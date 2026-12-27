//go:build !darwin && !windows

package device

import "errors"

func hitTarget(int, int) (Target, error) {
	return Target{}, errors.New("chưa hỗ trợ trên hệ này")
}
func frontTarget() (Target, error) { return Target{}, errors.New("chưa hỗ trợ trên hệ này") }
