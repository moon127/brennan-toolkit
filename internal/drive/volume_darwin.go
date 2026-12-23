package drive

import "golang.org/x/sys/unix"

// volumeInfo: the file system holding path, as macOS names it ("msdos" for FAT),
// and the bytes free there.
func volumeInfo(path string) (fs string, free uint64, err error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return "", 0, err
	}
	return unix.ByteSliceToString(st.Fstypename[:]), st.Bavail * uint64(st.Bsize), nil
}

// volumeID names the volume holding path: its mount point.
func volumeID(path string) (string, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return "", err
	}
	return unix.ByteSliceToString(st.Mntonname[:]), nil
}
