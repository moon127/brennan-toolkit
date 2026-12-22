//go:build !windows

package library

import "io/fs"

// hiddenByAttribute: only Windows has a hidden attribute; elsewhere a leading
// dot is what hides a file (see skip).
func hiddenByAttribute(fs.DirEntry) bool { return false }
