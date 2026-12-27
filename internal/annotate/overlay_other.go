//go:build !darwin && !windows

package annotate

// Linux: chưa hỗ trợ – không vẽ gì.

func show([]Placed) {}

func hide() {}
