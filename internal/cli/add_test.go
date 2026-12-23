package cli

import (
	"bytes"
	"cmp"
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
	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/probe"
	"github.com/moon127/brennan-toolkit/internal/transfer"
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
	addEnv.converter = func(string, library.Prober) converter { return &fakeConverter{} }
	stage := t.TempDir()
	addEnv.staging = func() (string, error) { return os.MkdirTemp(stage, "c") }
	addEnv.freeSpace = func(string) (uint64, error) { return 1 << 40, nil }
	addEnv.eject = func(context.Context, *drive.Drive) error { return errors.New("not expected to eject") }
	addEnv.lock = func(*drive.Drive) (func(), error) { return func() {}, nil }
	addEnv.driveFree = func(*drive.Drive) (uint64, error) { return free, nil }
	return root
}

// fakeConverter "converts" by writing "converted" to each output, or fails.
type fakeConverter struct {
	err      error
	checkErr error
	size     int64 // of each converted file; 0 means len("converted")
	jobs     []encode.Job
	// failOn fails a job whose source has this base name.
	failOn string
	// cancel is called, and err returned, as the first job runs (like Ctrl-C
	// reaching ffmpeg before the context is cancelled).
	cancel func()
	// before is called as each job starts.
	before func(context.Context, encode.Job)
}

func (f *fakeConverter) Check(context.Context, []encode.Target) error { return f.checkErr }

func (f *fakeConverter) All(ctx context.Context, jobs []encode.Job, _ int, done func(int, int64)) ([]int64, error) {
	f.jobs = append(f.jobs, jobs...)
	if f.cancel != nil {
		f.cancel()
		return nil, f.err
	}
	if f.err != nil {
		return nil, f.err
	}
	sizes := make([]int64, len(jobs))
	for i, j := range jobs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if f.before != nil {
			f.before(ctx, j)
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if filepath.Base(j.Source) == f.failOn {
			return nil, errors.New(j.Source + ": ffmpeg: broken")
		}
		if err := os.WriteFile(j.Out, []byte("converted"), 0o644); err != nil {
			return nil, err
		}
		sizes[i] = cmp.Or(f.size, int64(len("converted")))
		done(i, sizes[i])
	}
	return sizes, nil
}

