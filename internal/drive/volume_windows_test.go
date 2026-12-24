package drive

import "testing"

// The real check, on the test machine's own disk: it has a size, and is set up
// with one scheme or the other.
func TestDiskShapeWindows(t *testing.T) {
	size, scheme := diskShape(t.TempDir())
	if size == 0 || (scheme != schemeMBR && scheme != schemeGPT) {
		t.Errorf("%d %q", size, scheme)
	}
	if size, scheme := diskShape(`Z:\not\there`); size != 0 || scheme != "" {
		t.Errorf("a missing drive: %d %q", size, scheme)
	}
}
