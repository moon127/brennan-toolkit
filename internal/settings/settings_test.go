package settings

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func store(t *testing.T) Store {
	t.Helper()
	return Store{Dir: filepath.Join(t.TempDir(), "Brennan Toolkit")}
}

func ptr[T any](v T) *T { return &v }

func TestSaveLoad(t *testing.T) {
	st := store(t)
	if s, err := st.Load(); err != nil || !reflect.DeepEqual(s, Settings{}) {
		t.Fatalf("no file yet: %+v %v", s, err)
	}
	want := Settings{
		Add: Add{Library: "/Users/sam/Music", Drive: "/Volumes/JB7STICK", Kind: "itunes", As: "mp3", Bitrate: "256k",
			IDFiles: "musicbrainz", Existing: "replace", Suffix: "[DL]", Numbered: ptr(true), Eject: ptr(false), PauseMS: ptr(0)},
		Shrink: Shrink{Folder: "/Users/sam/Music/iTunes", As: "aac", From: "all", Bitrate: "256k", Out: "/Users/sam/Small"},
		Fix:    Fix{Folder: "/Users/sam/Music", Backup: "/Volumes/Spare/Backup", DiscogsToken: "abcDEF123"},
		FFmpeg: "/opt/ffmpeg",
	}
	if err := st.Save(want); err != nil {
		t.Fatal(err)
	}
	// A 0 pause and "don't eject" are choices, kept apart from "not chosen".
	if got, err := st.Load(); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v", got, err)
	}
	b, _ := os.ReadFile(filepath.Join(st.Dir, file))
	for _, s := range []string{`"suffix": "[DL]"`, `"pauseMs": 0`, `"eject": false`} {
		if !strings.Contains(string(b), s) {
			t.Errorf("no %s in:\n%s", s, b)
		}
	}
	// Choices that delete are never kept.
	if strings.Contains(strings.ToLower(string(b)), "delete") {
		t.Errorf("file:\n%s", b)
	}
	// Saved again: replaced whole, no temporary files left.
	want.Add.Drive = `E:\`
	if err := st.Save(want); err != nil {
		t.Fatal(err)
	}
	if got, err := st.Load(); err != nil || got.Add.Drive != `E:\` {
		t.Errorf("got %+v, %v", got, err)
	}
	if entries, _ := os.ReadDir(st.Dir); len(entries) != 1 {
		t.Errorf("files left: %v", entries)
	}
}

// A shrink choice doesn't change the next add's, or the other way round.
func TestTasksApart(t *testing.T) {
	st := store(t)
	if err := st.Save(Settings{Add: Add{As: "wav", Bitrate: "320k"}, Shrink: Shrink{As: "flac", Bitrate: "256k"}}); err != nil {
		t.Fatal(err)
	}
	s, err := st.Load()
	if err != nil || s.Add.As != "wav" || s.Add.Bitrate != "320k" || s.Shrink.As != "flac" || s.Shrink.Bitrate != "256k" {
		t.Errorf("%+v %v", s, err)
	}
}

// A hand-edited file, or one from another version: values of the wrong type
// or that can't be used are dropped, unknown ones ignored, and the rest kept.
func TestLoadBadValues(t *testing.T) {
	st := store(t)
	put := func(s string) {
		t.Helper()
		if err := os.MkdirAll(st.Dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(st.Dir, file), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put(`{"add": {"drive": "/Volumes/X", "as": "flac", "pauseMs": "1s", "existing": "merge", "bitrate": "999k",
		"kind": "spotify", "idFiles": "tags", "eject": "yes", "numbered": true, "later": 1},
		"shrink": {"as": "wav", "from": "aac", "bitrate": "128k"}, "ffmpeg": 5, "version": 2}`)
	want := Settings{Add: Add{Drive: "/Volumes/X", IDFiles: "tags", Numbered: ptr(true)}, Shrink: Shrink{From: "aac", Bitrate: "128k"}}
	if s, err := st.Load(); err != nil || !reflect.DeepEqual(s, want) {
		t.Errorf("got %+v %v\nwant %+v", s, err, want)
	}
	for in, want := range map[string]*int{`-5`: nil, `60000`: ptr(60000), `60001`: nil, `250`: ptr(250)} {
		put(`{"add": {"pauseMs": ` + in + `}}`)
		if s, err := st.Load(); err != nil || !reflect.DeepEqual(s.Add.PauseMS, want) {
			t.Errorf("pause %s: %v %v", in, s.Add.PauseMS, err)
		}
	}
	// A Discogs token is letters and digits; anything else is dropped.
	for in, want := range map[string]string{`"abc123XYZ"`: "abc123XYZ", `" abc123\n"`: "abc123", `"abc 123"`: "", `"a\nb"`: "", `5`: ""} {
		put(`{"fix": {"discogsToken": ` + in + `, "folder": "/m"}}`)
		if s, err := st.Load(); err != nil || s.Fix.DiscogsToken != want || s.Fix.Folder != "/m" {
			t.Errorf("token %s: %+v %v", in, s.Fix, err)
		}
	}
	for in, want := range map[string]string{`"b2"`: "b2", `"b2-share"`: "b2-share", `"jb7"`: "jb7", `"b3"`: "", `7`: ""} {
		put(`{"add": {"device": ` + in + `, "drive": "/d"}}`)
		if s, err := st.Load(); err != nil || s.Add.Device != want || s.Add.Drive != "/d" {
			t.Errorf("device %s: %+v %v", in, s.Add, err)
		}
	}
	put(`{"add": {"as": "best"}}`) // Best sound (D53) is kept
	if s, err := st.Load(); err != nil || s.Add.As != "best" {
		t.Errorf("as best: %q %v", s.Add.As, err)
	}
	put(`{"add": 5, "shrink": {"as": "mp3"}}`)
	if s, err := st.Load(); err != nil || s.Shrink.As != "mp3" {
		t.Errorf("add of the wrong type: %+v %v", s, err)
	}
	// Damaged: the defaults, an error, and the next save replaces it.
	for _, bad := range []string{`{"add": `, ``, `[1]x`} {
		put(bad)
		if s, err := st.Load(); err == nil || !reflect.DeepEqual(s, Settings{}) || !strings.Contains(err.Error(), "the defaults are used") {
			t.Errorf("damaged %q: %+v %v", bad, s, err)
		}
	}
	if err := st.Save(Settings{Add: Add{Drive: "/Volumes/Y"}}); err != nil {
		t.Fatal(err)
	}
	if s, err := st.Load(); err != nil || s.Add.Drive != "/Volumes/Y" {
		t.Errorf("after saving over it: %+v %v", s, err)
	}
}

func TestErrors(t *testing.T) {
	// The settings folder's place is a file.
	f := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(f, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (Store{Dir: filepath.Join(f, "sub")}).Save(Settings{}); err == nil || !strings.Contains(err.Error(), "can't make the settings folder") {
		t.Errorf("save: %v", err)
	}
	// Unreadable settings (a folder in the file's place).
	st := Store{Dir: t.TempDir()}
	if err := os.Mkdir(filepath.Join(st.Dir, file), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Load(); err == nil || !strings.Contains(err.Error(), "can't read the settings") {
		t.Errorf("load: %v", err)
	}
	if err := st.Save(Settings{}); err == nil || !strings.Contains(err.Error(), "can't save the settings") {
		t.Errorf("save over a folder: %v", err)
	}
	// Writing fails (a full disk): nothing is left behind.
	st = store(t)
	old := write
	t.Cleanup(func() { write = old })
	write = func(f *os.File, _ []byte) error { _ = f.Close(); return errors.New("disk full") }
	if err := st.Save(Settings{}); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Errorf("write: %v", err)
	}
	if entries, _ := os.ReadDir(st.Dir); len(entries) != 0 {
		t.Errorf("left: %v", entries)
	}
	write = old
	if runtime.GOOS != "windows" && os.Getuid() != 0 {
		ro := t.TempDir()
		if err := os.Chmod(ro, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(ro, 0o700) })
		if err := (Store{Dir: ro}).Save(Settings{}); err == nil || !strings.Contains(err.Error(), "can't save the settings") {
			t.Errorf("read-only: %v", err)
		}
	}
	if st, err := Default(); err != nil || filepath.Base(st.Dir) != "Brennan Toolkit" {
		t.Errorf("%+v %v", st, err)
	}
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("AppData", "")
	if _, err := Default(); err == nil {
		t.Error("no config folder: no error")
	}
}

// Temporary files a crashed save left are removed, but not a new one, which
// may be another copy of the app's save.
func TestRemoveStale(t *testing.T) {
	st := store(t)
	if err := os.MkdirAll(st.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	stale, fresh := filepath.Join(st.Dir, file+".123"), filepath.Join(st.Dir, file+".456")
	for _, f := range []string{stale, fresh} {
		if err := os.WriteFile(f, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chtimes(stale, time.Now().Add(-2*time.Hour), time.Now().Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := st.Save(Settings{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); err == nil {
		t.Error("stale file kept")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Errorf("fresh file: %v", err)
	}
}

// Another error than "in use" isn't retried.
func TestRename(t *testing.T) {
	dir := t.TempDir()
	start := time.Now()
	if err := rename(filepath.Join(dir, "missing"), filepath.Join(dir, "to")); err == nil {
		t.Error("renamed a missing file")
	}
	if time.Since(start) > retryWait {
		t.Error("retried")
	}
	if inUse(errors.New("other")) {
		t.Error("any error in use")
	}
}
