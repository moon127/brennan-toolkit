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

// fakeShare makes every path read as on the network share name ("" for a
// disk of this computer's).
func fakeShare(t *testing.T, name string, err error) {
	t.Helper()
	old := share
	t.Cleanup(func() { share = old })
	share = func(string) (string, error) { return name, err }
}

// A player's network share must be on a network drive, and be the share
// itself: its top is the music folder, with no checks for a USB drive.
func TestOpenShare(t *testing.T) {
	fakeFAT(t, "smbfs", nil)
	root := t.TempDir()
	onOwnVolume(t, root)

	fakeShare(t, "", nil)
	if _, err := Open(root, device.B2Share()); !errors.Is(err, ErrNotShare) {
		t.Errorf("a local folder: %v", err)
	}
	fakeShare(t, "Media", nil) // a NAS's share: not the player's
	if _, err := Open(root, device.B2Share()); !errors.Is(err, ErrOtherShare) || !strings.Contains(err.Error(), `"Media"`) {
		t.Errorf("another share: %v", err)
	}
	fakeShare(t, "MUSIC", nil)
	if _, err := Open(root, device.B2Share()); err != nil {
		t.Errorf("MUSIC: %v", err)
	}
	fakeShare(t, "", errors.New("no statfs"))
	if _, err := Open(root, device.B2Share()); err == nil || !strings.Contains(err.Error(), "no statfs") {
		t.Errorf("can't tell: %v", err)
	}

	fakeShare(t, "music", nil)
	d, err := Open(root, device.B2Share())
	if err != nil {
		t.Fatal(err)
	}
	if d.Root != root || d.Music != root || d.MakeMusic || len(d.Warnings) != 0 || d.Format != "smbfs" || d.Free != 1<<30 {
		t.Errorf("%+v", d)
	}
	if d.Anchor() != root {
		t.Errorf("anchor %s", d.Anchor())
	}

	// A folder inside the share would get albums the player never lists.
	artist := filepath.Join(root, "Dido")
	if err := os.Mkdir(artist, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(artist, device.B2Share()); !errors.Is(err, ErrShareFolder) {
		t.Errorf("a folder in it: %v", err)
	}
	old := volumeOf
	volumeOf = func(string) (string, error) { return "", errors.New("gone") }
	if _, err := Open(root, device.B2Share()); err == nil || !strings.Contains(err.Error(), "can't read the share") {
		t.Errorf("unreadable: %v", err)
	}
	volumeOf = old
	fakeFAT(t, "", errors.New("statfs failed"))
	if _, err := Open(root, device.B2Share()); err == nil || !strings.Contains(err.Error(), "statfs failed") {
		t.Errorf("no format: %v", err)
	}
}

// Chose the USB drive player, but gave the network share: said so.
func TestUSBPlayerGivenShare(t *testing.T) {
	fakeFAT(t, "smbfs", nil)
	fakeShare(t, "music", nil)
	root := t.TempDir()
	onOwnVolume(t, root)
	if _, err := Open(root, device.B2()); !errors.Is(err, ErrNotFAT) || !errors.Is(err, ErrIsShare) {
		t.Errorf("%v", err)
	}
	fakeShare(t, "", nil)
	if _, err := Open(root, device.B2()); !errors.Is(err, ErrNotFAT) || errors.Is(err, ErrIsShare) {
		t.Errorf("%v", err)
	}
	// GNOME's shares are FUSE folders: still said to be a share.
	fakeFAT(t, "fuse", nil)
	fakeShare(t, "music", nil)
	if _, err := Open(root, device.B2()); !errors.Is(err, ErrIsShare) {
		t.Errorf("fuse: %v", err)
	}
}

// Albums go straight into the share's Artist/Album folders, through a hidden
// unfinished folder (the player lists the share's top folders as artists),
// leaving no macOS ._ files and, when stopped, nothing at all.
func TestWriteToShare(t *testing.T) {
	fakeFAT(t, "smbfs", nil)
	fakeShare(t, "music", nil)
	root := t.TempDir()
	onOwnVolume(t, root)
	d, err := Open(root, device.B2Share())
	if err != nil {
		t.Fatal(err)
	}
	a := Album{Dir: "Dido/No Angel", Files: source(t, "01 Here With Me.m4a", "02 Hunter.m4a")}
	var during []string
	progress := func(p Progress) {
		if p.Index == 1 && !p.Copied {
			during = names(t, root)
			// macOS's SMB client leaves one of these beside each folder it makes.
			if err := os.WriteFile(filepath.Join(root, "._Dido"), []byte{0, 5, 22, 7}, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if res, err := d.WriteAlbum(context.Background(), a, Options{Progress: progress}); err != nil || res != Written {
		t.Fatal(res, err)
	}
	if len(during) != 2 || !strings.HasPrefix(during[0], ".Brennan Toolkit unfinished album ") || during[1] != "Dido" {
		t.Errorf("while writing: %q", during)
	}
	if got := names(t, root); !slices.Equal(got, []string{"Dido"}) {
		t.Errorf("share top %q", got)
	}
	if got := names(t, filepath.Join(root, "Dido", "No Angel")); !slices.Equal(got, []string{"01 Here With Me.m4a", "02 Hunter.m4a"}) {
		t.Errorf("album %q", got)
	}
	if !d.Has(a.Dir) || d.Find(a) != a.Dir {
		t.Errorf("not found again")
	}
	if res, err := d.WriteAlbum(context.Background(), a, Options{}); err != nil || res != Skipped {
		t.Errorf("again: %v %v", res, err)
	}

	// Stopped part-way: no half album, and no empty artist folder (the player
	// would list it as an artist with no albums).
	ctx, cancel := context.WithCancel(context.Background())
	b := Album{Dir: "Moby/Play", Files: source(t, "01 Honey.m4a", "02 Find My Baby.m4a")}
	stop := func(p Progress) {
		if p.Index == 2 {
			cancel()
		}
	}
	if _, err := d.WriteAlbum(ctx, b, Options{Progress: stop}); !errors.Is(err, context.Canceled) {
		t.Fatalf("stopped: %v", err)
	}
	if got := names(t, root); !slices.Equal(got, []string{"Dido"}) {
		t.Errorf("after stopping: %q", got)
	}
}

// shareVolume reads this computer's own disk as local.
func TestRemoteVolumeLocal(t *testing.T) {
	name, err := shareVolume(t.TempDir())
	switch runtime.GOOS {
	case "darwin", "linux", "windows":
		if err != nil || name != "" {
			t.Errorf("%q %v", name, err)
		}
		if _, err := shareVolume(filepath.Join(t.TempDir(), "missing")); err == nil {
			t.Error("a missing folder read")
		}
	default:
		if err == nil {
			t.Error("no error on an unsupported system")
		}
	}
}

// Linux's network file systems, and GNOME's shares (gvfs).
func TestNetworkFS(t *testing.T) {
	for _, c := range []struct {
		fs, path string
		want     bool
	}{
		{"cifs", "/mnt/bb1", true}, {"smb2", "/mnt/bb1", true}, {"smbfs", "/mnt/bb1", true}, {"nfs", "/mnt/nas", true},
		{"fuse", "/run/user/1000/gvfs/smb-share:server=bb1,share=music", true},
		{"fuse", "/home/sam/sshfs", false}, {"vfat", "/media/sam/STICK", false}, {"ext4", "/home/sam", false},
	} {
		if got := networkFS(c.fs, c.path); got != c.want {
			t.Errorf("%s at %s: %v", c.fs, c.path, got)
		}
	}
}

// GNOME's Files mounts every share in one FUSE volume: the share is a folder
// of gvfs, and a folder inside it is refused.
func TestOpenGvfsShare(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("gvfs's folder names hold a colon, which Windows refuses")
	}
	fakeFAT(t, "fuse", nil)
	fakeShare(t, "music", nil)
	old := volumeOf
	t.Cleanup(func() { volumeOf = old })
	volumeOf = func(string) (string, error) { return "gvfs", nil } // all one volume
	gvfs := filepath.Join(t.TempDir(), "gvfs")
	share := filepath.Join(gvfs, "smb-share:server=bb1,share=music")
	artist := filepath.Join(share, "Dido")
	if err := os.MkdirAll(artist, 0o755); err != nil {
		t.Fatal(err)
	}
	if d, err := Open(share, device.B2Share()); err != nil || d.Music != share {
		t.Errorf("the share: %+v %v", d, err)
	}
	if _, err := Open(artist, device.B2Share()); !errors.Is(err, ErrShareFolder) || !strings.Contains(err.Error(), share) {
		t.Errorf("a folder in it: %v", err)
	}
	if got := gvfsShare(filepath.Join(artist, "Album")); got != share {
		t.Errorf("gvfsShare: %s", got)
	}
	if got := gvfsShare("/nowhere"); got != "/nowhere" {
		t.Errorf("gvfsShare outside: %s", got)
	}
}

// A share's name, from where it's mounted.
func TestShareFromSource(t *testing.T) {
	for src, want := range map[string]string{
		"//root@192.168.1.50/music": "music", "//ROOT@bb1._smb._tcp.local/Music%20Box": "Music Box",
		`\\bb1\music\`: "music", "//bb1/music/": "music", "nas:/export/music": "music", "nas:music": "music", "music": "music",
		"//bad/%zz": "%zz",
	} {
		if got := shareFromSource(src); got != want {
			t.Errorf("%s: %q", src, got)
		}
	}
}

// The source of the mount holding a path, from Linux's mountinfo.
func TestMountSource(t *testing.T) {
	info := `22 1 8:1 / / rw - ext4 /dev/sda1 rw
40 22 0:50 / /mnt/bb1 rw,relatime - cifs //192.168.1.50/music rw,vers=3.0
41 22 0:51 / /mnt/my\040nas rw - cifs //nas/Media rw
short line
42 22 0:52 / /mnt/odd rw no-dash-here
`
	for path, want := range map[string]string{
		"/mnt/bb1": "//192.168.1.50/music", "/mnt/bb1/Dido": "//192.168.1.50/music", "/mnt/my nas": "//nas/Media",
		"/home/sam": "/dev/sda1", "/mnt/bb10": "/dev/sda1",
	} {
		if got := mountSource(info, path); got != want {
			t.Errorf("%s: %q", path, got)
		}
	}
	if got := mountSource("", "/x"); got != "" {
		t.Errorf("empty: %q", got)
	}
}

// Only a gvfs SMB folder names a share: not a phone or an SFTP folder.
func TestGvfsShareName(t *testing.T) {
	for path, want := range map[string]string{
		"/run/user/1000/gvfs/smb-share:server=bb1,share=music":          "music",
		"/run/user/1000/gvfs/smb-share:server=bb1,share=music/Dido":     "music",
		"/run/user/1000/gvfs/smb-share:domain=W,server=nas,share=Media": "Media",
		"/run/user/1000/gvfs/smb-share:server=nas,share=my%20music":     "my music",
		"/run/user/1000/gvfs/smb-share:server=nas,share=%zz":            "%zz",
		"/run/user/1000/gvfs/smb-share:server=nas":                      "",
		"/run/user/1000/gvfs/mtp:host=Phone":                            "",
		"/run/user/1000/gvfs/sftp:host=pi":                              "",
		"/run/user/1000/gvfs/nocolon":                                   "",
	} {
		if got := gvfsShareName(filepath.FromSlash(path)); got != want {
			t.Errorf("%s: %q", path, got)
		}
	}
}

// A share that's gone (the player off the network) isn't written to: on
// Linux, its folder is then an empty one on this computer's disk.
func TestWriteToShareGone(t *testing.T) {
	fakeFAT(t, "smbfs", nil)
	fakeShare(t, "music", nil)
	root := t.TempDir()
	onOwnVolume(t, root)
	d, err := Open(root, device.B2Share())
	if err != nil {
		t.Fatal(err)
	}
	fakeShare(t, "", nil)
	a := Album{Dir: "Dido/No Angel", Files: source(t, "01 Here With Me.m4a")}
	if _, err := d.WriteAlbum(context.Background(), a, Options{}); !errors.Is(err, ErrNotShare) {
		t.Errorf("%v", err)
	}
	if got := names(t, root); len(got) != 0 {
		t.Errorf("wrote %q", got)
	}
}

// Another computer's unfinished folder is left while it may still be writing,
// and removed once a day old; on a share, the end's tidying looks at its top
// only, not the player's whole library.
func TestShareStaleAndClean(t *testing.T) {
	fakeFAT(t, "smbfs", nil)
	fakeShare(t, "music", nil)
	root := t.TempDir()
	onOwnVolume(t, root)
	d, err := Open(root, device.B2Share())
	if err != nil {
		t.Fatal(err)
	}
	fresh := filepath.Join(root, ".Brennan Toolkit unfinished album OTHERPC1")
	stale := filepath.Join(root, ".Brennan Toolkit unfinished album OLDRUN01")
	theirs := filepath.Join(root, "Moby", "Play")
	for _, dir := range []string{fresh, stale, theirs} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-2 * staleAfter)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	double := append([]byte{}, appleDouble...)
	for _, p := range []string{filepath.Join(root, "._Moby"), filepath.Join(theirs, "._01 Honey.flac")} {
		if err := os.WriteFile(p, double, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := Album{Dir: "Dido/No Angel", Files: source(t, "01 Here With Me.m4a")}
	if _, err := d.WriteAlbum(context.Background(), a, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := names(t, root); !slices.Equal(got, []string{".Brennan Toolkit unfinished album OTHERPC1", "._Moby", "Dido", "Moby"}) {
		t.Errorf("after writing: %q", got)
	}
	d.Clean()
	if got := names(t, root); !slices.Equal(got, []string{".Brennan Toolkit unfinished album OTHERPC1", "Dido", "Moby"}) {
		t.Errorf("after tidying: %q", got)
	}
	if got := names(t, theirs); !slices.Equal(got, []string{"._01 Honey.flac"}) {
		t.Errorf("the player's album was tidied: %q", got)
	}
}

// A share's Drive made without a run's code (as callers' tests make one) has
// no trailing space in its unfinished folder's name, which Windows drops.
func TestUnfinishedName(t *testing.T) {
	d := &Drive{Profile: device.B2Share()}
	if got := d.unfinished(); got != ".Brennan Toolkit unfinished album" {
		t.Errorf("%q", got)
	}
	d.run = "ABCDEFGH"
	if got := d.unfinished(); got != ".Brennan Toolkit unfinished album ABCDEFGH" {
		t.Errorf("%q", got)
	}
	if got := (&Drive{Profile: device.B2()}).unfinished(); got != Unfinished {
		t.Errorf("%q", got)
	}
}

func TestOnPlayerShare(t *testing.T) {
	for name, want := range map[string]bool{"music": true, "Music": true, "Media": false, "": false} {
		fakeShare(t, name, nil)
		if OnPlayerShare("/x") != want {
			t.Errorf("%q", name)
		}
	}
	fakeShare(t, "music", errors.New("gone"))
	if OnPlayerShare("/x") {
		t.Error("an error read as the share")
	}
}
