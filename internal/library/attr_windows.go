//go:build windows

package library

import (
	"io/fs"
	"syscall"
)

// hiddenByAttribute: a file or folder Windows marks hidden, as Explorer hides
// it. The system attribute alone isn't enough: Windows sets it on folders
// customised with desktop.ini, which may well hold music. Kept to a few lines with no logic beyond the
// attribute test, as D7 asks of Windows-only files; TestScanLayouts runs it on
// the Windows CI job.
func hiddenByAttribute(d fs.DirEntry) bool {
	info, err := d.Info()
	if err != nil {
		return false
	}
	a, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && a.FileAttributes&syscall.FILE_ATTRIBUTE_HIDDEN != 0
}
