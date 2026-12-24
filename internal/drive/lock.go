package drive

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrBusy: another run of the program is writing to, tidying or ejecting the
// drive.
var ErrBusy = errors.New("another Brennan Toolkit window or command is using this drive: wait for it to finish")

// lockDir is where drive locks are kept: on the computer, never the drive
// (only the player should make entries on it). Replaceable in tests.
var lockDir = func() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Brennan Toolkit", "locks"), nil
}

// lockName is the lock file's name for a volume. Replaceable in tests.
var lockName = func(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:8]) + ".lock"
}

// Lock keeps other runs on this computer from writing to the drive until
// unlock is called, or the process ends (the OS frees the lock then, so a
// crash leaves nothing stuck). It's keyed by the drive's volume, so two paths
// into one drive share it. It fails with ErrBusy at once rather than waiting.
// Any other error means the lock couldn't be made (a home folder on a network
// file system without locks, a lock folder another user owns): callers may go
// on without it, since it's a guard, not what keeps the drive's albums whole.
// It covers runs by the same user on this computer only.
func (d *Drive) Lock() (unlock func(), err error) {
	id, err := volumeOf(d.Anchor())
	if err != nil {
		return nil, fmt.Errorf("%s: can't read the drive: %w", d.Root, err)
	}
	dir, err := lockDir()
	if err != nil {
		return nil, fmt.Errorf("can't find a folder for the drive lock: %w", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("can't make a folder for the drive lock: %w", err)
	}
	f, err := os.OpenFile(filepath.Join(dir, lockName(id)), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("can't make the drive lock: %w", err)
	}
	if err := lockFile(f); err != nil {
		_ = f.Close()
		if errors.Is(err, ErrBusy) {
			return nil, fmt.Errorf("%s: %w", d.Root, err)
		}
		return nil, fmt.Errorf("can't lock the drive: %w", err)
	}
	return func() {
		unlockFile(f)
		_ = f.Close()
	}, nil
}
