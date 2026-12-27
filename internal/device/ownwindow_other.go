//go:build !darwin && !windows

package device

import "ghosthand/internal/model"

func OwnWindow() (model.Rect, bool) { return model.Rect{}, false }
