package drive

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// mountInfo lists Linux's mounts; a variable for tests.
var mountInfo = "/proc/self/mountinfo"

// shortNamesLongAt refines ShortNamesGetLongEntries for the drive holding
// path. On Linux it reads how the drive is mounted: the msdos driver writes no
// long names, and vfat with shortname=winnt writes none for a lowercase 8.3
// name such as "id" (D55). What can't be read keeps the default.
func shortNamesLongAt(path string) bool {
	if !ShortNamesGetLongEntries || runtime.GOOS != "linux" {
		return ShortNamesGetLongEntries
	}
	b, err := os.ReadFile(mountInfo)
	if err != nil {
		return true
	}
	return mountGivesLongNames(string(b), path)
}

// mountGivesLongNames reads mountinfo for the mount holding path (the longest
// mount point above it): false for msdos, or vfat with shortname=winnt.
func mountGivesLongNames(info, path string) bool {
	best, fstype, opts := "", "", ""
	for line := range strings.Lines(info) {
		f := strings.Fields(line)
		dash := -1
		for i, s := range f {
			if s == "-" {
				dash = i
				break
			}
		}
		if len(f) < 5 || dash < 0 || len(f) < dash+3 {
			continue
		}
		point := unescapeMount(f[4])
		if !within(path, point) || len(point) <= len(best) {
			continue
		}
		best, fstype = point, f[dash+1]
		opts = ""
		if len(f) > dash+3 {
			opts = f[dash+3]
		}
	}
	switch fstype {
	case "msdos":
		return false
	case "vfat":
		for o := range strings.SplitSeq(opts, ",") {
			if o == "shortname=winnt" {
				return false
			}
		}
	}
	return true
}

// within: path is point or below it.
func within(path, point string) bool {
	rel, err := filepath.Rel(point, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// unescapeMount undoes mountinfo's octal escapes (`\040` is a space).
func unescapeMount(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) && isOctal(s[i+1]) && isOctal(s[i+2]) && isOctal(s[i+3]) {
			b.WriteByte((s[i+1]-'0')<<6 | (s[i+2]-'0')<<3 | (s[i+3] - '0'))
			i += 3
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func isOctal(c byte) bool { return c >= '0' && c <= '7' }
