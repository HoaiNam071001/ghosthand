//go:build !darwin && !windows

package device

import "context"

// WatchPhysical – chưa hỗ trợ hệ này.
func WatchPhysical(context.Context, func(PhysEvent)) error { return ErrPhysUnsupported }
