//go:build !darwin && !windows

package device

import "errors"

func hitTarget(int, int) (Target, error) {
	return Target{}, errors.New("chưa hỗ trợ trên hệ này")
}
func labelAt(int, int) (string, bool) { return "", false }

func frontTarget() (Target, error) { return Target{}, errors.New("chưa hỗ trợ trên hệ này") }
