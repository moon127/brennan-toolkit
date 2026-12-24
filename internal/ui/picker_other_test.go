//go:build !darwin

package ui

import "testing"

// The folder dialog gets its title, folders only, and, when given,
// where to start.
func TestFolderOptions(t *testing.T) {
	const base = 2
	if got := len(folderOptions("t", "")); got != base {
		t.Errorf("no start: %d options, want %d", got, base)
	}
	if got := len(folderOptions("t", "/music")); got != base+1 {
		t.Errorf("start: %d options, want %d", got, base+1)
	}
}
