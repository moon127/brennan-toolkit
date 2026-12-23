//go:build !darwin && !linux && !windows

package drive

import "errors"

func volumeInfo(string) (string, uint64, error) {
	return "", 0, errors.New("can't read the drive's format on this system")
}

func volumeID(path string) (string, error) { return path, nil }
