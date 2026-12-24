package tagwrite

import "os"

// links is how many names the file has: not looked at on Windows, where hard
// links are rare and os.Lstat doesn't say.
func links(os.FileInfo) uint64 { return 1 }
