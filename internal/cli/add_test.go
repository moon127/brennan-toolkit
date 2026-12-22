package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/drive"
	"github.com/moon127/brennan-toolkit/internal/probe"
)

// fakeDrive makes a JB7 drive in a temp folder and has add open it as FAT,
// with free bytes free and the given warnings.
func fakeDrive(t *testing.T, free uint64, warnings ...string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "hardfi", "music"), 0o755); err != nil {
		t.Fatal(err)
	}
	orig := addEnv
	t.Cleanup(func() { addEnv = orig })
	addEnv.openDrive = func(path string, p device.Profile) (*drive.Drive, error) {
		if path != root {
			return nil, fmt.Errorf("opened %s, not the drive", path)
		}
		return &drive.Drive{Root: root, Music: p.MusicPath(root), Format: "msdos", Free: free, Profile: p,
			Warnings: warnings}, nil
	}
	addEnv.interactive = func(io.Reader) bool { return false }
	return root
}

// addLibrary: an album that can go, one already on the drive, and one that
// needs converting.
func addLibrary(t *testing.T) (string, fakeProber) {
	t.Helper()
	root := t.TempDir()
	makeFiles(t, root,
		"Dido/No Angel/01 Here With Me.mp3", "Dido/No Angel/02 Hunter.mp3", "Dido/No Angel/03 intro.mp3",
		"Abba/Gold/01 SOS.flac",
	)
	return root, fakeProber{infos: map[string]probe.Info{
		"01 Here With Me.mp3": {Codec: "mp3", Tags: probe.Tags{Title: "Here With Me", Artist: "Dido", Album: "No Angel", Track: 1, Year: 1999}},
		"01 SOS.flac":         {Codec: "flac"},
	}}
}

func addRun(t *testing.T, args []string, f addFlags, stdin string) (string, error) {
	t.Helper()
	var out, errOut bytes.Buffer
	err := runAdd(context.Background(), args, f, strings.NewReader(stdin), &out, &errOut)
	return out.String(), err
}

func listAlbum(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestAddDryRun(t *testing.T) {
	lib, p := addLibrary(t)
	fakeEnv(t, p)
	drv := fakeDrive(t, 1<<30, "/x/hardfi has a date (2026-01-01), so a computer may have made it, not the player")
	out, err := addRun(t, []string{lib}, addFlags{to: drv, dryRun: true, existing: "skip", kind: "auto"}, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Warning: /x/hardfi has a date",
		"To add: 1 album folder, 3 tracks",
		"  Dido   No Angel  (3 tracks)",
		"Not added:\n  Abba - Gold: has 1 FLAC track, which needs converting",
		"Dry run: nothing was written",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if names := listAlbum(t, filepath.Join(drv, "hardfi", "music")); len(names) != 0 {
		t.Errorf("dry run wrote %q", names)
	}
}

func TestAddWrites(t *testing.T) {
	lib, p := addLibrary(t)
	fakeEnv(t, p)
	drv := fakeDrive(t, 1<<30)
	out, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true, existing: "skip", kind: "auto"}, "")
	if err != nil {
		t.Fatal(err)
	}
	album := filepath.Join(drv, "hardfi", "music", "Dido   No Angel")
	got := strings.Join(listAlbum(t, album), "|")
	if got != "03 intro.mp3|Here With Me.mp3|Hunter.mp3|id" {
		t.Errorf("album holds %s", got)
	}
	id, _ := os.ReadFile(filepath.Join(album, "id"))
	if !strings.HasPrefix(string(id), "Dido / No Angel\r\r\n1999\r\r\n") {
		t.Errorf("id = %q", id)
	}
	for _, want := range []string{"[1/1] Dido   No Angel", "  1/3  Here With Me.mp3", "  3/3  03 intro.mp3",
		"Done: 1 album folder added (3 tracks, ", "USB Functions > Restore Music"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}

	// Again: it's there now, so it's left alone, and there's nothing to add.
	out, err = addRun(t, []string{lib}, addFlags{to: drv, yes: true, existing: "skip", kind: "auto"}, "")
	if err != nil || !strings.Contains(out, "Already on the drive (left as they are") || !strings.Contains(out, "Nothing to add.") {
		t.Errorf("second add: %v\n%s", err, out)
	}

	// Replace: deleted and written again.
	stale := filepath.Join(album, "Stale.mp3")
	if err := os.WriteFile(stale, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = addRun(t, []string{lib}, addFlags{to: drv, yes: true, existing: "replace", kind: "auto"}, "")
	if err != nil || !strings.Contains(out, "(replaces the copy on the drive)") || !strings.Contains(out, "0 album folders added, 1 replaced") {
		t.Errorf("replace: %v\n%s", err, out)
	}
	if _, err := os.Stat(stale); err == nil {
		t.Error("replace kept a file from the old copy")
	}

	// Stop: refuses.
	if _, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true, existing: "stop", kind: "auto"}, ""); err == nil ||
		!strings.Contains(err.Error(), "already on the drive (--existing stop)") {
		t.Errorf("stop: %v", err)
	}
}

