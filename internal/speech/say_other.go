//go:build !darwin && !windows

package speech

import (
	"context"
	"os/exec"
)

func sayCommand(context.Context, string) (*exec.Cmd, error) { return nil, ErrUnsupported }
