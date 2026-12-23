package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/drive"
	"github.com/moon127/brennan-toolkit/internal/encode"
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
	if err := runEject(context.Background(), drv, &out, io.Discard); err != nil || len(*got) != 1 ||
		!strings.Contains(out.String(), "removed 1 hidden item") || !strings.Contains(out.String(), "Ejected") {
		t.Errorf("%v %q\n%s", err, *got, out.String())
	}
	if _, err := os.Stat(filepath.Join(drv, "hardfi", "music", "Dido   No Angel", "Hunter.mp3")); err != nil {
		t.Error("music removed")
	}
	// Not a JB7 drive: refused, as for add.
	addEnv.openDrive = func(string, device.Profile) (*drive.Drive, error) { return nil, drive.ErrNoMusicDir }
	if err := runEject(context.Background(), drv, &out, io.Discard); err == nil || len(*got) != 1 {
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
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs Unix permissions")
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

// A drive another run is using is left alone: add and eject both stop.
func TestDriveBusy(t *testing.T) {
	lib, p := addLibrary(t)
	fakeEnv(t, p)
	drv := fakeDrive(t, 1<<30)
	got := ejects(t, nil)
	addEnv.lock = func(*drive.Drive) (func(), error) { return nil, drive.ErrBusy }
	if _, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true}, ""); !errors.Is(err, drive.ErrBusy) {
		t.Errorf("add: %v", err)
	}
	if out, err := addRun(t, []string{lib}, addFlags{to: drv, dryRun: true}, ""); err != nil {
		t.Errorf("a dry run needs no lock: %v\n%s", err, out)
	}
	if err := runEject(context.Background(), drv, io.Discard, io.Discard); !errors.Is(err, drive.ErrBusy) || len(*got) != 0 {
		t.Errorf("eject: %v", err)
	}
	if entries, _ := os.ReadDir(filepath.Join(drv, "hardfi", "music")); len(entries) != 0 {
		t.Errorf("written while busy: %v", entries)
	}
}

// locks counts locks taken and freed.
type locks struct{ taken, freed int }

func (l *locks) fake(t *testing.T) {
	t.Helper()
	addEnv.lock = func(*drive.Drive) (func(), error) {
		l.taken++
		return func() { l.freed++ }, nil
	}
}

// Every run that takes the lock frees it, after ejecting; a dry run takes none.
func TestLockFreed(t *testing.T) {
	lib, p := addLibrary(t)
	fakeEnv(t, p)
	drv := fakeDrive(t, 1<<30)
	var l locks
	l.fake(t)
	var order []string
	addEnv.eject = func(context.Context, *drive.Drive) error {
		order = append(order, fmt.Sprintf("eject (freed %d)", l.freed))
		return nil
	}
	if _, err := addRun(t, []string{lib}, addFlags{to: drv, dryRun: true}, ""); err != nil || l.taken != 0 {
		t.Errorf("dry run: %v, %d taken", err, l.taken)
	}
	if _, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true, eject: true}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true, eject: true}, ""); err != nil { // nothing to add
		t.Fatal(err)
	}
	if err := runEject(context.Background(), drv, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if l.taken != 3 || l.freed != 3 || strings.Join(order, "|") != "eject (freed 0)|eject (freed 1)|eject (freed 2)" {
		t.Errorf("%+v %q", l, order)
	}
}

// A lock that can't be made (not busy) is a warning: the run goes on.
func TestLockFails(t *testing.T) {
	lib, p := addLibrary(t)
	fakeEnv(t, p)
	drv := fakeDrive(t, 1<<30)
	got := ejects(t, nil)
	addEnv.lock = func(*drive.Drive) (func(), error) { return nil, errors.New("can't lock the drive: no locks available") }
	var out, errOut bytes.Buffer
	err := runAdd(context.Background(), []string{lib}, addFlags{to: drv, yes: true}, strings.NewReader(""), &out, &errOut)
	if err != nil || !strings.Contains(errOut.String(), "Warning: can't lock the drive: no locks available. Going on without it") ||
		!strings.Contains(out.String(), "Done: 1 album folder added") {
		t.Errorf("%v\n%s\n%s", err, out.String(), errOut.String())
	}
	errOut.Reset()
	if err := runEject(context.Background(), drv, io.Discard, &errOut); err != nil || len(*got) != 1 || !strings.Contains(errOut.String(), "Warning") {
		t.Errorf("%v %q %s", err, *got, errOut.String())
	}
}