func TestAddAsks(t *testing.T) {
	lib, p := addLibrary(t)
	fakeEnv(t, p)
	drv := fakeDrive(t, 1<<30)
	music := filepath.Join(drv, "hardfi", "music")
	f := addFlags{to: drv, existing: "skip", kind: "auto"}
	if _, err := addRun(t, []string{lib}, f, "y\n"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Errorf("no terminal, no --yes: %v", err)
	}
	addEnv.interactive = func(io.Reader) bool { return true }
	out, err := addRun(t, []string{lib}, f, "n\n")
	if err != nil || !strings.Contains(out, "Write 1 album folder to "+drv+"? [y/N] Nothing was written.") {
		t.Errorf("answered no: %v\n%s", err, out)
	}
	if len(listAlbum(t, music)) != 0 {
		t.Error("wrote after a no")
	}
	if _, err := addRun(t, []string{lib}, f, ""); err != nil || len(listAlbum(t, music)) != 0 {
		t.Errorf("no answer at all: %v", err)
	}
	if _, err := addRun(t, []string{lib}, f, " Yes \n"); err != nil || len(listAlbum(t, music)) != 1 {
		t.Errorf("answered yes: %v", err)
	}
}

func TestAddErrors(t *testing.T) {
	lib, p := addLibrary(t)
	fakeEnv(t, p)
	drv := fakeDrive(t, 1<<30)
	ok := addFlags{to: drv, yes: true, existing: "skip", kind: "auto"}
	file := filepath.Join(t.TempDir(), "f")
	makeFiles(t, filepath.Dir(file), "f")
	for _, tt := range []struct {
		name string
		args []string
		f    func(addFlags) addFlags
		want string
	}{
		{"no drive", []string{lib}, func(f addFlags) addFlags { f.to = ""; return f }, "with --to"},
		{"bad --existing", []string{lib}, func(f addFlags) addFlags { f.existing = "merge"; return f }, `--existing "merge"`},
		{"bad --kind", []string{lib}, func(f addFlags) addFlags { f.kind = "x"; return f }, `--kind "x"`},
		{"negative pause", []string{lib}, func(f addFlags) addFlags { f.pause = -time.Second; return f }, "--pause -1s"},
		{"missing source", []string{filepath.Join(lib, "nope")}, nil, "can't open"},
		{"source is a file", []string{file}, nil, "isn't a folder"},
		{"source on the drive", []string{filepath.Join(drv, "hardfi", "music")}, nil, "on the drive you're adding to"},
		{"source holds the drive's albums", []string{drv}, nil, "on the drive you're adding to"},
	} {
		f := ok
		if tt.f != nil {
			f = tt.f(f)
		}
		if _, err := addRun(t, tt.args, f, ""); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v, want %q", tt.name, err, tt.want)
		}
	}
}

