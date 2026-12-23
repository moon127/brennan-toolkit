package ui

import (
	"os"
	"testing"
)

// The icon that makes the folder dialog a normal app is there to be found.
// zenity's options can't be looked inside, so only the real dialog shows
// that WindowIcon (not Icon, which changes nothing about focus) is used.
func TestPickerIcon(t *testing.T) {
	if _, err := os.Stat(folderIcon); err != nil {
		t.Fatal(err)
	}
	if len(pickerOptions()) != 1 {
		t.Fatal(pickerOptions())
	}
}
