//go:build !darwin && !linux && !windows

package drive

import "os"

func lockFile(*os.File) error { return nil }

func unlockFile(*os.File) {}
