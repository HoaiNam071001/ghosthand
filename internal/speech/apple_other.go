//go:build !darwin

package speech

import "context"

// Apple – chỉ có trên macOS.
type Apple struct {
	Lang  string
	Local bool
}

func AppleLocal(string) bool { return false }

func (Apple) Transcribe(context.Context, []int16) (string, error) { return "", ErrUnsupported }