func TestAddDriveErrors(t *testing.T) {
	lib, p := addLibrary(t)
	fakeEnv(t, p)
	fakeDrive(t, 1<<30)
	for err, want := range map[error]string{
		fmt.Errorf("x: %w", drive.ErrNoMusicDir):      "USB Functions > Backup Music",
		fmt.Errorf("x is exfat: %w", drive.ErrNotFAT): `x is exfat: drive isn't FAT32.` + "\n" + `The Brennan JB7 needs a drive formatted as FAT32 (on a Mac, "MS-DOS (FAT)")`,
		errors.New("boom"):                            "can't use /v: boom",
	} {
		addEnv.openDrive = func(string, device.Profile) (*drive.Drive, error) { return nil, err }
		if _, got := addRun(t, []string{lib}, addFlags{to: "/v", yes: true, existing: "skip", kind: "auto"}, ""); got == nil ||
			!strings.Contains(got.Error(), want) {
			t.Errorf("%v: %v, want %q", err, got, want)
		}
	}
}

func TestAddNotEnoughSpace(t *testing.T) {
	lib, p := addLibrary(t)
	fakeEnv(t, p)
	drv := fakeDrive(t, 10)
	if _, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true, existing: "skip", kind: "auto"}, ""); err == nil ||
		!strings.Contains(err.Error(), "not enough space") {
		t.Errorf("err = %v", err)
	}
}

func TestAddNothingToAdd(t *testing.T) {
	root := t.TempDir()
	makeFiles(t, root, "Abba/Gold/01 SOS.flac")
	fakeEnv(t, fakeProber{infos: map[string]probe.Info{"01 SOS.flac": {Codec: "flac"}}})
	drv := fakeDrive(t, 1<<30)
	out, err := addRun(t, []string{root}, addFlags{to: drv, yes: true, existing: "skip", kind: "auto"}, "")
	if err != nil || !strings.Contains(out, "Nothing to add.") {
		t.Errorf("%v\n%s", err, out)
	}
}

func TestAddFFmpegMissing(t *testing.T) {
	lib, p := addLibrary(t)
	fakeEnv(t, p)
	drv := fakeDrive(t, 1<<30)
	env.check = func(context.Context, string) error { return errors.New("exec format error") }
	if _, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true, existing: "skip", kind: "auto"}, ""); err == nil ||
		!strings.Contains(err.Error(), "won't run") {
		t.Errorf("err = %v", err)
	}
}

