package pipeline

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moon127/brennan-toolkit/internal/fix"
)

func TestUndoFixesRefusesAJB7(t *testing.T) {
	// A run logged for a folder that's now on a JB7 drive (as a USB drive
	// mounted where it was): nothing is put back there.
	l := &fix.Log{Root: filepath.Join(t.TempDir(), "hardfi", "music", "Dido   No Angel")}
	err := UndoFixes(context.Background(), l, FixRun{}, func(string, ...any) { t.Error("said something") })
	if err == nil || !strings.Contains(err.Error(), "is on a JB7 drive") {
		t.Error(err)
	}
}
