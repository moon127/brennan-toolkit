package pipeline

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/drive"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/probe"
)

// fakeDrive is a drive with a JB7-made music folder, and Env faked around it.
func fakeDrive(t *testing.T) (root string, locks *int) {
	t.Helper()
	root = t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "hardfi", "music"), 0o755); err != nil {
		t.Fatal(err)
	}
	orig := Env
	t.Cleanup(func() { Env = orig })
	locks = new(int)
	Env.OpenDrive = func(path string, p device.Profile) (*drive.Drive, error) {
		if path != root {
			return nil, fmt.Errorf("can't find %s: %w", path, os.ErrNotExist)
		}
		return &drive.Drive{Root: root, Music: p.MusicPath(root), Format: "msdos", Free: 1 << 20, Profile: p}, nil
	}
	Env.Lock = func(*drive.Drive) (func(), error) { *locks++; return func() { *locks-- }, nil }
	Env.DriveFree = func(*drive.Drive) (uint64, error) { return 1 << 30, nil }
	Env.Eject = func(context.Context, *drive.Drive) error { return nil }
	return root, locks
}

// album is a scanned album of two MP3s, as the GUI hands it over.
func album(t *testing.T) *library.Album {
	t.Helper()
	dir := t.TempDir()
	a := &library.Album{Dir: dir, Artist: "Dido", Title: "No Angel"}
	for i, title := range []string{"Here With Me", "Hunter"} {
		path := filepath.Join(dir, fmt.Sprintf("0%d %s.mp3", i+1, title))
		if err := os.WriteFile(path, []byte("mp3 "+title), 0o644); err != nil {
			t.Fatal(err)
		}
		a.Tracks = append(a.Tracks, &library.Track{Path: path, Name: filepath.Base(path), Size: int64(len("mp3 " + title)),
			Info: probe.Info{Codec: "mp3", Tags: probe.Tags{Title: title, Track: i + 1}}})
	}
	return a
}

func TestAddWithAUI(t *testing.T) {
	root, locks := fakeDrive(t)
	s, err := Open(root, device.JB7(), true, func(string, ...any) { t.Error("warned") })
	if err != nil {
		t.Fatal(err)
	}
	if *locks != 1 || s.Drive.Free != 1<<30 {
		t.Errorf("locks %d, free %d", *locks, s.Drive.Free)
	}
	var out strings.Builder
	say := func(f string, a ...any) { fmt.Fprintf(&out, f, a...) }
	a := album(t)
	// The GUI's dialog says no: nothing is written.
	var asked string
	no := UI{Say: say, Confirm: func(_ context.Context, q string) (bool, error) { asked = q; return false, nil }}
	if err := s.Add(context.Background(), []*library.Album{a}, AddOptions{IDFiles: IDFromTags}, no); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "hardfi", "music", "Dido   No Angel")
	if _, err := os.Stat(dir); err == nil || asked != "Write 1 album folder to "+root+"?" ||
		!strings.Contains(out.String(), "Nothing was written.") {
		t.Errorf("asked %q:\n%s", asked, out.String())
	}
	// A drive's warnings are said in the question too: the plan above may
	// have scrolled out of sight.
	s.Drive.Warnings = []string{"hardfi has a date"}
	if err := s.Add(context.Background(), []*library.Album{a}, AddOptions{IDFiles: IDFromTags}, no); err != nil ||
		asked != "Write 1 album folder to "+root+"? Warning: hardfi has a date." {
		t.Errorf("%v: asked %q", err, asked)
	}
	s.Drive.Warnings = nil
	// The dialog fails (the window closed): that error.
	gone := errors.New("window closed")
	failing := UI{Say: say, Confirm: func(context.Context, string) (bool, error) { return false, gone }}
	if err := s.Add(context.Background(), []*library.Album{a}, AddOptions{}, failing); !errors.Is(err, gone) {
		t.Errorf("confirm failed: %v", err)
	}
	// Yes, and eject.
	out.Reset()
	var steps [][2]int
	yes := UI{Say: say, Confirm: func(context.Context, string) (bool, error) { return true, nil },
		Progress: func(done, total int) { steps = append(steps, [2]int{done, total}) }}
	if err := s.Add(context.Background(), []*library.Album{a}, AddOptions{IDFiles: IDFromTags, Eject: true}, yes); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "Hunter.mp3")); err != nil || string(b) != "mp3 Hunter" {
		t.Errorf("%q %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "id")); err != nil {
		t.Error("no id file")
	}
	if !strings.Contains(out.String(), "Ejected: you can unplug the drive.") {
		t.Error(out.String())
	}
	// Stopped as it starts: the bar doesn't reach the end.
	ctx, cancel := context.WithCancel(context.Background())
	var stopped [][2]int
	stopping := UI{Say: say, Confirm: func(context.Context, string) (bool, error) { cancel(); return true, nil },
		Progress: func(done, total int) { stopped = append(stopped, [2]int{done, total}) }}
	if err := s.Add(ctx, []*library.Album{a}, AddOptions{IDFiles: IDFromTags, Existing: drive.Replace}, stopping); !errors.Is(err, context.Canceled) {
		t.Errorf("stopped: %v", err)
	}
	if last := stopped[len(stopped)-1]; last[0] == last[1] {
		t.Errorf("a stopped run's bar is full: %v", stopped)
	}
	// Progress goes from none to every track, in order.
	if len(steps) < 2 || steps[0][0] != 0 || steps[len(steps)-1][0] != steps[len(steps)-1][1] || steps[0][1] == 0 {
		t.Errorf("progress: %v", steps)
	}
	for i := 1; i < len(steps); i++ {
		if steps[i][0] < steps[i-1][0] {
			t.Errorf("progress went back: %v", steps)
		}
	}
	s.Close()
	if *locks != 0 {
		t.Errorf("still locked: %d", *locks)
	}
}

