package drive

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/moon127/brennan-toolkit/internal/device"
)

func mkfile(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, n := range names {
		p := filepath.Join(root, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		body := []byte("x")
		if strings.HasPrefix(filepath.Base(p), "._") {
			body = append(slices.Clone(appleDouble), 0, 2, 0, 0)
		}
		if err := os.WriteFile(p, body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func there(root string, names ...string) []string {
	var got []string
	for _, n := range names {
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(n))); err == nil {
			got = append(got, n)
		}
	}
	return got
}

func TestClean(t *testing.T) {
	root := t.TempDir()
	p := device.JB7()
	d := &Drive{Root: root, Music: p.MusicPath(root), Profile: p}
	keep := []string{
		"hardfi/music/Dido   No Angel/Here With Me.mp3", "hardfi/music/Dido   No Angel/id",
		"hardfi/music/Dido   No Angel/DS_Store.mp3", "Photos/.DS_Store", "Photos/._x.jpg", "notes.txt",
		"hardfi/MYDB", ".Trashes/501/Old Song.mp3", ".Trashes/501/.DS_Store", ".Trashes/501/._Old Song.mp3",
		"hardfi/music/Other   Album/.DS_Store/kept", "hardfi/music/.fseventsd/kept", "hardfi/music/._short",
	}
	junk := []string{
		"hardfi/music/Dido   No Angel/._Here With Me.mp3", "hardfi/music/Dido   No Angel/.DS_Store",
		"hardfi/music/.DS_Store", "hardfi/music/.localized", //nolint:misspell // macOS's file name
		"hardfi/music/Thumbs.db", "hardfi/._music",
		"hardfi/.ds_store", ".DS_Store", "._.Trashes",
		".fseventsd/fseventsd-uuid", ".Spotlight-V100/Store-V2/x",
	}
	mkfile(t, root, append(keep, junk...)...)
	// Not AppleDouble, despite the name: a file of the user's.
	for _, n := range []string{"hardfi/music/Dido   No Angel/._Mine.mp3", "hardfi/music/._short"} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(n)), []byte("\x00\x05"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	keep = append(keep, "hardfi/music/Dido   No Angel/._Mine.mp3")
	c := d.Clean()
	if got := there(root, keep...); !slices.Equal(got, keep) {
		t.Errorf("removed something it shouldn't: kept %q", got)
	}
	if got := there(root, append(junk, ".fseventsd", ".Spotlight-V100")...); got != nil {
		t.Errorf("left %q", got)
	}
	if len(c.Removed) != len(junk) || c.TrashFiles != 1 || c.Failed != nil { // the trashed song, not its junk
		t.Errorf("%+v", c)
	}
	if !slices.Contains(c.Removed, "hardfi/music/Dido   No Angel/._Here With Me.mp3") || !slices.Contains(c.Removed, ".fseventsd") {
		t.Errorf("removed %q", c.Removed)
	}
	// A Trash with only junk left in it goes; links aren't followed.
	if err := os.RemoveAll(filepath.Join(root, ".Trashes", "501", "Old Song.mp3")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "Photos"), filepath.Join(root, ".Spotlight-V100")); err != nil {
		t.Skip("no symlinks:", err)
	}
	outside := t.TempDir()
	mkfile(t, outside, ".DS_Store")
	if err := os.Symlink(outside, filepath.Join(d.Music, "link")); err != nil {
		t.Skip("no symlinks:", err)
	}
	c = d.Clean()
	if !slices.Equal(c.Removed, []string{".Trashes"}) || there(outside, ".DS_Store") == nil || there(root, "Photos/.DS_Store") == nil {
		t.Errorf("%+v", c)
	}
}

func TestCleanFails(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs Unix permissions")
	}
	root := t.TempDir()
	p := device.JB7()
	d := &Drive{Root: root, Music: p.MusicPath(root), Profile: p}
	mkfile(t, root, "hardfi/music/A   B/.DS_Store", ".fseventsd/sub/x")
	locked := filepath.Join(root, "hardfi", "music", "A   B")
	for _, dir := range []string{locked, filepath.Join(root, ".fseventsd", "sub")} {
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	}
	c := d.Clean()
	// Junk in the music folder that can't go is said; a system folder at the
	// top that the computer guards is left quietly (the player never sees it).
	if len(c.Failed) != 1 || !strings.Contains(c.Failed[0], "hardfi/music/A   B/.DS_Store: permission denied") ||
		!slices.Equal(c.Protected, []string{".fseventsd"}) {
		t.Errorf("%+v", c)
	}
	// Any other failure to remove one is still said.
	var other Cleaned
	other.system(".Trashes", errors.New("input/output error"))
	if !slices.Equal(other.Failed, []string{".Trashes: input/output error"}) || other.Protected != nil {
		t.Errorf("%+v", other)
	}
	// A file gone by the time it's removed (macOS takes "._x" with "x") isn't a failure.
	removeFile = func(string) error { return &os.PathError{Op: "remove", Path: "x", Err: os.ErrNotExist} }
	t.Cleanup(func() { removeFile = os.Remove })
	if c := d.Clean(); len(c.Removed) != 0 || len(c.Failed) != 0 || len(c.Protected) != 1 {
		t.Errorf("%+v", c)
	}
	if reason(errors.New("plain")) != "plain" {
		t.Error("reason")
	}
}

// fakeRun records commands and answers from a script.
type fakeRun struct {
	calls []string
	fail  map[string]string // program+first arg → output, failing
	out   map[string]string
}