// addLibrary: an album that can go, and one that can't (it's copy-protected).
func addLibrary(t *testing.T) (string, fakeProber) {
	t.Helper()
	root := t.TempDir()
	makeFiles(t, root,
		"Dido/No Angel/01 Here With Me.mp3", "Dido/No Angel/02 Hunter.mp3", "Dido/No Angel/03 intro.mp3",
		"Abba/Gold/01 SOS.m4p",
	)
	return root, fakeProber{infos: map[string]probe.Info{
		"01 Here With Me.mp3": {Codec: "mp3", Tags: probe.Tags{Title: "Here With Me", Artist: "Dido", Album: "No Angel", Track: 1, Year: 1999}},
		"01 SOS.m4p":          {Codec: "aac", Protected: true},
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
		"Not added:\n  Abba - Gold: has no tracks that can be added: copy-protected (DRM)",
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
	makeFiles(t, root, "Abba/Gold/01 SOS.m4p")
	fakeEnv(t, fakeProber{infos: map[string]probe.Info{"01 SOS.m4p": {Codec: "aac", Protected: true}}})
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

// convertLibrary: an album with a FLAC track and an MP3.
func convertLibrary(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	makeFiles(t, root, "Bjork/Homogenic/01 Hunter.flac", "Bjork/Homogenic/02 Joga.mp3")
	fakeEnv(t, fakeProber{infos: map[string]probe.Info{
		"01 Hunter.flac": {Codec: "flac", Duration: time.Minute, Tags: probe.Tags{Title: "Hunter", Track: 1}},
		"02 Joga.mp3":    {Codec: "mp3", Duration: time.Minute, Tags: probe.Tags{Title: "Joga", Track: 2}},
	}})
	return root
}

func TestAddConverts(t *testing.T) {
	lib := convertLibrary(t)
	drv := fakeDrive(t, 1<<30)
	out, err := addRun(t, []string{lib}, addFlags{to: drv, dryRun: true, existing: "skip", kind: "auto"}, "")
	if err != nil || !strings.Contains(out, "To add: 1 album folder, 2 tracks, about 2.") ||
		!strings.Contains(out, "Bjork   Homogenic  (2 tracks)  (1 track converted to MP3 320k)") {
		t.Errorf("dry run: %v\n%s", err, out)
	}

	conv := &fakeConverter{}
	addEnv.converter = func(string, library.Prober) converter { return conv }
	out, err = addRun(t, []string{lib}, addFlags{to: drv, yes: true, existing: "skip", kind: "auto", bitrate: "192"}, "")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	album := filepath.Join(drv, "hardfi", "music", "Bjork   Homogenic")
	if got := strings.Join(listAlbum(t, album), "|"); got != "Hunter.mp3|Joga.mp3|id" {
		t.Errorf("album holds %s", got)
	}
	if b, _ := os.ReadFile(filepath.Join(album, "Hunter.mp3")); string(b) != "converted" {
		t.Errorf("Hunter.mp3 holds %q, not the converted file", b)
	}
	if b, _ := os.ReadFile(filepath.Join(album, "Joga.mp3")); string(b) != "12345" {
		t.Errorf("Joga.mp3 holds %q, not the original", b)
	}
	if len(conv.jobs) != 1 || conv.jobs[0].Target != (encode.Target{Format: encode.MP3, Bitrate: 192}) ||
		filepath.Base(conv.jobs[0].Source) != "01 Hunter.flac" {
		t.Errorf("jobs %+v", conv.jobs)
	}
	if _, err := os.Stat(filepath.Dir(conv.jobs[0].Out)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("staging folder left: %v", err)
	}
	for _, want := range []string{"  converting 1 track to MP3 192k\n", "  converted 1/1  01 Hunter.flac\n",
		"  1/2  Hunter.mp3", "Done: 1 album folder added (2 tracks, 56 bytes)"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestAddAs(t *testing.T) {
	for _, c := range []struct {
		as, note string
	}{
		{"mp3", "(1 track converted to MP3 320k)"},
		{"wav", "(1 track converted to CD-quality WAV)"},
	} {
		lib := convertLibrary(t)
		drv := fakeDrive(t, 1<<30)
		out, err := addRun(t, []string{lib}, addFlags{to: drv, dryRun: true, as: c.as}, "")
		if err != nil || !strings.Contains(out, c.note) {
			t.Errorf("--as %s: %v\n%s", c.as, err, out)
		}
	}
}

func TestAddConvertFlags(t *testing.T) {
	for _, c := range []struct {
		f    addFlags
		want string
	}{
		{addFlags{as: "flac"}, `--as "flac": use auto, mp3 or wav`},
		{addFlags{bitrate: "300k"}, `--bitrate "300k": use one of 128k, 160k, 192k, 224k, 256k, 320k`},
		{addFlags{bitrate: "fast"}, `--bitrate "fast"`},
	} {
		c.f.to = "/x"
		if _, err := addRun(t, []string{"."}, c.f, ""); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: %v", c.f, err)
		}
	}
	if n, err := parseBitrate("256K"); n != 256 || err != nil {
		t.Errorf("256K: %d %v", n, err)
	}
}

func TestAddConvertFails(t *testing.T) {
	lib := convertLibrary(t)
	makeFiles(t, lib, "Cher/Believe/01 Believe.flac")
	drv := fakeDrive(t, 1<<30)
	conv := &fakeConverter{failOn: "01 Hunter.flac"}
	addEnv.converter = func(string, library.Prober) converter { return conv }
	out, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true}, "")
	if err == nil || err.Error() != "1 album folder couldn't be converted" {
		t.Errorf("err = %v\n%s", err, out)
	}
	// The album that failed isn't written; the next one still is.
	if names := strings.Join(listAlbum(t, filepath.Join(drv, "hardfi", "music")), "|"); names != "Unknown Artist   Unknown Album" &&
		names != "Cher   Believe" {
		t.Errorf("music holds %q", names)
	}
	for _, want := range []string{"  couldn't convert this album, so nothing of it was written: ", "01 Hunter.flac: ffmpeg: broken",
		"Done: 1 album folder added", "Not added, because a track couldn't be converted (see above):\n  Bjork   Homogenic\n",
		"USB Functions > Restore Music"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	for _, j := range conv.jobs {
		if _, err := os.Stat(filepath.Dir(j.Out)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("staging folder left: %v", err)
		}
	}

	// Everything fails: no eject line, since nothing was added.
	drv = fakeDrive(t, 1<<30)
	addEnv.converter = func(string, library.Prober) converter { return &fakeConverter{err: errors.New("broken")} }
	out, err = addRun(t, []string{lib}, addFlags{to: drv, yes: true}, "")
	if err == nil || err.Error() != "2 album folders couldn't be converted" || strings.Contains(out, "Restore Music") {
		t.Errorf("all fail: %v\n%s", err, out)
	}

	addEnv.staging = func() (string, error) { return "", errors.New("disk full") }
	if out, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true}, ""); err == nil ||
		!strings.Contains(out, "can't make a folder to convert in: disk full") {
		t.Errorf("staging: %v\n%s", err, out)
	}
}

// Ctrl-C reaches ffmpeg too: if it fails before the context is cancelled, the
// run still stops as stopped, not as a failed conversion.
func TestAddCtrlCDuringConversion(t *testing.T) {
	lib := convertLibrary(t)
	drv := fakeDrive(t, 1<<30)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	addEnv.converter = func(string, library.Prober) converter {
		return &fakeConverter{cancel: cancel, err: errors.New("ffmpeg: exit status 255")}
	}
	var out bytes.Buffer
	err := runAdd(ctx, []string{lib}, addFlags{to: drv, yes: true}, strings.NewReader(""), &out, io.Discard)
	if !errors.Is(err, context.Canceled) || !strings.Contains(out.String(), "Stopped while converting") {
		t.Errorf("%v\n%s", err, out.String())
	}
}

func TestAddChecksTheConverter(t *testing.T) {
	lib := convertLibrary(t)
	drv := fakeDrive(t, 1<<30)
	addEnv.converter = func(string, library.Prober) converter {
		return &fakeConverter{checkErr: fmt.Errorf("%w (to MP3 320k): Option 'ochl' not found", encode.ErrTooOld)}
	}
	_, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true}, "")
	if err == nil || !strings.Contains(err.Error(), "this ffmpeg can't convert as Brennan Toolkit needs") ||
		!strings.Contains(err.Error(), "The ffmpeg used is ffmpeg") || !strings.Contains(err.Error(), "--ffmpeg") {
		t.Errorf("err = %v", err)
	}
	if names := listAlbum(t, filepath.Join(drv, "hardfi", "music")); len(names) != 0 {
		t.Errorf("wrote %q", names)
	}
	ctx, cancel := context.WithCancel(context.Background())
	addEnv.converter = func(string, library.Prober) converter {
		cancel()
		return &fakeConverter{checkErr: errors.New("killed")}
	}
	if err := runAdd(ctx, []string{lib}, addFlags{to: drv, yes: true}, strings.NewReader(""), io.Discard, io.Discard); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}

