package drive

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// Runner runs a program and returns what it printed (both streams).
type Runner func(ctx context.Context, name string, args ...string) ([]byte, error)

// ExecRunner runs programs for real.
func ExecRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput() //nolint:gosec // fixed programs; the path is one argument
}

// Ejector ejects drives the way the OS does (SY-8).
type Ejector struct {
	GOOS string // runtime.GOOS unless set
	Run  Runner // ExecRunner unless set
	// Gone reports whether the drive's top folder has gone (Windows, whose
	// eject doesn't say whether it worked); nil checks the folder. Wait is how
	// long to keep checking.
	Gone func(root string) bool
	Wait time.Duration
	// Mount is the mount point of the volume holding a path (macOS, whose
	// diskutil needs it: the drive's top folder may be a folder on a bigger
	// stick); nil asks the OS.
	Mount func(path string) (string, error)
}

// ErrStillMounted is an eject the OS accepted, after which the drive was still there.
var ErrStillMounted = errors.New("the drive was still there 15 seconds after ejecting it: something may be using it")

// Eject unmounts the drive holding d.Root, so it can be unplugged: macOS's
// diskutil; Linux's udisksctl (unmount, then power off; unmounted is enough
// if the power-off fails); Windows' Eject, as File Explorer does it. Only a
// checked drive (Open) can be ejected, so never the computer's own disk.
func (e Ejector) Eject(ctx context.Context, d *Drive) error {
	goos, run := e.GOOS, e.Run
	if goos == "" {
		goos = runtime.GOOS
	}
	if run == nil {
		run = ExecRunner
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	fail := func(what string, out []byte, err error) error {
		msg := strings.Join(strings.Fields(string(out)), " ") // one line
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("%s: %s", what, msg)
	}
	switch goos {
	case "darwin":
		mount := e.Mount
		if mount == nil {
			mount = volumeOf
		}
		at, err := mount(d.Anchor())
		if err != nil {
			return err
		}
		if out, err := run(ctx, "diskutil", "eject", at); err != nil {
			return fail("diskutil", out, err)
		}
		return nil
	case "linux":
		out, err := run(ctx, "findmnt", "--noheadings", "--output", "SOURCE", "--target", d.Root)
		dev := strings.TrimSpace(string(out))
		if err != nil || !strings.HasPrefix(dev, "/dev/") {
			return fail("findmnt (finding the drive's device)", out, err)
		}
		if out, err := run(ctx, "udisksctl", "unmount", "--block-device", dev); err != nil {
			return fail("udisksctl unmount", out, err)
		}
		_, _ = run(ctx, "udisksctl", "power-off", "--block-device", dev) // unmounted is enough to unplug
		return nil
	case "windows":
		vol, ok := driveLetter(d.Root)
		if !ok {
			return fmt.Errorf("%s isn't on a drive letter, so it can't be ejected here: use File Explorer", d.Root)
		}
		// The verb may run on after it returns, and stop if PowerShell exits,
		// so PowerShell waits (up to 15 s) for the drive to go.
		script := fmt.Sprintf("(New-Object -ComObject Shell.Application).Namespace(17).ParseName('%[1]s').InvokeVerb('Eject'); "+
			"$i = 0; while ((Test-Path '%[1]s\\') -and $i -lt 60) { Start-Sleep -Milliseconds 250; $i++ }", vol)
		if out, err := run(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", script); err != nil {
			return fail("Windows", out, err)
		}
		return e.waitGone(ctx, d.Root)
	}
	return fmt.Errorf("ejecting isn't supported on %s: eject the drive the usual way", goos)
}

// driveLetter is the "E:" a Windows path starts with (not filepath.VolumeName,
// which is Windows-only).
func driveLetter(path string) (string, bool) {
	if len(path) < 2 || path[1] != ':' || !strings.ContainsRune("ABCDEFGHIJKLMNOPQRSTUVWXYZ", rune(strings.ToUpper(path[:1])[0])) {
		return "", false
	}
	return path[:2], true
}

// waitGone: Windows' Eject returns before it's done, and says nothing when it
// fails, so the drive is checked until it's gone.
func (e Ejector) waitGone(ctx context.Context, root string) error {
	gone, wait := e.Gone, e.Wait
	if gone == nil {
		gone = func(root string) bool { _, err := os.Stat(root); return err != nil }
	}
	if wait == 0 {
		wait = 3 * time.Second // after PowerShell's own 15 s wait
	}
	deadline := time.Now().Add(wait)
	for {
		if gone(root) {
			return nil
		}
		if time.Now().After(deadline) {
			return ErrStillMounted
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
}
