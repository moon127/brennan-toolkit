package drive

import "testing"

func TestLinuxName(t *testing.T) {
	btrfs := int32(int64(0x9123683e) - 1<<32) // as a 32-bit system's Type holds it
	for magic, want := range map[uint32]string{0x4d44: "vfat", 0x01021997: "9p", uint32(btrfs): "btrfs", 0x1234: "other"} {
		if got := linuxName(magic); got != want {
			t.Errorf("linuxName(%#x) = %q, want %q", magic, got, want)
		}
	}
}