// Ctrl-C while writing removes the unfinished album and says so.
func TestAddCancelled(t *testing.T) {
	lib, p := addLibrary(t)
	fakeEnv(t, p)
	drv := fakeDrive(t, 1<<30)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out bytes.Buffer
	w := writerFunc(func(b []byte) (int, error) {
		if strings.Contains(string(b), "1/3") {
			cancel()
		}
		return out.Write(b)
	})
	err := runAdd(ctx, []string{lib}, addFlags{to: drv, yes: true, existing: "skip", kind: "auto", pause: time.Hour},
		strings.NewReader(""), w, io.Discard)
	if !errors.Is(err, context.Canceled) || !strings.Contains(out.String(), "Stopped: the album being written was removed") {
		t.Errorf("err = %v\n%s", err, out.String())
	}
	if names := listAlbum(t, filepath.Join(drv, "hardfi", "music")); len(names) != 0 {
		t.Errorf("left %q", names)
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(b []byte) (int, error) { return f(b) }

// A track that vanishes after the scan fails its album, which is removed.
func TestAddWriteFails(t *testing.T) {
	lib, p := addLibrary(t)
	fakeEnv(t, p)
	drv := fakeDrive(t, 1<<30)
	var out bytes.Buffer
	w := writerFunc(func(b []byte) (int, error) {
		if strings.Contains(string(b), "[1/1]") {
			_ = os.Remove(filepath.Join(lib, "Dido", "No Angel", "02 Hunter.mp3"))
		}
		return out.Write(b)
	})
	err := runAdd(context.Background(), []string{lib}, addFlags{to: drv, yes: true, existing: "skip", kind: "auto"},
		strings.NewReader(""), w, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "couldn't add Dido   No Angel (the drive is as it was before this album)") {
		t.Errorf("err = %v", err)
	}
	if names := listAlbum(t, filepath.Join(drv, "hardfi", "music")); len(names) != 0 {
		t.Errorf("left %q", names)
	}
}

func TestAddThroughRun(t *testing.T) {
	lib, p := addLibrary(t)
	fakeEnv(t, p)
	drv := fakeDrive(t, 1<<30)
	code, out, errOut := run(t, []string{"add", lib, "--to", drv, "--dry-run"}, nil)
	if code != 0 || !strings.Contains(out, "Dry run") {
		t.Errorf("code %d\n%s\n%s", code, out, errOut)
	}
	if code, _, errOut := run(t, []string{"add", lib}, nil); code != 1 || !strings.Contains(errOut, "--to") {
		t.Errorf("no --to: code %d, %s", code, errOut)
	}
	if code, out, _ := run(t, []string{"add", "--help"}, nil); code != 0 || !strings.Contains(out, "Restore Music") {
		t.Errorf("help: code %d\n%s", code, out)
	}
}

func TestWithin(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{
		dir: true, sub: true, filepath.Join(dir, "A"): true,
		filepath.Dir(dir): false, dir + "x": false, t.TempDir(): false,
	} {
		if got := within(path, dir); got != want {
			t.Errorf("within(%s, %s) = %v", path, dir, got)
		}
	}
}

func TestInteractive(t *testing.T) {
	if addEnv.interactive(strings.NewReader("")) {
		t.Error("a string reader is a terminal")
	}
	f, err := os.CreateTemp(t.TempDir(), "in")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // test
	if addEnv.interactive(f) {
		t.Error("a file is a terminal")
	}
	_ = f.Close()
	if addEnv.interactive(f) {
		t.Error("a closed file is a terminal")
	}
}

func TestAddStopRefusesBeforeWriting(t *testing.T) {
	lib, p := addLibrary(t)
	makeFiles(t, lib, "Cher/Believe/01 Believe.mp3")
	fakeEnv(t, p)
	drv := fakeDrive(t, 1<<30)
	music := filepath.Join(drv, "hardfi", "music")
	makeFiles(t, music, "Dido   No Angel/Here With Me.mp3", "Dido   No Angel/Hunter.mp3")
	out, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true, existing: "stop", kind: "auto"}, "")
	if err == nil || !strings.Contains(err.Error(), "1 album folder is already on the drive (--existing stop): nothing was written") {
		t.Errorf("err = %v\n%s", err, out)
	}
	if strings.Contains(out, "replaces") || len(listAlbum(t, music)) != 1 {
		t.Errorf("stop wrote or promised to replace:\n%s", out)
	}
}

