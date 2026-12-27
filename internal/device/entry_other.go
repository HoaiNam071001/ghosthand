//go:build !darwin && !windows

package device

func readEntry() Entry { return Entry{} }
