package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/drive"
	"github.com/moon127/brennan-toolkit/internal/library"
)

// ejects records ejects, failing with err.
func ejects(t *testing.T, err error) *[]string {
	t.Helper()
	var got []string
	addEnv.eject = func(_ context.Context, d *drive.Drive) error {
		got = append(got, d.Root)
		return err
	}
	return &got
}

func TestAddTidiesAndEjects(t *testing.T) {
	lib, p := addLibrary(t)
	fakeEnv(t, p)
	drv := fakeDrive(t, 1<<30)
	makeFiles(t, drv, ".DS_Store", ".fseventsd/x", ".Trashes/501/song.mp3", ".Trashes/501/._song.mp3")
	appleDouble(t, filepath.Join(drv, "hardfi", "music", "._Old   Album"))
	appleDouble(t, filepath.Join(drv, ".Trashes", "501", "._song.mp3"))
	got := ejects(t, nil)
	out, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true, eject: true}, "")
	if err != nil || len(*got) != 1 || (*got)[0] != drv {
		t.Fatalf("%v %q\n%s", err, *got, out)
	}
	for _, want := range []string{"Tidied up: removed 3 hidden items your computer left",
		"The drive's Trash holds 1 deleted file, taking up space on it. To free it, plug the drive in again",
		"Ejected: you can unplug the drive.\nThen, on the Brennan JB7: USB Functions > Restore Music."} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Eject the drive before") {
		t.Error(out)
	}
	if _, err := os.Stat(filepath.Join(drv, ".DS_Store")); err == nil {
		t.Error(".DS_Store left")
	}

	// Nothing to add: still ejected, as asked, with no Restore Music.
	out, err = addRun(t, []string{lib}, addFlags{to: drv, yes: true, eject: true}, "")
	if err != nil || len(*got) != 2 || !strings.Contains(out, "Nothing to add.") || strings.Contains(out, "Restore Music") {
		t.Errorf("%v %q\n%s", err, *got, out)
	}
	// A dry run never ejects, and says so.
	if out, err = addRun(t, []string{lib}, addFlags{to: drv, dryRun: true, eject: true, existing: "replace"}, ""); err != nil ||
		len(*got) != 2 || !strings.Contains(out, "A dry run doesn't eject the drive.") {
		t.Errorf("%v %q\n%s", err, *got, out)
	}
}

func TestAddEjectFails(t *testing.T) {
	lib, p := addLibrary(t)
	fakeEnv(t, p)
	drv := fakeDrive(t, 1<<30)
	ejects(t, errors.New("Volume JB7STICK on disk4s1 failed to eject"))
	out, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true, eject: true}, "")
	if err == nil || !strings.Contains(err.Error(), "couldn't eject "+drv+": Volume JB7STICK on disk4s1 failed to eject. Close") ||
		!strings.Contains(out, "Done: 1 album folder added") || !strings.Contains(out, "Restore Music") {
		t.Errorf("%v\n%s", err, out)
	}
}

func TestEjectCmd(t *testing.T) {
	drv := fakeDrive(t, 1<<30)
	makeFiles(t, drv, "hardfi/music/Dido   No Angel/Hunter.mp3")
	appleDouble(t, filepath.Join(drv, "hardfi", "music", "Dido   No Angel", "._Hunter.mp3"))
	got := ejects(t, nil)
	var out bytes.Buffer
	if err := runEject(context.Background(), drv, &out); err != nil || len(*got) != 1 ||
		!strings.Contains(out.String(), "removed 1 hidden item") || !strings.Contains(out.String(), "Ejected") {
		t.Errorf("%v %q\n%s", err, *got, out.String())
	}
	if _, err := os.Stat(filepath.Join(drv, "hardfi", "music", "Dido   No Angel", "Hunter.mp3")); err != nil {
		t.Error("music removed")
	}
	// Not a JB7 drive: refused, as for add.
	addEnv.openDrive = func(string, device.Profile) (*drive.Drive, error) { return nil, drive.ErrNoMusicDir }
	if err := runEject(context.Background(), drv, &out); err == nil || len(*got) != 1 {
		t.Errorf("%v %q", err, *got)
	}
	// Through the command line.
	addEnv.openDrive = func(string, device.Profile) (*drive.Drive, error) {
		return &drive.Drive{Root: drv, Music: device.JB7().MusicPath(drv), Profile: device.JB7()}, nil
	}
	code, stdout, _ := run(t, []string{"eject", drv}, nil)
	if code != 0 || !strings.Contains(stdout, "Ejected") {
		t.Errorf("%d %s", code, stdout)
	}
}

