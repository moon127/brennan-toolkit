//go:build !windows

package tagwrite

import (
	"os"
	"syscall"
)

// linked: the file has more than one name (a hard link).
func linked(st os.FileInfo) bool {
	s, ok := st.Sys().(*syscall.Stat_t)
	return ok && s.Nlink > 1 // its type differs by system: not converted
}