func (f *fakeRun) run(_ context.Context, name string, args ...string) ([]byte, error) {
	key := name + " " + args[0]
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	if o, ok := f.fail[key]; ok {
		return []byte(o), errors.New("exit status 1")
	}
	return []byte(f.out[key]), nil
}

func TestEject(t *testing.T) {
	d := &Drive{Root: "/Volumes/JB7STICK"}
	ctx := context.Background()
	f := &fakeRun{}
	// The drive's top may be a folder on a bigger stick: diskutil gets the mount point.
	d.Music = "/Volumes/BIG/jb7/hardfi/music"
	mount := func(p string) (string, error) {
		if p != d.Music {
			return "", errors.New("asked about " + p)
		}
		return "/Volumes/BIG", nil
	}
	if err := (Ejector{GOOS: "darwin", Run: f.run, Mount: mount}).Eject(ctx, d); err != nil || f.calls[0] != "diskutil eject /Volumes/BIG" {
		t.Errorf("%v %q", err, f.calls)
	}
	f = &fakeRun{fail: map[string]string{"diskutil eject": "Volume JB7STICK on disk4s1 failed to eject\nDissented by PID 42\n"}}
	if err := (Ejector{GOOS: "darwin", Run: f.run, Mount: mount}).Eject(ctx, d); err == nil ||
		err.Error() != "diskutil: Volume JB7STICK on disk4s1 failed to eject Dissented by PID 42" {
		t.Errorf("%v", err)
	}
	d.Music = filepath.Join(t.TempDir(), "missing")
	if err := (Ejector{GOOS: "darwin", Run: f.run}).Eject(ctx, d); err == nil {
		t.Error("ejected a missing folder")
	}

	d.Root = "/media/sam/JB7STICK"
	f = &fakeRun{out: map[string]string{"findmnt --noheadings": "/dev/sdb1\n"}, fail: map[string]string{"udisksctl power-off": "not removable"}}
	if err := (Ejector{GOOS: "linux", Run: f.run}).Eject(ctx, d); err != nil ||
		strings.Join(f.calls, "|") != "findmnt --noheadings --output SOURCE --target /media/sam/JB7STICK|"+
			"udisksctl unmount --block-device /dev/sdb1|udisksctl power-off --block-device /dev/sdb1" {
		t.Errorf("%v %q", err, f.calls)
	}
	for f, want := range map[*fakeRun]string{
		{out: map[string]string{"findmnt --noheadings": "sam@host:/share"}}:                                                           "findmnt (finding the drive's device): sam@host:/share",
		{out: map[string]string{"findmnt --noheadings": "/dev/sdb1"}, fail: map[string]string{"udisksctl unmount": "target is busy"}}: "udisksctl unmount: target is busy",
	} {
		if err := (Ejector{GOOS: "linux", Run: f.run}).Eject(ctx, d); err == nil || err.Error() != want {
			t.Errorf("%v, want %q", err, want)
		}
	}

	d.Root = `E:\`
	f = &fakeRun{}
	gone := 0
	e := Ejector{GOOS: "windows", Run: f.run, Gone: func(string) bool { gone++; return gone > 2 }, Wait: time.Second}
	if err := e.Eject(ctx, d); err != nil || !strings.Contains(f.calls[0], "ParseName('E:').InvokeVerb('Eject'); ") ||
		!strings.Contains(f.calls[0], "Test-Path 'E:\\'") ||
		!strings.HasPrefix(f.calls[0], "powershell -NoProfile -NonInteractive -Command ") {
		t.Errorf("%v %q", err, f.calls)
	}
	e.Gone, e.Wait = func(string) bool { return false }, 300*time.Millisecond
	if err := e.Eject(ctx, d); !errors.Is(err, ErrStillMounted) {
		t.Errorf("%v", err)
	}
	f.fail = map[string]string{"powershell -NoProfile": ""}
	if err := e.Eject(ctx, d); err == nil || !strings.Contains(err.Error(), "exit status 1") {
		t.Errorf("%v", err)
	}
	d.Root = `\\server\share`
	if err := e.Eject(ctx, d); err == nil || !strings.Contains(err.Error(), "drive letter") {
		t.Errorf("%v", err)
	}
	for _, p := range []string{"", "E", "1:", `e:\`} {
		if _, ok := driveLetter(p); ok != (p == `e:\`) {
			t.Errorf("driveLetter(%q) = %v", p, ok)
		}
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	d.Root = `F:\`
	f.fail = nil
	if err := e.Eject(cctx, d); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
	if err := (Ejector{GOOS: "plan9", Run: f.run}).Eject(ctx, d); err == nil || !strings.Contains(err.Error(), "isn't supported") {
		t.Errorf("%v", err)
	}
	// The real defaults: Gone checks the folder.
	if err := (Ejector{}).waitGone(ctx, filepath.Join(t.TempDir(), "gone")); err != nil {
		t.Error(err)
	}
	if out, err := ExecRunner(ctx, "go", "version"); err != nil || !strings.Contains(string(out), "go") {
		t.Errorf("%v %s", err, out)
	}
}

// A file of the user's named "._x" in the drive's Trash (not AppleDouble) is
// counted, so the Trash is kept.
func TestCleanTrashUserFile(t *testing.T) {
	root := t.TempDir()
	p := device.JB7()
	d := &Drive{Root: root, Music: p.MusicPath(root), Profile: p}
	if err := os.MkdirAll(filepath.Join(root, ".Trashes", "501"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".Trashes", "501", "._notes.txt"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if c := d.Clean(); c.TrashFiles != 1 || there(root, ".Trashes/501/._notes.txt") == nil {
		t.Errorf("%+v", c)
	}
}
