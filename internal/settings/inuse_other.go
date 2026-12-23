//go:build !windows

package settings

// inUse: renaming over an open file never fails on this system.
func inUse(error) bool { return false }
