package drive

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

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

// wnetGetConnection gives the \\server\share a mapped drive letter stands for.
var wnetGetConnection = windows.NewLazySystemDLL("mpr.dll").NewProc("WNetGetConnectionW")

// shareVolume names the network share holding path ("music" for
// \\player\music, or a letter mapped to it), or "" when it's on a disk of this
// computer's.
func shareVolume(path string) (string, error) {
	root, err := volumeRoot(path)
	if err != nil {
		return "", err
	}
	if windows.GetDriveType(&root[0]) != windows.DRIVE_REMOTE {
		return "", nil
	}
	r := windows.UTF16ToString(root)
	if strings.HasPrefix(r, `\\`) {
		return shareFromSource(r), nil
	}
	letter, err := windows.UTF16PtrFromString(strings.TrimSuffix(r, `\`))
	if err != nil {
		return "", err
	}
	unc := make([]uint16, windows.MAX_PATH+1)
	n := uint32(len(unc))
	if ret, _, _ := wnetGetConnection.Call(uintptr(unsafe.Pointer(letter)), uintptr(unsafe.Pointer(&unc[0])), uintptr(unsafe.Pointer(&n))); ret != 0 {
		return "", fmt.Errorf("can't read which share %s is: error %d", r, ret)
	}
	return shareFromSource(windows.UTF16ToString(unc)), nil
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

// ioctlPartitionInfoEx is IOCTL_DISK_GET_PARTITION_INFO_EX.
const ioctlPartitionInfoEx = 0x70048

// diskShape: the size of the volume holding path, and its partition scheme,
// from the volume itself ("" if it can't be told, as for a volume mounted on
// a folder).
func diskShape(path string) (size uint64, scheme string) {
	root, err := volumeRoot(path)
	if err != nil {
		return 0, ""
	}
	_ = windows.GetDiskFreeSpaceEx(&root[0], nil, &size, nil)
	r := windows.UTF16ToString(root)
	if len(r) != 3 || r[1] != ':' { // not a drive letter's root ("E:\")
		return size, ""
	}
	dev, err := windows.UTF16PtrFromString(`\\.\` + r[:2])
	if err != nil {
		return size, ""
	}
	h, err := windows.CreateFile(dev, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return size, ""
	}
	defer windows.CloseHandle(h) //nolint:errcheck // a query
	var info [144]byte           // PARTITION_INFORMATION_EX; its style comes first
	var n uint32
	if err := windows.DeviceIoControl(h, ioctlPartitionInfoEx, nil, 0, &info[0], uint32(len(info)), &n, nil); err != nil || n < 4 {
		return size, ""
	}
	switch info[0] {
	case 0:
		return size, schemeMBR
	case 1:
		return size, schemeGPT
	}
	return size, ""
}