// Failures to tidy are harmless, so they're mentioned, not errors.
func TestTidyFailed(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root ignores permissions")
	}
	drv := fakeDrive(t, 1<<30)
	makeFiles(t, drv, "hardfi/music/A   B/.DS_Store")
	dir := filepath.Join(drv, "hardfi", "music", "A   B")
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	var out strings.Builder
	tidy(func(f string, a ...any) { fmt.Fprintf(&out, f, a...) },
		&drive.Drive{Root: drv, Music: device.JB7().MusicPath(drv), Profile: device.JB7()}, false)
	if !strings.Contains(out.String(), "couldn't remove hardfi/music/A   B/.DS_Store") {
		t.Error(out.String())
	}
	// A drive gone read-only lists a few, not hundreds.
	for i := range 8 {
		makeFiles(t, drv, fmt.Sprintf("hardfi/music/C   D/x%d/Thumbs.db", i))
	}
	for i := range 8 {
		_ = os.Chmod(filepath.Join(drv, "hardfi", "music", "C   D", fmt.Sprintf("x%d", i)), 0o555)
		t.Cleanup(func() { _ = os.Chmod(filepath.Join(drv, "hardfi", "music", "C   D", fmt.Sprintf("x%d", i)), 0o755) })
	}
	out.Reset()
	makeFiles(t, drv, ".Trashes/501/song.mp3")
	tidy(func(f string, a ...any) { fmt.Fprintf(&out, f, a...) },
		&drive.Drive{Root: drv, Music: device.JB7().MusicPath(drv), Profile: device.JB7()}, false)
	if strings.Count(out.String(), "couldn't remove") != 5 || !strings.Contains(out.String(), "  and 4 more\n") ||
		!strings.Contains(out.String(), "empty the Trash before ejecting") {
		t.Error(out.String())
	}
}

func appleDouble(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte{0, 5, 0x16, 7, 0, 2, 0, 0}, 0o644); err != nil {
		t.Fatal(err)
	}
}

// Albums that couldn't be converted leave the drive complete, so it's still
// ejected; any other error isn't, so it's said why not.
func TestAddEjectAfterErrors(t *testing.T) {
	lib := convertLibrary(t)
	makeFiles(t, lib, "Cher/Believe/01 Believe.flac")
	drv := fakeDrive(t, 1<<30)
	got := ejects(t, nil)
	addEnv.converter = func(string, library.Prober) converter { return &fakeConverter{failOn: "01 Hunter.flac"} }
	out, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true, eject: true}, "")
	if err == nil || err.Error() != "1 album folder couldn't be converted" || len(*got) != 1 || !strings.Contains(out, "Restore Music") {
		t.Errorf("%v %q\n%s", err, *got, out)
	}

	drv = fakeDrive(t, 1<<30)
	got = ejects(t, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	addEnv.converter = func(string, library.Prober) converter {
		return &fakeConverter{cancel: cancel, err: errors.New("ffmpeg: exit status 255")}
	}
	var o bytes.Buffer
	err = runAdd(ctx, []string{lib}, addFlags{to: drv, yes: true, eject: true}, strings.NewReader(""), &o, io.Discard)
	if !errors.Is(err, context.Canceled) || len(*got) != 0 || !strings.Contains(o.String(), "Not ejected, because of the error below.") ||
		strings.Contains(o.String(), "Restore Music") {
		t.Errorf("%v %q\n%s", err, *got, o.String())
	}
}
