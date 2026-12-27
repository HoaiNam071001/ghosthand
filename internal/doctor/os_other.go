//go:build !windows

package doctor

import "syscall"

// FreeSpace – số byte còn trống của ổ chứa dir.
func FreeSpace(dir string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil
}

// OS – mục riêng của từng hệ điều hành; macOS không có gì thêm.
func OS() []Probe { return nil }
