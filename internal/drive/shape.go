package drive

import (
	"fmt"
	"regexp"
)

// Partition schemes, as diskShape reads them.
const (
	schemeMBR = "mbr"
	schemeGPT = "gpt"
)

// diskShapeOf is diskShape, but for tests.
var diskShapeOf = diskShape

// shapeWarnings: what about the drive holding path breaks the player's
// rules (its size, its partition scheme), said plainly. What can't be read
// isn't warned about. The size is the FAT volume's, not the whole disk's: on
// a usual drive (512-byte sectors) a FAT32 volume can't pass 2 TiB anyway, so
// this catches a big drive formatted whole.
func shapeWarnings(path string, maxDrive uint64, mbr bool) []string {
	if maxDrive == 0 && !mbr {
		return nil // no rules to check (the JB7): nothing is asked of the system
	}
	size, scheme := diskShapeOf(path)
	var w []string
	if maxDrive > 0 && size > maxDrive {
		w = append(w, fmt.Sprintf("the drive is %s, and the player reads drives of 2 TB or less: use a smaller drive",
			sizeName(size)))
	}
	if mbr && scheme == schemeGPT {
		w = append(w, "the drive is set up with the GUID (GPT) scheme, and the player reads drives set up with the "+
			"Master Boot Record (MBR) scheme: formatting the drive again with that scheme fixes it, but erases "+
			"everything on it")
	}
	return w
}

// sizeName is a drive's size, as drives are sold ("2.5 TB").
func sizeName(b uint64) string {
	if b >= 1e12 {
		return fmt.Sprintf("%.1f TB", float64(b)/1e12)
	}
	return fmt.Sprintf("%.0f GB", float64(b)/1e9)
}

// plistString is the string a macOS plist gives for key, or "".
func plistString(plist []byte, key string) string {
	m := regexp.MustCompile(`<key>` + regexp.QuoteMeta(key) + `</key>\s*<string>([^<]*)</string>`).FindSubmatch(plist)
	if m == nil {
		return ""
	}
	return string(m[1])
}

// macScheme names a whole disk's partition scheme from what diskutil says of
// it (its Content), or "" if it's neither.
func macScheme(content string) string {
	switch content {
	case "FDisk_partition_scheme":
		return schemeMBR
	case "GUID_partition_scheme":
		return schemeGPT
	}
	return ""
}
