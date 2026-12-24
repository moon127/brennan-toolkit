package drive

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/moon127/brennan-toolkit/internal/device"
)

// fakeFAT makes every folder read as FAT, for the test's lifetime.
func fakeFAT(t *testing.T, format string, err error) {
	t.Helper()
	old := volume
	volume = func(string) (string, uint64, error) { return format, 1 << 30, err }
	oldShape := diskShapeOf // a small MBR drive, as these players need
	diskShapeOf = func(string) (uint64, string) { return 8e9, schemeMBR }
	t.Cleanup(func() { volume, diskShapeOf = old, oldShape })
}

// jb7Drive makes a drive with hardfi/music, dated as the JB7 leaves them.
func jb7Drive(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	music := filepath.Join(root, "hardfi", "music")
	if err := os.MkdirAll(music, 0o755); err != nil {
		t.Fatal(err)
	}
	old := time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, d := range []string{music, filepath.Dir(music)} {
		if err := os.Chtimes(d, old, old); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestOpenFindsTheRoot(t *testing.T) {
	fakeFAT(t, "msdos", nil)
	root := jb7Drive(t)
	for _, path := range []string{root, filepath.Join(root, "hardfi"), filepath.Join(root, "hardfi", "music"),
		filepath.Join(root, "hardfi", "music") + string(filepath.Separator)} {
		d, err := Open(path, device.JB7())
		if err != nil {
			t.Fatalf("Open(%s): %v", path, err)
		}
		if d.Root != root || d.Music != filepath.Join(root, "hardfi", "music") || d.Format != "msdos" || d.Free == 0 {
			t.Errorf("Open(%s) = %+v", path, d)
		}
		if len(d.Warnings) != 0 {
			t.Errorf("Open(%s): warnings for JB7-made folders: %q", path, d.Warnings)
		}
		if d.ShortNamesLong != ShortNamesGetLongEntries {
			t.Errorf("Open(%s): ShortNamesLong %v", path, d.ShortNamesLong)
		}
	}
	// Only Linux's FAT driver gives "id" a long name (D55).
	if ShortNamesGetLongEntries != (runtime.GOOS == "linux") {
		t.Errorf("on %s, ShortNamesGetLongEntries is %v", runtime.GOOS, ShortNamesGetLongEntries)
	}
}

func TestRootOfIgnoresCase(t *testing.T) {
	music := []string{"hardfi", "music"}
	for in, want := range map[string]string{
		filepath.FromSlash("/v/HARDFI/Music"): filepath.FromSlash("/v"),
		filepath.FromSlash("/v/Hardfi"):       filepath.FromSlash("/v"),
		filepath.FromSlash("/v/music"):        filepath.FromSlash("/v/music"), // music alone isn't the path
		filepath.FromSlash("/v/x"):            filepath.FromSlash("/v/x"),
	} {
		if got := rootOf(in, music); got != want {
			t.Errorf("rootOf(%s) = %s, want %s", in, got, want)
		}
	}
}

func TestOpenRefuses(t *testing.T) {
	fakeFAT(t, "msdos", nil)
	empty := t.TempDir()
	if _, err := Open(empty, device.JB7()); !errors.Is(err, ErrNoMusicDir) {
		t.Errorf("no hardfi: %v", err)
	}
	if err := os.Mkdir(filepath.Join(empty, "hardfi"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(empty, device.JB7()); !errors.Is(err, ErrNoMusicDir) {
		t.Errorf("hardfi without music: %v", err)
	}
	if _, err := os.Stat(filepath.Join(empty, "hardfi", "music")); !errors.Is(err, fs.ErrNotExist) {
		t.Error("Open created the music folder")
	}
	file := filepath.Join(empty, "f")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(file, device.JB7()); err == nil || !strings.Contains(err.Error(), "isn't a folder") {
		t.Errorf("a file: %v", err)
	}
	if _, err := Open(filepath.Join(empty, "nope"), device.JB7()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
}

func TestOpenNeedsFAT(t *testing.T) {
	root := jb7Drive(t)
	fakeFAT(t, "exfat", nil)
	if _, err := Open(root, device.JB7()); !errors.Is(err, ErrNotFAT) || !strings.Contains(err.Error(), "exfat") {
		t.Errorf("exFAT: %v", err)
	}
	for _, f := range []string{"other", "fuse", "9p", ""} {
		fakeFAT(t, f, nil)
		if _, err := Open(root, device.JB7()); !errors.Is(err, ErrUnknownFormat) {
			t.Errorf("%q: %v", f, err)
		}
	}
	fakeFAT(t, "", errors.New("boom"))
	if _, err := Open(root, device.JB7()); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("unreadable format: %v", err)
	}
}

func TestOpenWarnsAboutComputerMadeFolders(t *testing.T) {
	fakeFAT(t, "msdos", nil)
	root := jb7Drive(t)
	now := time.Now()
	// music gets a date when albums are added (Linux): no warning.
	if err := os.Chtimes(filepath.Join(root, "hardfi", "music"), now, now); err != nil {
		t.Fatal(err)
	}
	if d, err := Open(root, device.JB7()); err != nil || len(d.Warnings) != 0 {
		t.Fatalf("dated music: %v, %q", err, d.Warnings)
	}
	if err := os.Chtimes(filepath.Join(root, "hardfi"), now, now); err != nil {
		t.Fatal(err)
	}
	d, err := Open(root, device.JB7())
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Warnings) != 1 || !strings.Contains(d.Warnings[0], "hardfi has a date") || !strings.Contains(d.Warnings[0], "computer") {
		t.Errorf("warnings = %q", d.Warnings)
	}
	p := device.JB7()
	p.MusicDir = nil
	if w := madeByComputer(root, p.MusicDir); w != nil {
		t.Errorf("no music path: %q", w)
	}
}

func TestIsFAT(t *testing.T) {
	for format, want := range map[string]bool{"msdos": true, "vfat": true, "FAT32": true, "FAT": true, "fat16": true,
		"exfat": false, "exFAT": false, "NTFS": false, "apfs": false, "": false} {
		if IsFAT(format) != want {
			t.Errorf("IsFAT(%q) = %v", format, !want)
		}
	}
}

// The real volumeInfo reads the test machine's temp folder.
func TestVolumeInfo(t *testing.T) {
	format, free, err := volumeInfo(t.TempDir())
	if err != nil || format == "" || free == 0 {
		t.Errorf("volumeInfo = %q, %d, %v", format, free, err)
	}
	if _, _, err := volumeInfo(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Error("no error for a missing folder")
	}
}

func openJB7(t *testing.T) *Drive {
	t.Helper()
	fakeFAT(t, "msdos", nil)
	d, err := Open(jb7Drive(t), device.JB7())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// source writes tracks to copy, returning Files in play order.
func source(t *testing.T, names ...string) []File {
	t.Helper()
	dir := t.TempDir()
	var files []File
	for i, n := range names {
		p := filepath.Join(dir, "src"+n)
		data := strings.Repeat(n, 1000+i)
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		files = append(files, File{Source: p, Name: n, Size: int64(len(data))})
	}
	return files
}

func TestWriteAlbumInOrder(t *testing.T) {
	d := openJB7(t)
	a := Album{Dir: "Dido   No Angel", Info: []byte("Dido / No Angel\r\r\n"),
		Files: source(t, "Here With Me.mp3", "Hunter.mp3", "07 intro.mp3")}
	dir := filepath.Join(d.Music, a.Dir)
	work := filepath.Join(d.Music, Unfinished) // where it's written, until complete
	// What macOS does: a ._ file beside the album folder and each new file.
	for _, name := range []string{a.Dir, Unfinished} {
		if err := os.WriteFile(filepath.Join(d.Music, "._"+name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var steps []string
	opt := Options{Progress: func(p Progress) {
		steps = append(steps, p.File)
		if p.Total != 3 || p.Album != a.Dir || p.Size != a.Files[p.Index-1].Size {
			t.Errorf("progress %+v", p)
		}
		if _, err := os.Stat(filepath.Join(work, "id")); err != nil {
			t.Errorf("%s started before the id file was written", p.File)
		}
		if d.Has(a.Dir) {
			t.Errorf("the album has its name before it's complete")
		}
		for i, f := range a.Files {
			_, err := os.Stat(filepath.Join(work, f.Name))
			switch done := i < p.Index-1 || (i == p.Index-1 && p.Copied); {
			case done && err != nil:
				t.Errorf("at %s (copied %v): %s isn't there yet", p.File, p.Copied, f.Name)
			case !done && err == nil:
				t.Errorf("at %s (copied %v): %s is already there", p.File, p.Copied, f.Name)
			}
		}
		if !p.Copied {
			if err := os.WriteFile(filepath.Join(work, "._"+p.File), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if p.Copied && p.Index == p.Total {
			// A late ._ file, made after its track was closed.
			if err := os.WriteFile(filepath.Join(work, "._Hunter.mp3"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}}
	res, err := d.WriteAlbum(context.Background(), a, opt)
	if err != nil || res != Written {
		t.Fatalf("WriteAlbum = %v, %v", res, err)
	}
	if len(steps) != 6 {
		t.Errorf("progress steps: %q", steps)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 4 {
		t.Errorf("album holds %d entries, want id and 3 tracks (no ._ files)", len(entries))
	}
	for _, f := range a.Files {
		got, err := os.ReadFile(filepath.Join(dir, f.Name))
		want, _ := os.ReadFile(f.Source)
		if err != nil || string(got) != string(want) {
			t.Errorf("%s: copy differs (%v)", f.Name, err)
		}
	}
	if id, _ := os.ReadFile(filepath.Join(dir, "id")); string(id) != "Dido / No Angel\r\r\n" {
		t.Errorf("id = %q", id)
	}
	for _, name := range []string{a.Dir, Unfinished} {
		if _, err := os.Stat(filepath.Join(d.Music, "._"+name)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("._%s is still there", name)
		}
	}
	if _, err := os.Stat(work); !errors.Is(err, fs.ErrNotExist) {
		t.Error("the unfinished folder is still there")
	}
	if !d.Has(a.Dir) || d.Has("Other   Album") {
		t.Error("Has is wrong")
	}
}

func TestWriteAlbumWithoutInfo(t *testing.T) {
	d := openJB7(t)
	a := Album{Dir: "A   B", Files: source(t, "One.mp3")}
	if _, err := d.WriteAlbum(context.Background(), a, Options{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(d.Music, a.Dir, "id")); !errors.Is(err, fs.ErrNotExist) {
		t.Error("wrote an id file with no info")
	}
	if a.Size() != a.Files[0].Size {
		t.Errorf("Size = %d", a.Size())
	}
}

func TestWriteAlbumExisting(t *testing.T) {
	d := openJB7(t)
	a := Album{Dir: "A   B", Files: source(t, "One.mp3", "Two.mp3")}
	old := filepath.Join(d.Music, a.Dir, "Old.mp3")
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if res, err := d.WriteAlbum(ctx, a, Options{Existing: Skip}); res != Skipped || err != nil {
		t.Errorf("skip: %v, %v", res, err)
	}
	if _, err := os.Stat(old); err != nil {
		t.Error("skip touched the album")
	}
	if _, err := d.WriteAlbum(ctx, a, Options{Existing: Stop}); !errors.Is(err, ErrExists) {
		t.Errorf("stop: %v", err)
	}
	if res, err := d.WriteAlbum(ctx, a, Options{Existing: Replace}); res != Replaced || err != nil {
		t.Errorf("replace: %v, %v", res, err)
	}
	if _, err := os.Stat(old); !errors.Is(err, fs.ErrNotExist) {
		t.Error("replace kept a file from the old album")
	}
	if _, err := os.Stat(filepath.Join(d.Music, a.Dir, "Two.mp3")); err != nil {
		t.Error("replace didn't write the album")
	}
	// A file where the folder would go is never deleted.
	b := Album{Dir: "C   D", Files: a.Files}
	if err := os.WriteFile(filepath.Join(d.Music, b.Dir), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := d.WriteAlbum(ctx, b, Options{Existing: Replace}); !errors.Is(err, ErrExists) {
		t.Errorf("file in the way: %v", err)
	}
}

func TestWriteAlbumCancelRemovesIt(t *testing.T) {
	d := openJB7(t)
	a := Album{Dir: "A   B", Info: []byte("x"), Files: source(t, "One.mp3", "Two.mp3", "Three.mp3")}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := d.WriteAlbum(ctx, a, Options{Progress: func(p Progress) {
		if p.Index == 2 && !p.Copied {
			cancel()
		}
	}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if d.Has(a.Dir) {
		t.Error("the partial album is still on the drive")
	}
	// Already cancelled: nothing is made.
	if _, err := d.WriteAlbum(ctx, a, Options{}); !errors.Is(err, context.Canceled) || d.Has(a.Dir) {
		t.Errorf("cancelled before starting: %v", err)
	}
}

func TestWriteAlbumCancelDuringPause(t *testing.T) {
	d := openJB7(t)
	a := Album{Dir: "A   B", Files: source(t, "One.mp3", "Two.mp3")}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	start := time.Now()
	_, err := d.WriteAlbum(ctx, a, Options{Pause: time.Hour, Progress: func(p Progress) {
		if p.Copied {
			go cancel()
		}
	}})
	if !errors.Is(err, context.Canceled) || time.Since(start) > time.Minute {
		t.Errorf("err = %v after %s", err, time.Since(start))
	}
	if d.Has(a.Dir) {
		t.Error("the partial album is still on the drive")
	}
}

func TestWriteAlbumPauses(t *testing.T) {
	d := openJB7(t)
	a := Album{Dir: "A   B", Files: source(t, "One.mp3", "Two.mp3", "Three.mp3")}
	start := time.Now()
	if _, err := d.WriteAlbum(context.Background(), a, Options{Pause: 40 * time.Millisecond}); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took < 80*time.Millisecond {
		t.Errorf("took %s: two pauses of 40ms expected", took)
	}
}

func TestWriteAlbumSourceProblems(t *testing.T) {
	d := openJB7(t)
	files := source(t, "One.mp3", "Two.mp3")
	files[1].Size++ // changed since the scan
	a := Album{Dir: "A   B", Files: files}
	if _, err := d.WriteAlbum(context.Background(), a, Options{}); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Errorf("changed source: %v", err)
	}
	if d.Has(a.Dir) {
		t.Error("the partial album is still on the drive")
	}
	files[1].Source += "-gone"
	if _, err := d.WriteAlbum(context.Background(), a, Options{}); !errors.Is(err, fs.ErrNotExist) || d.Has(a.Dir) {
		t.Errorf("missing source: %v", err)
	}
}

func TestWriteAlbumBadNames(t *testing.T) {
	d := openJB7(t)
	for _, a := range []Album{
		{Dir: "../escape", Files: source(t, "One.mp3")},
		{Dir: "", Files: source(t, "One.mp3")},
		{Dir: "._A", Files: source(t, "One.mp3")},
		{Dir: "A   B", Files: []File{{Source: "x", Name: "a/b.mp3"}}},
		{Dir: "A   B", Files: []File{{Source: "x", Name: "._b.mp3"}}},
		{Dir: "A   B", Files: []File{{Source: "x", Name: ".."}}},
		{Dir: "A   B.", Files: source(t, "One.mp3")},
		{Dir: "A   B ", Files: source(t, "One.mp3")},
		{Dir: "A: B", Files: source(t, "One.mp3")},
		{Dir: "A\tB", Files: source(t, "One.mp3")},
		{Dir: Unfinished, Files: source(t, "One.mp3")},
		{Dir: "." + Unfinished, Files: source(t, "One.mp3")},
	} {
		if _, err := d.WriteAlbum(context.Background(), a, Options{}); err == nil || !strings.Contains(err.Error(), "bad name") {
			t.Errorf("%q / %q: %v", a.Dir, a.Files[0].Name, err)
		}
	}
	if entries, _ := os.ReadDir(d.Music); len(entries) != 0 {
		t.Errorf("left %d entries in the music folder", len(entries))
	}
}

// A ._ file that can't be removed stops the album: it would sit between tracks.
func TestWriteAlbumStuckDouble(t *testing.T) {
	d := openJB7(t)
	a := Album{Dir: "A   B", Files: source(t, "One.mp3", "Two.mp3")}
	_, err := d.WriteAlbum(context.Background(), a, Options{Progress: func(p Progress) {
		if !p.Copied && p.Index == 1 {
			stuck := filepath.Join(d.Music, Unfinished, "._One.mp3", "x")
			if err := os.MkdirAll(stuck, 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}})
	if err == nil || !strings.Contains(err.Error(), "._ file") {
		t.Errorf("err = %v", err)
	}
	if d.Has(a.Dir) {
		t.Error("the partial album is still on the drive")
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

func TestWriteFileShortOrFailing(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	if err := writeFile(ctx, dir, "short", strings.NewReader("abc"), 4); err == nil || !strings.Contains(err.Error(), "3 bytes of 4") {
		t.Errorf("short: %v", err)
	}
	if err := writeFile(ctx, dir, "bad", errReader{}, 1); err == nil || !strings.Contains(err.Error(), "read failed") {
		t.Errorf("failing reader: %v", err)
	}
	if err := writeFile(ctx, dir, "short", strings.NewReader("abc"), 3); !errors.Is(err, fs.ErrExist) {
		t.Errorf("an existing file was overwritten: %v", err)
	}
	big := strings.NewReader(strings.Repeat("x", 3*chunk))
	if err := writeFile(ctx, dir, "big", big, 3*chunk); err != nil {
		t.Errorf("several chunks: %v", err)
	}
}

func TestWriteAlbumMkdirFails(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("folder permissions work differently on Windows")
	}
	d := openJB7(t)
	if err := os.Chmod(d.Music, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(d.Music, 0o755) })
	if os.Getuid() == 0 {
		t.Skip("root ignores permissions")
	}
	if _, err := d.WriteAlbum(context.Background(), Album{Dir: "A   B", Files: source(t, "One.mp3")}, Options{}); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("err = %v", err)
	}
}

// A drive whose own name is "HARDFI" is the drive, not its hardfi folder.
func TestOpenDriveNamedHardfi(t *testing.T) {
	fakeFAT(t, "msdos", nil)
	root := filepath.Join(t.TempDir(), "HARDFI")
	if err := os.MkdirAll(filepath.Join(root, "hardfi", "music"), 0o755); err != nil {
		t.Fatal(err)
	}
	d, err := Open(root, device.JB7())
	if err != nil || d.Root != root {
		t.Errorf("Open = %+v, %v", d, err)
	}
}

func TestOpenInsideAnAlbum(t *testing.T) {
	fakeFAT(t, "msdos", nil)
	root := jb7Drive(t)
	album := filepath.Join(root, "hardfi", "music", "A   B")
	if err := os.Mkdir(album, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(album, device.JB7()); !errors.Is(err, ErrInsideMusic) || !strings.Contains(err.Error(), root) {
		t.Errorf("err = %v", err)
	}
}

// Replacing keeps the old copy until the new one is complete.
func TestReplaceKeepsTheOldCopyOnFailure(t *testing.T) {
	d := openJB7(t)
	old := filepath.Join(d.Music, "A   B", "Old.mp3")
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := Album{Dir: "A   B", Files: source(t, "One.mp3", "Two.mp3")}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := d.WriteAlbum(ctx, a, Options{Existing: Replace, Progress: func(p Progress) {
		if p.Index == 2 {
			cancel()
		}
	}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(old); err != nil {
		t.Error("the old copy was deleted though the new one never finished")
	}
	if _, err := os.Stat(filepath.Join(d.Music, Unfinished)); !errors.Is(err, fs.ErrNotExist) {
		t.Error("the unfinished copy is still there")
	}
	// Already cancelled: the old copy isn't touched either.
	if _, err := d.WriteAlbum(ctx, a, Options{Existing: Replace}); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
	if _, err := os.Stat(old); err != nil {
		t.Error("a cancelled replace deleted the old copy")
	}
}

func TestWriteAlbumRemovesALeftover(t *testing.T) {
	d := openJB7(t)
	left := filepath.Join(d.Music, Unfinished, "half.mp3")
	if err := os.MkdirAll(filepath.Dir(left), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(left, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := d.WriteAlbum(context.Background(), Album{Dir: "A   B", Files: source(t, "One.mp3")}, Options{}); err != nil {
		t.Fatal(err)
	}
	if names := listNames(t, filepath.Join(d.Music, "A   B")); strings.Join(names, "|") != "One.mp3" {
		t.Errorf("album holds %q", names)
	}
}

func listNames(t *testing.T, dir string) []string {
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

// Anything unexpected in the album folder fails it.
func TestWriteAlbumStrayEntry(t *testing.T) {
	d := openJB7(t)
	a := Album{Dir: "A   B", Files: source(t, "One.mp3")}
	_, err := d.WriteAlbum(context.Background(), a, Options{Progress: func(p Progress) {
		if p.Copied {
			if err := os.WriteFile(filepath.Join(d.Music, Unfinished, "stray.txt"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}})
	if err == nil || !strings.Contains(err.Error(), `wasn't written to it, "stray.txt"`) || strings.Contains(err.Error(), Unfinished) || d.Has(a.Dir) {
		t.Errorf("err = %v", err)
	}
	if err := tidy(filepath.Join(d.Music, "nope"), nil); err == nil {
		t.Error("tidy of a missing folder")
	}
	dir := t.TempDir()
	if err := tidy(dir, map[string]bool{"x": true}); err == nil || !strings.Contains(err.Error(), "only 0 of the 1 files") {
		t.Errorf("missing file: %v", err)
	}
}

// When the new copy can't take its name, it's kept, and the error says where.
func TestWriteAlbumSwapFails(t *testing.T) {
	d := openJB7(t)
	a := Album{Dir: "A   B", Files: source(t, "One.mp3")}
	_, err := d.WriteAlbum(context.Background(), a, Options{Progress: func(p Progress) {
		if p.Copied { // someone else makes the folder meanwhile
			if err := os.MkdirAll(filepath.Join(d.Music, a.Dir, "x"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}})
	if !errors.Is(err, ErrSwap) || !strings.Contains(err.Error(), Unfinished) {
		t.Errorf("err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(d.Music, Unfinished, "One.mp3")); err != nil {
		t.Error("the complete new copy was lost")
	}
}

func TestFindAndHolds(t *testing.T) {
	d := openJB7(t)
	mk := func(dir, id string, tracks ...string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(d.Music, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if id != "" {
			if err := os.WriteFile(filepath.Join(d.Music, dir, "id"), []byte(id), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for _, n := range tracks {
			if err := os.WriteFile(filepath.Join(d.Music, dir, n), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	mk("Unknown Artist   Unknown Album", "Other / Thing\r\r\n", "x.mp3")
	mk("Unknown Artist   Unknown Album (2)", "Mine / Songs\r\r\n", "y.mp3")
	mk("Unknown Artist   Unknown Album (x)", "Mine / Songs\r\r\n")
	mk("No Id   Album", "", "One.mp3", "Two.mp3")
	mine := Album{Dir: "Unknown Artist   Unknown Album", Info: []byte("MINE / Songs\r\r\n2001\r\r\n")}
	if d.Holds(mine.Dir, mine) {
		t.Error("a different album counted as the same")
	}
	if got := d.Find(mine); got != "Unknown Artist   Unknown Album (2)" {
		t.Errorf("Find = %q", got)
	}
	if got := d.Find(Album{Dir: "Nothing   Here", Info: []byte("x")}); got != "" {
		t.Errorf("Find of a missing album = %q", got)
	}
	noID := Album{Dir: "No Id   Album", Info: []byte("No Id / Album\r\r\n"),
		Files: []File{{Name: "One.mp3"}, {Name: "Two.mp3"}, {Name: "Three.mp3"}}}
	if !d.Holds(noID.Dir, noID) {
		t.Error("2 of 3 tracks there, no id: not counted as the same")
	}
	noID.Files = append(noID.Files, File{Name: "Four.mp3"}, File{Name: "Five.mp3"})
	if d.Holds(noID.Dir, noID) {
		t.Error("2 of 5 tracks: counted as the same")
	}
	// Its info file now says something else (from MusicBrainz, say), but its
	// tracks are there: the same album.
	mk("Beatles   Abbey Road", "The Beatles / Abbey Road\r\r\n", "Come Together.mp3", "Something.mp3")
	abbey := Album{Dir: "Beatles   Abbey Road", Info: []byte("Beatles / Abbey Road\r\r\n"),
		Files: []File{{Name: "Come Together.mp3"}, {Name: "Something.mp3"}}}
	if got := d.Find(abbey); got != "Beatles   Abbey Road" {
		t.Errorf("Find with a different info file = %q", got)
	}
	bad := &Drive{Music: filepath.Join(d.Music, "nope"), Profile: d.Profile}
	if bad.Find(mine) != "" {
		t.Error("Find on a missing music folder")
	}
}

// A music folder on another drive than the top folder (a link) is refused, as
// is a top folder that can't be read.
func TestOpenOneDrive(t *testing.T) {
	root := jb7Drive(t)
	fakeFAT(t, "msdos", nil)
	old := volumeOf
	t.Cleanup(func() { volumeOf = old })
	volumeOf = func(p string) (string, error) {
		if strings.HasSuffix(filepath.ToSlash(p), "hardfi/music") {
			return "stick", nil
		}
		return "computer", nil
	}
	if _, err := Open(root, device.JB7()); !errors.Is(err, ErrNoMusicDir) || !strings.Contains(err.Error(), "on another drive") {
		t.Errorf("%v", err)
	}
	volumeOf = func(string) (string, error) { return "", errors.New("gone") }
	if _, err := Open(root, device.JB7()); err == nil || !strings.Contains(err.Error(), "can't read the drive: gone") {
		t.Errorf("%v", err)
	}
	volumeOf = old
	if a, err := volumeOf(root); err != nil || a == "" {
		t.Errorf("%q %v", a, err)
	}
	if _, err := volumeOf(filepath.Join(root, "missing")); err == nil {
		t.Error("a missing folder has a volume")
	}
}

// An album is found under its name with or without a "[...]" suffix, and with a
// " (n)" number; another suffix is another copy.
func TestFindSuffixes(t *testing.T) {
	root := jb7Drive(t)
	p := device.JB7()
	d := &Drive{Root: root, Music: p.MusicPath(root), Profile: p}
	info := []byte("Dido / No Angel\r\r\n")
	for _, dir := range []string{"Dido   No Angel [DL]", "Abba   Gold", "Blur   Live (1999)", "Moby   Play [CD] (2)"} {
		if err := os.MkdirAll(filepath.Join(d.Music, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d.Music, dir, "id"), []byte(strings.SplitN(dir, "   ", 2)[0]+" / x\r\r\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(d.Music, "Dido   No Angel [DL]", "id"), info, 0o644); err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string]string{
		"Dido   No Angel":      "Dido   No Angel [DL]", // added with a suffix, now without
		"Dido   No Angel [dl]": "Dido   No Angel [DL]",
		"Dido   No Angel [CD]": "",                     // another copy
		"Abba   Gold [DL]":     "Abba   Gold",          // added without, now with
		"Blur   Live (1999)":   "Blur   Live (1999)",   // its own "(n)"
		"Moby   Play [CD]":     "Moby   Play [CD] (2)", // numbered
		"Moby   Play":          "Moby   Play [CD] (2)",
		"Dido   No Angel Live": "",
		"Dido   No":            "",
	} {
		a := Album{Dir: dir, Info: []byte(strings.SplitN(dir, "   ", 2)[0] + " / x\r\r\n")}
		if strings.HasPrefix(dir, "Dido") {
			a.Info = info
		}
		if got := d.Find(a); got != want {
			t.Errorf("Find(%q) = %q, want %q", dir, got, want)
		}
	}
}
