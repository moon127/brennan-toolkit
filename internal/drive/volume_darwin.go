package drive

import (
	"context"
	"os/exec"
	"time"

	"golang.org/x/sys/unix"
)

// volumeInfo: the file system holding path, as macOS names it ("msdos" for FAT),
// and the bytes free there.
func volumeInfo(path string) (fs string, free uint64, err error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return "", 0, err
	}
	return unix.ByteSliceToString(st.Fstypename[:]), st.Bavail * uint64(st.Bsize), nil
}

// shareVolume names the network share holding path ("music" for
// //root@player/music, mounted from Finder), or "" when it's on a disk of this
// computer's.
func shareVolume(path string) (string, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return "", err
	}
	if st.Flags&unix.MNT_LOCAL != 0 {
		return "", nil
	}
	return shareFromSource(unix.ByteSliceToString(st.Mntfromname[:])), nil
}

// volumeID names the volume holding path: its mount point.
func volumeID(path string) (string, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return "", err
	}
	return unix.ByteSliceToString(st.Mntonname[:]), nil
}

// diskutil runs macOS's diskutil info -plist on a volume or disk, giving up
// after diskutilWait (it can wait a long time on a busy or failing drive).
var diskutil = func(of string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), diskutilWait)
	defer cancel()
	return exec.CommandContext(ctx, "/usr/sbin/diskutil", "info", "-plist", of).Output()
}

// diskutilWait is how long diskutil is given.
const diskutilWait = 5 * time.Second

// diskShape: the size of the volume holding path, and its disk's partition
// scheme ("" if it can't be told).
func diskShape(path string) (size uint64, scheme string) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return 0, ""
	}
	size = st.Blocks * uint64(st.Bsize)
	vol, err := diskutil(unix.ByteSliceToString(st.Mntonname[:]))
	if err != nil {
		return size, ""
	}
	disk := plistString(vol, "ParentWholeDisk")
	if disk == "" || disk == plistString(vol, "DeviceIdentifier") { // a disk with no partitions
		return size, ""
	}
	whole, err := diskutil(disk)
	if err != nil {
		return size, ""
	}
	return size, macScheme(plistString(whole, "Content"))
}
