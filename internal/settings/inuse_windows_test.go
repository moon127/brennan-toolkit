package settings

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// On Windows a program reading the settings file stops it being replaced;
// Save waits for it, briefly.
func TestSaveWhileOpen(t *testing.T) {
	st := store(t)
	if err := st.Save(Settings{FFmpeg: "a"}); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join(st.Dir, file))
	if err != nil {
		t.Fatal(err)
	}
	go func() { time.Sleep(3 * retryWait); _ = f.Close() }()
	if err := st.Save(Settings{FFmpeg: "b"}); err != nil {
		t.Fatalf("save while open: %v", err)
	}
	if s, err := st.Load(); err != nil || s.FFmpeg != "b" {
		t.Errorf("%+v %v", s, err)
	}
}