func TestAddBitrateWithWAV(t *testing.T) {
	if _, err := addRun(t, []string{"."}, addFlags{to: "/x", as: "wav", bitrate: "192k", bitrateSet: true}, ""); err == nil ||
		!strings.Contains(err.Error(), "--bitrate is for MP3s") {
		t.Errorf("err = %v", err)
	}
}

func TestAddTemporaryFolderSpace(t *testing.T) {
	lib := convertLibrary(t)
	drv := fakeDrive(t, 1<<30)
	addEnv.freeSpace = func(string) (uint64, error) { return 1000, nil }
	out, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true}, "")
	if err == nil || !strings.Contains(out, "has 1.0 KB free, and converting this album needs about 2.") ||
		!strings.Contains(out, "set TMPDIR") {
		t.Errorf("%v\n%s", err, out)
	}
	if names := listAlbum(t, filepath.Join(drv, "hardfi", "music")); len(names) != 0 {
		t.Errorf("wrote %q", names)
	}
}

// The estimate can be under (big cover art): the real size is checked before
// the album is written.
func TestAddDriveSpaceAfterConverting(t *testing.T) {
	lib := convertLibrary(t)
	drv := fakeDrive(t, 5<<20)
	addEnv.converter = func(string, library.Prober) converter { return &fakeConverter{size: 6 << 20} }
	_, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true}, "")
	if err == nil || !strings.Contains(err.Error(), "not enough space on the drive once converted: it needs 6.") {
		t.Errorf("err = %v", err)
	}
	if names := listAlbum(t, filepath.Join(drv, "hardfi", "music")); len(names) != 0 {
		t.Errorf("wrote %q", names)
	}
}

