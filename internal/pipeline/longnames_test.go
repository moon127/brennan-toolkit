package pipeline

import "github.com/moon127/brennan-toolkit/internal/drive"

// The tests write drives as Linux does, where a JB7 can read the id files
// written to them; the ones about macOS and Windows set this back (D55).
func init() { drive.ShortNamesGetLongEntries = true }
