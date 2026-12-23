package drive

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// volumeInfo: the file system holding path, as Windows names it ("FAT32"), and
// the bytes free there.
func volumeInfo(path string) (fs string, free uint64, err error) {
	root, err := volumeRoot(path)
	if err != nil {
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

// volumeRoot is the root of the volume holding path ("E:\\", or the folder a
// volume is mounted on), as UTF-16 for the API.
func volumeRoot(path string) ([]uint16, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(abs); err != nil { // GetVolumePathName accepts a missing path
		return nil, err
	}
	p, err := windows.UTF16PtrFromString(abs)
	if err != nil {
		return nil, err
	}
	root := make([]uint16, windows.MAX_PATH+1)
	if err := windows.GetVolumePathName(p, &root[0], uint32(len(root))); err != nil {
		return nil, err
	}
	return root, nil
}

// volumeID names the volume holding path: its root, so a volume mounted on a
// folder isn't taken for the drive holding that folder.
func volumeID(path string) (string, error) {
	root, err := volumeRoot(path)
	if err != nil {
		return "", err
	}
	return strings.ToUpper(windows.UTF16ToString(root)), nil
}
