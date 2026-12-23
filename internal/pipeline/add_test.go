package pipeline

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/drive"
	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/transfer"
)

// makeFiles makes empty files (and their folders) under root.
func makeFiles(t *testing.T, root string, paths ...string) {
	t.Helper()
	for _, p := range paths {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNewStaging(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TEMP", tmp)
	t.Setenv("TMP", tmp)
	old := filepath.Join(tmp, stagingPrefix+"old")
	recent := filepath.Join(tmp, stagingPrefix+"recent")
	for _, d := range []string{old, recent} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	day := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(old, day, day); err != nil {
		t.Fatal(err)
	}
	dir, err := newStaging()
	if err != nil || !strings.HasPrefix(filepath.Base(dir), stagingPrefix) {
		t.Fatalf("%s %v", dir, err)
	}
	if _, err := os.Stat(old); !errors.Is(err, fs.ErrNotExist) {
		t.Error("a day-old folder wasn't removed")
	}
	if _, err := os.Stat(recent); err != nil {
		t.Error("a recent one was removed (another run may be using it)")
	}
}

func TestConvertNote(t *testing.T) {
	mp3, wav := encode.Target{Format: encode.MP3}, encode.Target{Format: encode.CDWAV}
	files := make([]drive.File, 3)
	all := transfer.Item{Album: drive.Album{Files: files}, Convert: []transfer.Convert{{Target: mp3}, {Target: mp3}, {Target: mp3}}}
	if got := convertNote(all); got != "converted to MP3 320k" {
		t.Errorf("all: %q", got)
	}
	mixed := transfer.Item{Album: drive.Album{Files: files}, Convert: []transfer.Convert{{Target: mp3}, {Target: wav}, {Target: mp3}}}
	if got := convertNote(mixed); got != "2 tracks converted to MP3 320k, 1 to CD-quality WAV" {
		t.Errorf("mixed: %q", got)
	}
	if got := convertCounts(mixed, ""); got != "2 tracks to MP3 320k, 1 to CD-quality WAV" {
		t.Errorf("progress: %q", got)
	}
}

// Failures to tidy are harmless, so they're mentioned, not errors.
func TestTidyFailed(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs Unix permissions")
	}
	drv := t.TempDir()
	makeFiles(t, drv, "hardfi/music/A   B/.DS_Store")
	dir := filepath.Join(drv, "hardfi", "music", "A   B")
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	var out strings.Builder
	tidy(func(f string, a ...any) { fmt.Fprintf(&out, f, a...) },
		&drive.Drive{Root: drv, Music: device.JB7().MusicPath(drv), Profile: device.JB7()}, false)
	if !strings.Contains(out.String(), "couldn't remove hardfi/music/A   B/.DS_Store") {
		t.Error(out.String())
	}
	// A drive gone read-only lists a few, not hundreds.
	for i := range 8 {
		makeFiles(t, drv, fmt.Sprintf("hardfi/music/C   D/x%d/Thumbs.db", i))
	}
	for i := range 8 {
		_ = os.Chmod(filepath.Join(drv, "hardfi", "music", "C   D", fmt.Sprintf("x%d", i)), 0o555)
		t.Cleanup(func() { _ = os.Chmod(filepath.Join(drv, "hardfi", "music", "C   D", fmt.Sprintf("x%d", i)), 0o755) })
	}
	out.Reset()
	makeFiles(t, drv, ".Trashes/501/song.mp3")
	tidy(func(f string, a ...any) { fmt.Fprintf(&out, f, a...) },
		&drive.Drive{Root: drv, Music: device.JB7().MusicPath(drv), Profile: device.JB7()}, false)
	if strings.Count(out.String(), "couldn't remove") != 5 || !strings.Contains(out.String(), "  and 4 more\n") ||
		!strings.Contains(out.String(), "empty the Trash before ejecting") {
		t.Error(out.String())
	}
}
