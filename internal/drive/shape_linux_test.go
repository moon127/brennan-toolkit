package drive

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// udev's record of the drive's device gives its partition table's type.
func TestDiskShapeLinux(t *testing.T) {
	dir := t.TempDir()
	old := udevData
	udevData = t.TempDir()
	t.Cleanup(func() { udevData = old })
	var st unix.Stat_t
	if err := unix.Stat(dir, &st); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(udevData, fmt.Sprintf("b%d:%d", unix.Major(st.Dev), unix.Minor(st.Dev)))
	for data, want := range map[string]string{"": "", "E:ID_FS_TYPE=vfat\nE:ID_PART_TABLE_TYPE=dos\n": schemeMBR,
		"E:ID_PART_TABLE_TYPE=gpt\n": schemeGPT, "E:ID_PART_ENTRY_SCHEME=dos\n": schemeMBR, "E:ID_PART_TABLE_TYPE=atari\n": ""} {
		_ = os.Remove(file)
		if data != "" {
			if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if size, scheme := diskShape(dir); scheme != want || size == 0 {
			t.Errorf("%q: %d %q", data, size, scheme)
		}
	}
	if _, scheme := diskShape(filepath.Join(dir, "missing")); scheme != "" {
		t.Error("a missing path has a scheme")
	}
}