// Free space is read again once the drive is locked.
func TestFreeSpaceAfterLock(t *testing.T) {
	lib, p := addLibrary(t)
	fakeEnv(t, p)
	drv := fakeDrive(t, 1<<30)
	addEnv.driveFree = func(*drive.Drive) (uint64, error) { return 10, nil }
	if _, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true}, ""); err == nil || !strings.Contains(err.Error(), "not enough space") {
		t.Errorf("%v", err)
	}
}

// The next album is converted while one is written, and its messages wait
// for its turn.
func TestAddConvertsAhead(t *testing.T) {
	lib := convertLibrary(t)
	makeFiles(t, lib, "Cher/Believe/01 Believe.flac")
	drv := fakeDrive(t, 1<<30)
	first := filepath.Join(drv, "hardfi", "music", "Bjork   Homogenic")
	var firstThere bool // when the second album's conversion began
	conv := &fakeConverter{before: func(_ context.Context, j encode.Job) {
		if filepath.Base(j.Source) == "01 Believe.flac" {
			_, err := os.Stat(first)
			firstThere = err == nil
		}
	}}
	addEnv.converter = func(string, library.Prober) converter { return conv }
	// The pause between tracks makes writing the first album take a while.
	out, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true, pause: 300 * time.Millisecond}, "")
	if err != nil || firstThere {
		t.Fatalf("%v; the first album was already written when the second began converting: %v\n%s", err, firstThere, out)
	}
	// The output reads as if one album were done after the other.
	want := []string{"[1/2] Bjork   Homogenic", "converting 1 track", "converted 1/1  01 Hunter.flac", "1/2  Hunter.mp3",
		"2/2  Joga.mp3", "[2/2] ", "converting 1 track", "converted 1/1  01 Believe.flac", "1/1  ", "Done: 2 album folders added"}
	rest := out
	for _, w := range want {
		i := strings.Index(rest, w)
		if i < 0 {
			t.Fatalf("missing %q, in order, in:\n%s", w, out)
		}
		rest = rest[i+len(w):]
	}
}

// Converting ahead needs room for two albums' temporary files: an album that
// couldn't be converted alongside the last one is tried again on its own.
func TestAddConvertsAgainInItsTurn(t *testing.T) {
	lib := convertLibrary(t)
	makeFiles(t, lib, "Cher/Believe/01 Believe.flac")
	drv := fakeDrive(t, 1<<30)
	tries := 0
	conv := &fakeConverter{before: func(_ context.Context, j encode.Job) {
		if filepath.Base(j.Source) == "01 Believe.flac" {
			tries++
		}
	}}
	conv.failOn = "01 Believe.flac"
	addEnv.converter = func(string, library.Prober) converter {
		return &onceFailing{fakeConverter: conv}
	}
	out, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true}, "")
	if err != nil || tries != 2 || !strings.Contains(out, "trying again, now the last album's temporary files are gone") ||
		!strings.Contains(out, "Done: 2 album folders added") {
		t.Errorf("%v, %d tries\n%s", err, tries, out)
	}
}

// onceFailing fails its failOn track the first time only.
type onceFailing struct {
	*fakeConverter
	failed bool
}

func (o *onceFailing) All(ctx context.Context, jobs []encode.Job, n int, done func(int, int64)) ([]int64, error) {
	if !o.failed {
		for _, j := range jobs {
			if filepath.Base(j.Source) == o.failOn {
				o.failed = true
				return o.fakeConverter.All(ctx, jobs, n, done)
			}
		}
	}
	saved := o.failOn
	o.failOn = ""
	defer func() { o.failOn = saved }()
	return o.fakeConverter.All(ctx, jobs, n, done)
}

// A crash while converting ahead is that album's failure, not the run's.
func TestAddConvertPanics(t *testing.T) {
	lib := convertLibrary(t)
	makeFiles(t, lib, "Cher/Believe/01 Believe.flac")
	drv := fakeDrive(t, 1<<30)
	conv := &fakeConverter{before: func(_ context.Context, j encode.Job) {
		if filepath.Base(j.Source) == "01 Believe.flac" {
			panic("boom")
		}
	}}
	addEnv.converter = func(string, library.Prober) converter { return conv }
	out, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true}, "")
	if err == nil || err.Error() != "1 album folder couldn't be converted" || !strings.Contains(out, "converting failed unexpectedly: boom") ||
		!strings.Contains(out, "Done: 1 album folder added") {
		t.Errorf("%v\n%s", err, out)
	}
}

