//go:build !darwin && !windows

package audio

import "context"

func Record(context.Context, func([]int16)) error { return ErrNoMic }
