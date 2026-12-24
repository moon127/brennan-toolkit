package tagwrite

import "os"

// linked: not looked at on Windows, where hard links are rare and os.Lstat
// doesn't say.
func linked(os.FileInfo) bool { return false }