func TestOpen(t *testing.T) {
	root, locks := fakeDrive(t)
	// A dry run doesn't lock.
	s, err := Open(root, device.JB7(), false, nil)
	if err != nil || *locks != 0 {
		t.Fatalf("%v, locks %d", err, *locks)
	}
	s.Close()
	if _, err := Open(filepath.Join(root, "nope"), device.JB7(), true, nil); err == nil ||
		!strings.Contains(err.Error(), "is the drive plugged in?") {
		t.Errorf("missing drive: %v", err)
	}
	Env.Lock = func(*drive.Drive) (func(), error) { return nil, fmt.Errorf("%s: %w", root, drive.ErrBusy) }
	if _, err := Open(root, device.JB7(), true, nil); !errors.Is(err, drive.ErrBusy) {
		t.Errorf("busy: %v", err)
	}
	var warned string
	Env.Lock = func(*drive.Drive) (func(), error) { return nil, errors.New("read-only cache") }
	if _, err := Open(root, device.JB7(), true, func(f string, a ...any) { warned = fmt.Sprintf(f, a...) }); err != nil ||
		!strings.Contains(warned, "Going on without it") {
		t.Errorf("%v, warned %q", err, warned)
	}
	makeFiles(t, root, "hardfi/music/A   B/x.mp3") // a source folder exists: it was checked first
	s, _ = Open(root, device.JB7(), false, nil)
	if !s.Holds(filepath.Join(root, "hardfi")) || !s.Holds(filepath.Join(root, "hardfi", "music", "A   B")) ||
		s.Holds(t.TempDir()) {
		t.Error("Holds")
	}
}

func TestSessionEject(t *testing.T) {
	root, _ := fakeDrive(t)
	makeFiles(t, root, ".DS_Store")
	s, err := Open(root, device.JB7(), true, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var out strings.Builder
	if err := s.Eject(context.Background(), func(f string, a ...any) { fmt.Fprintf(&out, f, a...) }); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Tidied up") || !strings.Contains(out.String(), "Ejected") {
		t.Error(out.String())
	}
}

func TestText(t *testing.T) {
	for got, want := range map[string]string{
		Plural(1, "track"): "1 track", Plural(12345, "track"): "12,345 tracks",
		Size(999): "999 bytes", Size(3_200_000): "3.2 MB",
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// What the GUI may leave out or do twice doesn't crash it, and the free space
// is read again before each task.
func TestSessionSafety(t *testing.T) {
	root, locks := fakeDrive(t)
	Env.Lock = func(*drive.Drive) (func(), error) { return nil, errors.New("read-only cache") }
	if _, err := Open(root, device.JB7(), true, nil); err != nil { // no warn: no crash
		t.Fatal(err)
	}
	var nilSession *Session
	nilSession.Close()
	Env.Lock = func(*drive.Drive) (func(), error) { *locks++; return func() { *locks-- }, nil }
	s, err := Open(root, device.JB7(), true, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := album(t)
	if err := s.Add(context.Background(), []*library.Album{a}, AddOptions{IDFiles: "MusicBrainz"}, UI{}); err == nil ||
		!strings.Contains(err.Error(), "use tags, musicbrainz or none") {
		t.Errorf("bad id files: %v", err)
	}
	if err := s.Add(context.Background(), []*library.Album{a}, AddOptions{IDFiles: IDFromTags}, UI{}); err != nil {
		t.Fatal(err) // no Say: nothing shown, no crash
	}
	// The drive filled up since: the next task says so before writing.
	Env.DriveFree = func(*drive.Drive) (uint64, error) { return 3, nil }
	b := album(t)
	b.Title = "White Flag"
	if err := s.Add(context.Background(), []*library.Album{b}, AddOptions{IDFiles: IDNone}, UI{}); !errors.Is(err, ErrNotEnoughSpace) {
		t.Errorf("full: %v", err)
	}
	if err := s.Eject(context.Background(), nil); err != nil {
		t.Error(err)
	}
	s.Close()
	s.Close()
	if *locks != 0 {
		t.Errorf("locks %d", *locks)
	}
}

// The app's own names for its choices replace the CLI's in messages.
func TestTerms(t *testing.T) {
	root, _ := fakeDrive(t)
	s, err := Open(root, device.JB7(), true, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a := album(t)
	if err := s.Add(context.Background(), []*library.Album{a}, AddOptions{IDFiles: IDFromTags}, UI{}); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	ui := UI{Say: func(f string, a ...any) { fmt.Fprintf(&out, f, a...) }, Terms: Terms{Existing: `"Albums already there"`}}
	if err := s.Add(context.Background(), []*library.Album{a}, AddOptions{IDFiles: IDFromTags}, ui); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `see "Albums already there"`) || strings.Contains(out.String(), "--") {
		t.Error(out.String())
	}
	err = s.Add(context.Background(), []*library.Album{a}, AddOptions{IDFiles: IDFromTags, Existing: drive.Stop}, ui)
	if err == nil || !strings.Contains(err.Error(), `("Albums already there" stop)`) {
		t.Errorf("%v", err)
	}
}