func TestNewStaging(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TEMP", tmp)
	t.Setenv("TMP", tmp)
	old := filepath.Join(tmp, stagingPrefix+"old")
	recent := filepath.Join(tmp, stagingPrefix+"recent")
	for _, d := range []string{old, recent} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	day := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(old, day, day); err != nil {
		t.Fatal(err)
	}
	dir, err := newStaging()
	if err != nil || !strings.HasPrefix(filepath.Base(dir), stagingPrefix) {
		t.Fatalf("%s %v", dir, err)
	}
	if _, err := os.Stat(old); !errors.Is(err, fs.ErrNotExist) {
		t.Error("a day-old folder wasn't removed")
	}
	if _, err := os.Stat(recent); err != nil {
		t.Error("a recent one was removed (another run may be using it)")
	}
}

func TestAddChecksFFmpegBeforeConverting(t *testing.T) {
	lib := convertLibrary(t)
	drv := fakeDrive(t, 1<<30)
	env.check = func(_ context.Context, path string) error {
		if path == "ffmpeg" {
			return errors.New("exec format error")
		}
		return nil
	}
	if _, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true}, ""); err == nil ||
		err.Error() != "ffmpeg (ffmpeg) won't run: exec format error" {
		t.Errorf("err = %v", err)
	}
	// Nothing to convert: ffmpeg isn't needed.
	plain, p := addLibrary(t)
	fakeEnv(t, p)
	env.check = func(_ context.Context, path string) error {
		if path == "ffmpeg" {
			return errors.New("exec format error")
		}
		return nil
	}
	if _, err := addRun(t, []string{plain}, addFlags{to: drv, yes: true}, ""); err != nil {
		t.Errorf("no conversions: %v", err)
	}
}

func TestAddConvertSpaceIsAnEstimate(t *testing.T) {
	lib := convertLibrary(t)
	drv := fakeDrive(t, 100)
	if _, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true}, ""); err == nil ||
		!strings.Contains(err.Error(), "the albums need about 2.") {
		t.Errorf("err = %v", err)
	}
}

func TestConvertNote(t *testing.T) {
	mp3, wav := encode.Target{Format: encode.MP3}, encode.Target{Format: encode.CDWAV}
	files := make([]drive.File, 3)
	all := transfer.Item{Album: drive.Album{Files: files}, Convert: []transfer.Convert{{Target: mp3}, {Target: mp3}, {Target: mp3}}}
	if got := convertNote(all); got != "converted to MP3 320k" {
		t.Errorf("all: %q", got)
	}
	mixed := transfer.Item{Album: drive.Album{Files: files}, Convert: []transfer.Convert{{Target: mp3}, {Target: wav}, {Target: mp3}}}
	if got := convertNote(mixed); got != "2 tracks converted to MP3 320k, 1 to CD-quality WAV" {
		t.Errorf("mixed: %q", got)
	}
	if got := convertCounts(mixed, ""); got != "2 tracks to MP3 320k, 1 to CD-quality WAV" {
		t.Errorf("progress: %q", got)
	}
}