// A different album with the same folder name isn't "already there": it gets
// a fresh name, and the other is left alone. Next time, it's found under it.
func TestAddSameNameDifferentAlbum(t *testing.T) {
	lib, p := addLibrary(t)
	fakeEnv(t, p)
	drv := fakeDrive(t, 1<<30)
	music := filepath.Join(drv, "hardfi", "music")
	makeFiles(t, music, "Dido   No Angel/Other.mp3")
	if err := os.WriteFile(filepath.Join(music, "Dido   No Angel", "id"), []byte("Dido / Something Else\r\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := addFlags{to: drv, yes: true, existing: "replace", kind: "auto"}
	out, err := addRun(t, []string{lib}, f, "")
	if err != nil || !strings.Contains(out, "Dido   No Angel (2)  (3 tracks)") || strings.Contains(out, "replaces") {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(music, "Dido   No Angel", "Other.mp3")); err != nil {
		t.Error("the other album was touched")
	}
	f.existing = "skip"
	out, err = addRun(t, []string{lib}, f, "")
	if err != nil || !strings.Contains(out, "Already on the drive (left as they are; see --existing):\n  Dido   No Angel (2)") {
		t.Errorf("second run: %v\n%s", err, out)
	}
}

func TestAddPlanNotes(t *testing.T) {
	root := t.TempDir()
	makeFiles(t, root, "Dido/No Angel/Here With Me.mp3", "Dido/No Angel/Hunter.mp3", "Dido/No Angel/Gone.m4p")
	fakeEnv(t, fakeProber{infos: map[string]probe.Info{"Gone.m4p": {Codec: "aac", Protected: true}}})
	drv := fakeDrive(t, 1<<30)
	out, err := addRun(t, []string{root}, addFlags{to: drv, dryRun: true, existing: "skip", kind: "auto"}, "")
	want := "Dido   No Angel  (2 tracks)  (track order guessed: some tracks have no numbers; 1 track left out: copy-protected (DRM))"
	if err != nil || !strings.Contains(out, want) {
		t.Errorf("%v\n%s", err, out)
	}
}

func TestAddStopsBetweenAlbums(t *testing.T) {
	lib, p := addLibrary(t)
	makeFiles(t, lib, "Cher/Believe/01 Believe.mp3")
	fakeEnv(t, p)
	drv := fakeDrive(t, 1<<30)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out bytes.Buffer
	w := writerFunc(func(b []byte) (int, error) {
		if strings.Contains(string(b), "1/1  Believe.mp3") {
			cancel()
		}
		return out.Write(b)
	})
	err := runAdd(ctx, []string{lib}, addFlags{to: drv, yes: true, existing: "skip", kind: "auto"}, strings.NewReader(""), w, io.Discard)
	if !errors.Is(err, context.Canceled) || !strings.Contains(out.String(), "Stopped. Albums added before this are complete.") {
		t.Errorf("err = %v\n%s", err, out.String())
	}
	if names := listAlbum(t, filepath.Join(drv, "hardfi", "music")); strings.Join(names, "|") != "Cher   Believe" {
		t.Errorf("music holds %q", names)
	}
}

// Ctrl-C at the question stops add, without waiting for Return.
func TestAddCancelAtTheQuestion(t *testing.T) {
	lib, p := addLibrary(t)
	fakeEnv(t, p)
	drv := fakeDrive(t, 1<<30)
	addEnv.interactive = func(io.Reader) bool { return true }
	r, w := io.Pipe()
	defer w.Close() //nolint:errcheck // test
	ctx, cancel := context.WithCancel(context.Background())
	var out bytes.Buffer
	prompt := writerFunc(func(b []byte) (int, error) {
		if strings.Contains(string(b), "[y/N]") {
			cancel()
		}
		return out.Write(b)
	})
	err := runAdd(ctx, []string{lib}, addFlags{to: drv, existing: "skip", kind: "auto"}, r, prompt, io.Discard)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}

func TestPauseFlag(t *testing.T) {
	for in, want := range map[string]time.Duration{"0.5": 500 * time.Millisecond, "250ms": 250 * time.Millisecond, "0": 0, "2s": 2 * time.Second} {
		var p pause
		if err := p.Set(in); err != nil || time.Duration(p) != want {
			t.Errorf("Set(%q) = %v, %v", in, time.Duration(p), err)
		}
	}
	for _, in := range []string{"-1", "-1s", "soon"} {
		var p pause
		if err := p.Set(in); err == nil {
			t.Errorf("Set(%q) accepted", in)
		}
	}
	p := pause(time.Second)
	if p.String() != "1s" || p.Type() != "DURATION" {
		t.Errorf("%s %s", p.String(), p.Type())
	}
	code, _, errOut := run(t, []string{"add", "x", "--to", "y", "--pause", "soon"}, nil)
	if code != 1 || !strings.Contains(errOut, "use a time such as 0.5s") {
		t.Errorf("code %d: %s", code, errOut)
	}
}

func TestAddMoreDriveErrors(t *testing.T) {
	lib, p := addLibrary(t)
	fakeEnv(t, p)
	fakeDrive(t, 1<<30)
	for err, want := range map[error]string{
		fmt.Errorf("x (9p): %w", drive.ErrUnknownFormat):          "Run brennan on the computer the drive is plugged into",
		fmt.Errorf("x: %w; give the drive", drive.ErrInsideMusic): "inside the drive's music folder",
		fmt.Errorf("stat: %w", fs.ErrNotExist):                    "is the drive plugged in?",
	} {
		addEnv.openDrive = func(string, device.Profile) (*drive.Drive, error) { return nil, err }
		if _, got := addRun(t, []string{lib}, addFlags{to: "/v", yes: true, existing: "skip", kind: "auto"}, ""); got == nil ||
			!strings.Contains(got.Error(), want) {
			t.Errorf("%v: %v, want %q", err, got, want)
		}
	}
}

func TestInteractiveDevNull(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("NUL isn't a character device to Go on Windows")
	}
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // test
	if addEnv.interactive(f) {
		t.Error("/dev/null counted as a terminal")
	}
}
