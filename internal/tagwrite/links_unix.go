//go:build !windows

package tagwrite

import (
	"os"
	"syscall"
)

// links is how many names the file has (hard links).
func links(st os.FileInfo) uint64 {
	if s, ok := st.Sys().(*syscall.Stat_t); ok {
		return uint64(s.Nlink) // uint16 on macOS, uint64 on Linux
	}
	return 1
}
