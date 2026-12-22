package drive

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// volumeInfo: the file system holding path, as Windows names it ("FAT32"), and
// the bytes free there.
func volumeInfo(path string) (fs string, free uint64, err error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", 0, err
	}
	if _, err := os.Stat(abs); err != nil { // GetVolumePathName accepts a missing path
		return "", 0, err
	}
	p, err := windows.UTF16PtrFromString(abs)
	if err != nil {
		return "", 0, err
	}
	root := make([]uint16, windows.MAX_PATH+1)
	if err := windows.GetVolumePathName(p, &root[0], uint32(len(root))); err != nil {
		return "", 0, err
	}
	name := make([]uint16, windows.MAX_PATH+1)
	if err := windows.GetVolumeInformation(&root[0], nil, 0, nil, nil, nil, &name[0], uint32(len(name))); err != nil {
		return "", 0, err
	}
	if err := windows.GetDiskFreeSpaceEx(&root[0], &free, nil, nil); err != nil {
		return "", 0, err
	}
	return windows.UTF16ToString(name), free, nil
}
