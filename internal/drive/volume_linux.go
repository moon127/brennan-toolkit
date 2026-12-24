package drive

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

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
	0xff534d42: "cifs", // an SMB share (mount -t cifs)
	0xfe534d42: "smb2",
	0x517b:     "smbfs",
	0x6969:     "nfs",
}

// shareVolume names the network share holding path: SMB or NFS (from the
// mount's source, //player/music), or a share GNOME's file manager opened (gvfs,
// a FUSE folder named smb-share:server=…,share=music); "" when it's on a disk of
// this computer's.
func shareVolume(path string) (string, error) {
	fs, _, err := volumeInfo(path)
	if err != nil || !networkFS(fs, path) {
		return "", err
	}
	if fs == "fuse" {
		return gvfsShareName(path), nil
	}
	abs, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	info, err := os.ReadFile(mountInfo)
	if err != nil {
		return "", err
	}
	return shareFromSource(mountSource(string(info), abs)), nil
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

// udevData is where udev keeps what it knows of each block device.
var udevData = "/run/udev/data"

// diskShape: the size of the volume holding path, and its disk's partition
// scheme, as udev recorded it ("" if it can't be told).
func diskShape(path string) (size uint64, scheme string) {
	var fs unix.Statfs_t
	if err := unix.Statfs(path, &fs); err == nil {
		size = fs.Blocks * uint64(fs.Bsize) //nolint:gosec // sizes are positive
	}
	var st unix.Stat_t
	if err := unix.Stat(path, &st); err != nil {
		return size, ""
	}
	b, err := os.ReadFile(filepath.Join(udevData, fmt.Sprintf("b%d:%d", unix.Major(st.Dev), unix.Minor(st.Dev))))
	if err != nil {
		return size, ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		// The disk's table, as udev copies it to each partition, or the
		// partition's own entry's scheme.
		line = strings.TrimPrefix(strings.TrimPrefix(line, "E:ID_PART_TABLE_TYPE="), "E:ID_PART_ENTRY_SCHEME=")
		switch line {
		case "dos":
			return size, schemeMBR
		case "gpt":
			return size, schemeGPT
		}
	}
	return size, ""
}
