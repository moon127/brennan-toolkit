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

	"golang.org/x/text/unicode/norm"

	"github.com/moon127/brennan-toolkit/internal/device"
)

// onOwnVolume makes root read as the top of a drive of its own.
func onOwnVolume(t *testing.T, root string) {
	t.Helper()
	old := volumeOf
	t.Cleanup(func() { volumeOf = old })
	volumeOf = func(p string) (string, error) {
		if p == root || strings.HasPrefix(p, root+string(filepath.Separator)) {
			return "stick", nil
		}
		return "computer", nil
	}
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// A B2-family drive gets its b2Export/music folder when the first album is
// written, not before; albums go in Artist/Album folders.
func TestB2MakesItsFolders(t *testing.T) {
	fakeFAT(t, "msdos", nil)
	root := t.TempDir()
	onOwnVolume(t, root)
	d, err := Open(root, device.B2())
	if err != nil {
		t.Fatal(err)
	}
	music := filepath.Join(root, "b2Export", "music")
	if !d.MakeMusic || d.Music != music || len(d.Warnings) != 0 {
		t.Fatalf("%+v", d)
	}
	if _, err := os.Stat(filepath.Join(root, "b2Export")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("Open made a folder")
	}
	a := Album{Dir: "Dido/No Angel", Files: source(t, "01 Here With Me.flac", "02 Hunter.flac")}
	if d.Has(a.Dir) || d.Find(a) != "" {
		t.Fatal("found on an empty drive")
	}
	if res, err := d.WriteAlbum(context.Background(), a, Options{}); err != nil || res != Written {
		t.Fatal(res, err)
	}
	if d.MakeMusic || !d.Has(a.Dir) || d.Find(a) != a.Dir {
		t.Fatalf("after writing: %+v, found %q", d, d.Find(a))
	}
	if got := names(t, filepath.Join(music, "Dido", "No Angel")); !slices.Equal(got, []string{"01 Here With Me.flac", "02 Hunter.flac"}) {
		t.Errorf("tracks %q", got)
	}
	if got := names(t, music); !slices.Equal(got, []string{"Dido"}) {
		t.Errorf("music folder %q", got)
	}
	// Another album by the artist goes beside it; opening the drive again
	// finds the folders, from the drive or from them.
	b := Album{Dir: "Dido/Life for Rent", Files: source(t, "01 White Flag.mp3")}
	if _, err := d.WriteAlbum(context.Background(), b, Options{}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{root, filepath.Join(root, "b2Export"), music} {
		again, err := Open(path, device.B2())
		if err != nil || again.MakeMusic || again.Root != root || !again.Has(b.Dir) {
			t.Errorf("Open(%s) = %+v, %v", path, again, err)
		}
	}
	// Written again with Replace: the same folder, and nothing left over.
	if res, err := d.WriteAlbum(context.Background(), a, Options{Existing: Replace}); err != nil || res != Replaced {
		t.Fatal(res, err)
	}
	if got := names(t, music); !slices.Equal(got, []string{"Dido"}) {
		t.Errorf("music folder after replacing %q", got)
	}
	if got := names(t, filepath.Join(music, "Dido")); !slices.Equal(got, []string{"Life for Rent", "No Angel"}) {
		t.Errorf("artist folder %q", got)
	}
}

// An album found under another name in its artist folder: "Album [DL]", or
// "Album (2)".
func TestB2FindsInTheArtistFolder(t *testing.T) {
	fakeFAT(t, "msdos", nil)
	root := t.TempDir()
	onOwnVolume(t, root)
	d, err := Open(root, device.B2())
	if err != nil {
		t.Fatal(err)
	}
	a := Album{Dir: "Dido/No Angel [DL]", Files: source(t, "01 Here With Me.flac")}
	if _, err := d.WriteAlbum(context.Background(), a, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := d.Find(Album{Dir: "Dido/No Angel", Files: a.Files}); got != a.Dir {
		t.Errorf("found %q", got)
	}
	if got := d.Find(Album{Dir: "Other/No Angel", Files: a.Files}); got != "" {
		t.Errorf("found under another artist: %q", got)
	}
	// Added before as FLAC, now as MP3: the same album.
	if got := d.Find(Album{Dir: "Dido/No Angel [DL]", Files: []File{{Name: "01 HERE WITH ME.mp3"}}}); got != a.Dir {
		t.Errorf("another format: found %q", got)
	}
	if got := d.Find(Album{Dir: "Dido/No Angel [DL]", Files: []File{{Name: "01 Hunter.mp3"}}}); got != "" {
		t.Errorf("another album: found %q", got)
	}
}

// When an album fails, the artist folder made for it goes too; one that was
// already there stays.
func TestB2FailureTidiesTheArtistFolder(t *testing.T) {
	fakeFAT(t, "msdos", nil)
	root := t.TempDir()
	onOwnVolume(t, root)
	d, err := Open(root, device.B2())
	if err != nil {
		t.Fatal(err)
	}
	bad := Album{Dir: "Dido/No Angel", Files: []File{{Name: "01 Gone.flac", Source: filepath.Join(root, "missing"), Size: 1}}}
	if _, err := d.WriteAlbum(context.Background(), bad, Options{}); err == nil {
		t.Fatal("wrote a missing file")
	}
	// The first album failed: the folders made for it went too, to be made again.
	if _, err := os.Stat(filepath.Join(root, "b2Export")); !errors.Is(err, os.ErrNotExist) || !d.MakeMusic || d.Anchor() != root {
		t.Errorf("left the folders made for it: %v, %+v", err, d)
	}
	good := Album{Dir: "Dido/Life for Rent", Files: source(t, "01 White Flag.mp3")}
	if _, err := d.WriteAlbum(context.Background(), good, Options{}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.WriteAlbum(context.Background(), bad, Options{}); err == nil {
		t.Fatal("wrote a missing file")
	}
	if got := names(t, filepath.Join(d.Music, "Dido")); !slices.Equal(got, []string{"Life for Rent"}) {
		t.Errorf("artist folder %q", got)
	}
	if d.MakeMusic || d.Anchor() != d.Music {
		t.Errorf("%+v", d)
	}
}

// A leftover unfinished folder that can't be removed: the artist folder made
// for the album goes again.
func TestB2LeftoverTidiesTheArtistFolder(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a folder that can't be written to")
	}
	fakeFAT(t, "msdos", nil)
	root := t.TempDir()
	onOwnVolume(t, root)
	d, err := Open(root, device.B2())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.WriteAlbum(context.Background(), Album{Dir: "Dido/No Angel", Files: source(t, "01 A.mp3")}, Options{}); err != nil {
		t.Fatal(err)
	}
	stuck := filepath.Join(root, "b2Export", Unfinished) // beside music, where the import doesn't look
	if err := os.MkdirAll(filepath.Join(stuck, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(stuck, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(stuck, 0o755) })
	if _, err := d.WriteAlbum(context.Background(), Album{Dir: "Cher/Believe", Files: source(t, "01 A.mp3")}, Options{}); err == nil ||
		!strings.Contains(err.Error(), "left by an earlier run") {
		t.Fatalf("%v", err)
	}
	if got := names(t, d.Music); !slices.Equal(got, []string{"Dido"}) {
		t.Errorf("left %q", got)
	}
}

// The lock, free space and eject go by the drive's top until the music folder
// is made.
func TestB2LockBeforeTheFolders(t *testing.T) {
	fakeFAT(t, "msdos", nil)
	root := t.TempDir()
	onOwnVolume(t, root)
	d, err := Open(root, device.B2())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("LocalAppData", t.TempDir())
	unlock, err := d.Lock()
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if _, err := FreeSpace(d.Anchor()); err != nil {
		t.Error(err)
	}
	var at string
	e := Ejector{GOOS: "darwin", Mount: func(p string) (string, error) { at = p; return "", errors.New("stop here") }}
	_ = e.Eject(context.Background(), d)
	if at != root {
		t.Errorf("ejected by %q", at)
	}
}

func TestB2RefusesBadFolders(t *testing.T) {
	fakeFAT(t, "msdos", nil)
	root := t.TempDir()
	onOwnVolume(t, root)
	d, err := Open(root, device.B2())
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"No Angel", "Dido/No Angel/CD1", "Dido/", "/No Angel", "../No Angel", "Dido/._x"} {
		if _, err := d.WriteAlbum(context.Background(), Album{Dir: dir, Files: source(t, "01 A.mp3")}, Options{}); err == nil {
			t.Errorf("wrote %q", dir)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "b2Export")); !errors.Is(err, os.ErrNotExist) {
		t.Error("a refused album made the folders")
	}
	// A JB7 album's name with a "/" in it is refused as before.
	j := openJB7(t)
	if _, err := j.WriteAlbum(context.Background(), Album{Dir: "Dido/No Angel", Files: source(t, "A.mp3")}, Options{}); err == nil {
		t.Error("the JB7 took a nested folder")
	}
}

// The folders are only made at the top of a drive, where nothing is in the
// way, and not beside a JB7 backup.
func TestB2WhereFoldersCanBeMade(t *testing.T) {
	fakeFAT(t, "msdos", nil)
	root := t.TempDir()
	onOwnVolume(t, root)
	sub := filepath.Join(root, "Backups")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(sub, device.B2()); !errors.Is(err, ErrNotTop) {
		t.Errorf("a folder on the drive: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sub, "x"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(filepath.Join(sub, "x"), device.B2()); err == nil {
		t.Error("opened a file")
	}
	if err := os.WriteFile(filepath.Join(root, "b2Export"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(root, device.B2()); !errors.Is(err, ErrInTheWay) {
		t.Errorf("a file in the way: %v", err)
	}
	if err := os.Remove(filepath.Join(root, "b2Export")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "hardfi", "music"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(root, device.B2()); !errors.Is(err, ErrOtherPlayer) {
		t.Errorf("beside a JB7 backup: %v", err)
	}
	// A b2Export the player made beside it is used: the drive already has both.
	if err := os.MkdirAll(filepath.Join(root, "b2Export", "music"), 0o755); err != nil {
		t.Fatal(err)
	}
	if d, err := Open(root, device.B2()); err != nil || d.MakeMusic {
		t.Errorf("%+v %v", d, err)
	}
	// Inside an album: say to give the drive.
	if err := os.MkdirAll(filepath.Join(root, "b2Export", "music", "Dido", "No Angel"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(filepath.Join(root, "b2Export", "music", "Dido"), device.B2()); !errors.Is(err, ErrInsideMusic) {
		t.Errorf("inside the music folder: %v", err)
	}
	// A drive that can't be read.
	volumeOf = func(string) (string, error) { return "", errors.New("gone") }
	if _, err := Open(sub, device.B2()); err == nil || !strings.Contains(err.Error(), "gone") {
		t.Errorf("%v", err)
	}
}

func TestB2MakeFails(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a folder that can't be written to")
	}
	fakeFAT(t, "msdos", nil)
	root := t.TempDir()
	onOwnVolume(t, root)
	d, err := Open(root, device.B2())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(root, 0o755) })
	if _, err := d.WriteAlbum(context.Background(), Album{Dir: "A/B", Files: source(t, "01 A.mp3")}, Options{}); err == nil ||
		!strings.Contains(err.Error(), "can't make") {
		t.Errorf("%v", err)
	}
	if err := os.Chmod(root, 0o755); err != nil {
		t.Fatal(err)
	}
	// The artist folder can't be made.
	if err := os.MkdirAll(d.Music, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(d.Music, 0o555); err != nil {
		t.Fatal(err)
	}
	d.MakeMusic = false
	t.Cleanup(func() { _ = os.Chmod(d.Music, 0o755) })
	if _, err := d.WriteAlbum(context.Background(), Album{Dir: "A/B", Files: source(t, "01 A.mp3")}, Options{}); err == nil {
		t.Error("wrote into a read-only folder")
	}
}

// A cover goes only to a player that shows one: never into a JB7's album.
func TestCoverOnlyWhereShown(t *testing.T) {
	for _, p := range []device.Profile{device.JB7(), device.B2()} {
		music := t.TempDir()
		d := &Drive{Root: music, Music: music, Profile: p}
		files := source(t, "01 Hunter.mp3")
		a := Album{Dir: "Dido   No Angel", Files: files, Cover: File{Source: files[0].Source, Name: "cover.jpg", Size: files[0].Size}}
		if p.Nested {
			a.Dir = "Dido/No Angel"
		}
		if _, err := d.WriteAlbum(context.Background(), a, Options{}); err != nil {
			t.Fatal(err)
		}
		want := []string{"01 Hunter.mp3"}
		if p.Cover != "" {
			want = append(want, "cover.jpg")
		}
		if got := names(t, filepath.Join(music, filepath.FromSlash(a.Dir))); !slices.Equal(got, want) {
			t.Errorf("%s: %q", p.ID, got)
		}
	}
}

// A drive bigger than the player reads, or set up with the GPT scheme, is
// warned about (not refused: the rules are still to be checked on a player);
// what can't be read isn't. The JB7 has no such rules.
func TestDriveShapeWarnings(t *testing.T) {
	fakeFAT(t, "msdos", nil)
	root := t.TempDir()
	onOwnVolume(t, root)
	for _, c := range []struct {
		size   uint64
		scheme string
		want   []string
	}{
		{8e9, schemeMBR, nil},
		{0, "", nil},
		{2e12, schemeMBR, nil},    // sold as 2 TB
		{2 << 40, schemeMBR, nil}, // the limit itself
		{2<<40 + 1, schemeMBR, []string{"the drive is 2.2 TB"}},
		{4e12, schemeMBR, []string{"the drive is 4.0 TB, and the player reads drives of 2 TB or less"}},
		{64e9, schemeGPT, []string{"MBR) scheme: formatting the drive again with that scheme fixes it, but erases everything on it"}},
		{3e12, schemeGPT, []string{"3.0 TB", "GPT"}},
	} {
		diskShapeOf = func(string) (uint64, string) { return c.size, c.scheme }
		d, err := Open(root, device.B2())
		if err != nil {
			t.Fatal(err)
		}
		if len(d.Warnings) != len(c.want) {
			t.Errorf("%d %s: %q", c.size, c.scheme, d.Warnings)
			continue
		}
		for i, w := range c.want {
			if !strings.Contains(d.Warnings[i], w) {
				t.Errorf("%d %s: %q, want %q", c.size, c.scheme, d.Warnings[i], w)
			}
		}
	}
	if sizeName(64e9) != "64 GB" {
		t.Error(sizeName(64e9))
	}
	diskShapeOf = func(string) (uint64, string) { t.Fatal("the system asked for a JB7's drive"); return 0, "" }
	if w := shapeWarnings(root, device.JB7().MaxDrive, device.JB7().MBR); w != nil {
		t.Errorf("JB7: %q", w)
	}
}

func TestPlistAndSchemes(t *testing.T) {
	plist := []byte("<dict>\n\t<key>Content</key>\n\t<string>GUID_partition_scheme</string>\n\t<key>Other</key><string>x</string>\n</dict>")
	if plistString(plist, "Content") != "GUID_partition_scheme" || plistString(plist, "Missing") != "" {
		t.Error("plist read wrongly")
	}
	for content, want := range map[string]string{"FDisk_partition_scheme": schemeMBR, "GUID_partition_scheme": schemeGPT, "Windows_FAT_32": ""} {
		if got := macScheme(content); got != want {
			t.Errorf("%s: %q", content, got)
		}
	}
}

// An accented name written composed ("é") may be read back decomposed ("e"
// and an accent), as macOS can on a FAT drive: it's still the file written,
// and an album already there is still found.
func TestAccentsEitherWay(t *testing.T) {
	composed, decomposed := "05 Sleepy Joe's Caf\u00e9.flac", "05 Sleepy Joe's Cafe\u0301.flac"
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, decomposed), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := tidy(dir, map[string]bool{composed: true}); err != nil {
		t.Errorf("tidy: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "05 Sleepy Joe's Cafe.flac"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := tidy(dir, map[string]bool{composed: true}); err == nil || !strings.Contains(err.Error(), "wasn't written") {
		t.Errorf("a different name beside it: %v", err)
	}

	fakeFAT(t, "msdos", nil)
	root := t.TempDir()
	onOwnVolume(t, root)
	d, err := Open(root, device.B2())
	if err != nil {
		t.Fatal(err)
	}
	album := filepath.Join(root, "b2Export", "music", "Bjo\u0308rk", "Debut [Cafe\u0301]")
	if err := os.MkdirAll(album, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(album, "01 Human Behavio\u0301ur.mp3"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	a := Album{Dir: "Bj\u00f6rk/Debut [Caf\u00e9]", Files: []File{{Name: "01 Human Behavi\u00f3ur.flac"}}}
	if got := d.Find(a); norm.NFC.String(got) != a.Dir {
		t.Errorf("Find = %q", got)
	}
}

// Another album by an artist whose folder is there in the other Unicode form
// goes in that folder, not a second one beside it (Linux and Windows look
// names up byte for byte).
func TestAccentedArtistFolder(t *testing.T) {
	fakeFAT(t, "msdos", nil)
	root := t.TempDir()
	onOwnVolume(t, root)
	d, err := Open(root, device.B2())
	if err != nil {
		t.Fatal(err)
	}
	music := filepath.Join(root, "b2Export", "music")
	if err := os.MkdirAll(filepath.Join(music, "Bjo\u0308rk", "Debut"), 0o755); err != nil {
		t.Fatal(err)
	}
	a := Album{Dir: "Bj\u00f6rk/Post", Files: source(t, "01 Army of Me.flac")}
	if _, err := d.WriteAlbum(context.Background(), a, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := names(t, music); len(got) != 1 {
		t.Errorf("artist folders %q", got)
	}
}
