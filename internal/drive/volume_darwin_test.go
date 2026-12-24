package drive

import (
	"errors"
	"testing"
)

// diskutil's answers give the volume's disk, then that disk's scheme; a disk
// with no partitions, or diskutil failing, gives none.
func TestDiskShapeMac(t *testing.T) {
	old := diskutil
	t.Cleanup(func() { diskutil = old })
	vol := "<key>DeviceIdentifier</key><string>disk4s1</string><key>ParentWholeDisk</key><string>disk4</string>"
	for _, c := range []struct {
		vol, whole string
		volErr     error
		want       string
	}{
		{vol, "<key>Content</key><string>FDisk_partition_scheme</string>", nil, schemeMBR},
		{vol, "<key>Content</key><string>GUID_partition_scheme</string>", nil, schemeGPT},
		{vol, "", nil, ""},
		{"<key>DeviceIdentifier</key><string>disk4</string><key>ParentWholeDisk</key><string>disk4</string>", "", nil, ""},
		{"", "", errors.New("no diskutil"), ""},
	} {
		diskutil = func(of string) ([]byte, error) {
			if of == "disk4" {
				if c.whole == "" {
					return nil, errors.New("no such disk")
				}
				return []byte(c.whole), nil
			}
			return []byte(c.vol), c.volErr
		}
		size, scheme := diskShape(t.TempDir())
		if scheme != c.want || size == 0 {
			t.Errorf("%q: %d %q", c.vol, size, scheme)
		}
	}
	diskutil = func(string) ([]byte, error) {
		t.Fatal("diskutil asked about a volume that isn't there")
		return nil, nil
	}
	if size, scheme := diskShape("/not/there"); size != 0 || scheme != "" {
		t.Errorf("missing: %d %q", size, scheme)
	}
}
