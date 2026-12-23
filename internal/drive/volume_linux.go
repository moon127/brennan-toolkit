package drive

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// Linux file system magic numbers (statfs(2)).
var linuxFS = map[uint32]string{
	0x4d44:     "vfat", // MSDOS_SUPER_MAGIC: FAT12/16/32
	0x2011bab0: "exfat",
	0x5346544e: "ntfs",
	0x65735546: "fuse",
	0x01021997: "9p", // WSL's drvfs, a Chromebook's shared folders
	0x6a656a63: "virtiofs",
	0xef53:     "ext4",
	0x9123683e: "btrfs",
	0x58465342: "xfs",
	0x01021994: "tmpfs",
}

// volumeInfo: the file system holding path ("vfat" for FAT), and the bytes free.
func volumeInfo(path string) (fs string, free uint64, err error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return "", 0, err
	}
	fs = linuxName(uint32(st.Type))              //nolint:gosec // a magic number, compared bit for bit
	return fs, st.Bavail * uint64(st.Bsize), nil //nolint:gosec // sizes are positive
}

// linuxName names a statfs magic number; "other" when it isn't known.
func linuxName(magic uint32) string {
	if fs := linuxFS[magic]; fs != "" {
		return fs
	}
	return "other"
}

// volumeID names the volume holding path: its device number.
func volumeID(path string) (string, error) {
	var st unix.Stat_t
	if err := unix.Stat(path, &st); err != nil {
		return "", err
	}
	return fmt.Sprint(st.Dev), nil
}
