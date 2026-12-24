//go:build !darwin && !linux && !windows

package drive

import "errors"

func volumeInfo(string) (string, uint64, error) {
	return "", 0, errors.New("can't read the drive's format on this system")
}

func volumeID(path string) (string, error) { return path, nil }

func shareVolume(string) (string, error) {
	return "", errors.New("can't tell a network drive on this system")
}

func diskShape(string) (uint64, string) { return 0, "" }
