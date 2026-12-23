package drive

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moon127/brennan-toolkit/internal/device"
)

func TestLock(t *testing.T) {
	locks := t.TempDir()
	old := lockDir
	t.Cleanup(func() { lockDir = old })
	lockDir = func() (string, error) { return filepath.Join(locks, "made"), nil }
	root := t.TempDir()
	p := device.JB7()
	d := &Drive{Root: root, Music: root, Profile: p}

	unlock, err := d.Lock()
	if err != nil {
		t.Fatal(err)
	}
	// The same drive, by another path: busy, naming the drive.
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	other := &Drive{Root: sub, Music: sub, Profile: p}
	if _, err := other.Lock(); !errors.Is(err, ErrBusy) || !strings.HasPrefix(err.Error(), sub+": ") {
		t.Errorf("second lock: %v", err)
	}
	// Another process: busy too.
	cmd := exec.Command(os.Args[0], "-test.run=^TestLockHelper$") //nolint:gosec // the test binary itself
	cmd.Env = append(os.Environ(), "LOCK_HELPER_DIR="+filepath.Join(locks, "made"), "LOCK_HELPER_DRIVE="+sub)
	if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "helper: busy") {
		t.Errorf("another process: %v\n%s", err, out)
	}
	unlock()
	unlock2, err := other.Lock()
	if err != nil {
		t.Fatalf("after unlocking: %v", err)
	}
	unlock2()

	// Failures to make the lock say why.
	d.Music = filepath.Join(root, "missing")
	if _, err := d.Lock(); err == nil || !strings.Contains(err.Error(), "can't read the drive") {
		t.Errorf("%v", err)
	}
	d.Music = root
	lockDir = func() (string, error) { return "", errors.New("no home") }
	if _, err := d.Lock(); err == nil || !strings.Contains(err.Error(), "no home") {
		t.Errorf("%v", err)
	}
	file := filepath.Join(locks, "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	lockDir = func() (string, error) { return filepath.Join(file, "sub"), nil }
	if _, err := d.Lock(); err == nil || !strings.Contains(err.Error(), "can't make a folder") {
		t.Errorf("%v", err)
	}
	lockDir = func() (string, error) { return locks, nil }
	if err := os.Mkdir(filepath.Join(locks, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	old2 := lockName
	t.Cleanup(func() { lockName = old2 })
	lockName = func(string) string { return "x" } // a folder: can't be opened as the lock
	if _, err := d.Lock(); err == nil || !strings.Contains(err.Error(), "can't make the drive lock") || errors.Is(err, ErrBusy) {
		t.Errorf("%v", err)
	}
	if dir, err := old(); err != nil || !strings.HasSuffix(dir, filepath.Join("Brennan Toolkit", "locks")) {
		t.Errorf("%q %v", dir, err)
	}
}

// TestLockHelper is run by TestLock as another process.
func TestLockHelper(t *testing.T) {
	dir, drv := os.Getenv("LOCK_HELPER_DIR"), os.Getenv("LOCK_HELPER_DRIVE")
	if dir == "" {
		t.Skip("run by TestLock")
	}
	lockDir = func() (string, error) { return dir, nil }
	_, err := (&Drive{Root: drv, Music: drv}).Lock()
	if errors.Is(err, ErrBusy) {
		fmt.Println("helper: busy")
		return
	}
	t.Fatalf("not busy: %v", err)
}