// When the run stops while the next album is being converted, that
// conversion is stopped and its temporary folder removed.
func TestAddDiscardsTheNextAlbum(t *testing.T) {
	lib := convertLibrary(t)
	makeFiles(t, lib, "Cher/Believe/01 Believe.flac")
	drv := fakeDrive(t, 1<<30)
	var stages []string
	staging := addEnv.staging
	addEnv.staging = func() (string, error) {
		dir, err := staging()
		stages = append(stages, dir)
		return dir, err
	}
	// The first album is too big once converted, which stops the run; the
	// second is converting meanwhile, until it's stopped.
	conv := &fakeConverter{size: 2 << 30, before: func(ctx context.Context, j encode.Job) {
		if filepath.Base(j.Source) == "01 Believe.flac" {
			<-ctx.Done()
		}
	}}
	addEnv.converter = func(string, library.Prober) converter { return conv }
	out, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true}, "")
	if err == nil || !strings.Contains(err.Error(), "not enough space on the drive once converted") || len(stages) != 2 {
		t.Fatalf("%v %q\n%s", err, stages, out)
	}
	for _, s := range stages {
		if _, err := os.Stat(s); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s left: %v", s, err)
		}
	}
	if strings.Contains(out, "[2/2]") || strings.Contains(out, "01 Believe.flac") {
		t.Errorf("the second album's messages shown:\n%s", out)
	}
}

// Stopped after the next album has finished converting: its folder is removed.
func TestAddDiscardsAConvertedNextAlbum(t *testing.T) {
	lib := convertLibrary(t)
	makeFiles(t, lib, "Cher/Believe/01 Believe.flac")
	drv := fakeDrive(t, 1<<30)
	var mu sync.Mutex
	var stages []string
	staging := addEnv.staging
	addEnv.staging = func() (string, error) {
		dir, err := staging()
		mu.Lock()
		stages = append(stages, dir)
		mu.Unlock()
		return dir, err
	}
	addEnv.converter = func(string, library.Prober) converter { return &fakeConverter{} }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out bytes.Buffer
	w := writerFunc(func(b []byte) (int, error) {
		out.Write(b)
		if strings.Contains(string(b), "1/2  Hunter.mp3") {
			// The first album is being written: wait for the second to be
			// converted, then stop.
			for range 500 {
				mu.Lock()
				n := len(stages)
				var last string
				if n == 2 {
					last = stages[1]
				}
				mu.Unlock()
				if entries, _ := os.ReadDir(last); n == 2 && len(entries) > 0 {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			cancel()
		}
		return len(b), nil
	})
	err := runAdd(ctx, []string{lib}, addFlags{to: drv, yes: true, pause: 100 * time.Millisecond}, strings.NewReader(""), w, io.Discard)
	if !errors.Is(err, context.Canceled) || len(stages) != 2 {
		t.Fatalf("%v %q\n%s", err, stages, out.String())
	}
	for _, s := range stages {
		if _, err := os.Stat(s); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s left: %v", s, err)
		}
	}
}

// --suffix goes on each album folder's name, unless the source folder has its own.
func TestAddSuffix(t *testing.T) {
	lib, p := addLibrary(t)
	fakeEnv(t, p)
	drv := fakeDrive(t, 1<<30)
	out, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true, suffix: " [DL] "}, "")
	if names := strings.Join(listAlbum(t, filepath.Join(drv, "hardfi", "music")), "|"); err != nil || names != "Dido   No Angel [DL]" {
		t.Errorf("%v: %s\n%s", err, names, out)
	}
	// Again without --suffix: it's already there.
	if out, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true}, ""); err != nil || !strings.Contains(out, "Nothing to add.") {
		t.Errorf("again without the suffix: %v\n%s", err, out)
	}
	// A VinylStudio folder with its own suffix keeps it.
	vs := t.TempDir()
	makeFiles(t, vs, "Garbage   Version 2.0 [CD]/01 Temptation Waits.mp3")
	drv = fakeDrive(t, 1<<30)
	out, err = addRun(t, []string{vs}, addFlags{to: drv, yes: true, suffix: "[DL]"}, "")
	if names := strings.Join(listAlbum(t, filepath.Join(drv, "hardfi", "music")), "|"); err != nil || names != "Garbage   Version 2.0 [CD]" {
		t.Errorf("%v: %s\n%s", err, names, out)
	}
	// Text without brackets gets them, so it's read back as a suffix.
	for in, want := range map[string]string{"DL": "[DL]", " CD3 ": "[CD3]", "[DL": "[DL]", "[DL] [2024]": "[DL] [2024]",
		"my_dl": "[my_dl]", "  ": "", "[]": ""} {
		if got, err := folderSuffix(device.JB7(), in); err != nil || got != want {
			t.Errorf("folderSuffix(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"?*", "\u00a0/", "[?*]"} {
		if _, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true, suffix: bad}, ""); err == nil ||
			!strings.Contains(err.Error(), "has nothing the Brennan JB7 can show in a folder name: use plain letters") {
			t.Errorf("%q: %v", bad, err)
		}
	}
}
