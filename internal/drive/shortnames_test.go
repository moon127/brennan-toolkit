package drive

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

const sampleMounts = `22 1 8:2 / / rw,relatime shared:1 - ext4 /dev/sda2 rw
40 22 8:17 / /media/sam/JB7STICK rw,nosuid,nodev,relatime shared:60 - vfat /dev/sdb1 rw,uid=1000,fmask=0022,shortname=mixed,errors=remount-ro
41 22 8:33 / /media/sam/NT rw,relatime shared:61 - vfat /dev/sdc1 rw,codepage=437,shortname=winnt,utf8
42 22 8:49 / /mnt/dos rw,relatime shared:62 - msdos /dev/sdd1 rw,fmask=0022
43 22 8:65 / /media/sam/MY\040STICK rw,relatime shared:63 - vfat /dev/sde1 rw,shortname=lower
44 42 0:50 / /mnt/dos/inner rw,relatime - vfat /dev/sdf1 rw
broken line
`

// Only Linux mounts that write no long name for "id" lose it (D55).
func TestMountGivesLongNames(t *testing.T) {
	for path, want := range map[string]bool{
		"/media/sam/JB7STICK/hardfi/music": true,  // the default
		"/media/sam/NT/hardfi/music":       false, // shortname=winnt
		"/mnt/dos/hardfi/music":            false, // msdos
		"/media/sam/MY STICK/hardfi/music": true,  // escaped space; shortname=lower
		"/mnt/dos/inner/hardfi":            true,  // the deeper mount wins
		"/home/sam/music":                  true,  // not FAT: the default
		"/media/sam/NTX":                   true,  // a sibling, not under /media/sam/NT
	} {
		if got := mountGivesLongNames(sampleMounts, path); got != want {
			t.Errorf("%s: %v, want %v", path, got, want)
		}
	}
}

func TestShortNamesLongAt(t *testing.T) {
	old := ShortNamesGetLongEntries
	t.Cleanup(func() { ShortNamesGetLongEntries = old; mountInfo = "/proc/self/mountinfo" })
	ShortNamesGetLongEntries = false
	if shortNamesLongAt("/media/sam/JB7STICK") {
		t.Error("long names where the OS gives none")
	}
	ShortNamesGetLongEntries = true
	f := filepath.Join(t.TempDir(), "mountinfo")
	if err := os.WriteFile(f, []byte(sampleMounts), 0o600); err != nil {
		t.Fatal(err)
	}
	mountInfo = f
	wantNT := runtime.GOOS != "linux" // only Linux reads the mounts
	if got := shortNamesLongAt("/media/sam/NT/hardfi"); got != wantNT {
		t.Errorf("winnt mount: %v", got)
	}
	mountInfo = filepath.Join(t.TempDir(), "missing")
	if !shortNamesLongAt("/media/sam/NT/hardfi") {
		t.Error("unreadable mounts: not the default")
	}
}

func TestUnescapeMount(t *testing.T) {
	for in, want := range map[string]string{`/a\040b`: "/a b", `/a\134b`: `/a\b`, `/a\9b`: `/a\9b`, `/end\04`: `/end\04`} {
		if got := unescapeMount(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
