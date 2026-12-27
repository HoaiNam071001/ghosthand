// Package targettest – bộ dò cửa sổ đích giả (tách khỏi devicetest vì test của device dùng devicetest).
package targettest

import (
	"ghosthand/internal/device"
	"ghosthand/internal/model"
)

// SameTarget – mọi điểm đều là một cửa sổ, app nhận phím không đổi: kiểm tra đích (69) luôn qua.
func SameTarget() *device.TargetProbe {
	t := device.Target{WindowID: 1, PID: 7, App: "App", Title: "Cửa sổ", Box: model.Rect{W: 100000, H: 100000}}
	return &device.TargetProbe{Hit: func(int, int) (device.Target, error) { return t, nil }, Front: func() (device.Target, error) { return t, nil }}
}
