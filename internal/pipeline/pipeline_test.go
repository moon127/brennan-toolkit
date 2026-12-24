package pipeline

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/drive"
	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/musicbrainz"
	"github.com/moon127/brennan-toolkit/internal/probe"
	"github.com/moon127/brennan-toolkit/internal/shrink"
	"github.com/moon127/brennan-toolkit/internal/transfer"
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
		return &drive.Drive{Root: root, Music: p.MusicPath(root), Format: "msdos", Free: 1 << 20, Profile: p,
			ShortNamesLong: drive.ShortNamesGetLongEntries}, nil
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
		asked != "Warning: hardfi has a date. Write 1 album folder to "+root+"?" {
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

// askedFinder fails the test if MusicBrainz is asked at all.
type askedFinder struct{ t *testing.T }

func (f askedFinder) Search(context.Context, string, string) ([]musicbrainz.Candidate, error) {
	f.t.Error("MusicBrainz asked")
	return nil, nil
}

func (f askedFinder) Artists(context.Context, string) ([]musicbrainz.Artist, error) {
	f.t.Error("MusicBrainz asked")
	return nil, nil
}

func (f askedFinder) Albums(context.Context, string) ([]musicbrainz.Candidate, error) {
	f.t.Error("MusicBrainz asked")
	return nil, nil
}

func (f askedFinder) Release(context.Context, string) (musicbrainz.Release, error) {
	f.t.Error("MusicBrainz asked")
	return musicbrainz.Release{}, nil
}

// Written from macOS or Windows, a JB7's id file gets no long name, so the
// JB7 takes it for a track it can't play: none is written, MusicBrainz isn't
// asked for one, and the plan says why, once (D55).
func TestAddNoIDFilesWithoutLongNames(t *testing.T) {
	drive.ShortNamesGetLongEntries = false
	t.Cleanup(func() { drive.ShortNamesGetLongEntries = true })
	root, _ := fakeDrive(t)
	s, err := Open(root, device.JB7(), true, func(string, ...any) {})
	if err != nil {
		t.Fatal(err)
	}
	if IDFilesReadable(s.Drive) {
		t.Fatal("id files readable without long names")
	}
	dir := filepath.Join(root, "hardfi", "music", "Dido   No Angel")
	for _, from := range []IDFiles{IDFromTags, IDFromMusicBrainz, IDNone} {
		var out strings.Builder
		ui := UI{Say: func(f string, a ...any) { fmt.Fprintf(&out, f, a...) },
			Confirm: func(context.Context, string) (bool, error) { return true, nil }}
		o := AddOptions{IDFiles: from, Existing: drive.Replace, MusicBrainz: askedFinder{t}}
		if err := s.Add(context.Background(), []*library.Album{album(t)}, o, ui); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, "Hunter.mp3")); err != nil {
			t.Errorf("%s: album not written: %v", from, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "id")); err == nil {
			t.Errorf("%s: id file written", from)
		}
		n := strings.Count(out.String(), "No id files: the Brennan JB7 can't read one written from this computer")
		if want := map[bool]int{true: 0, false: 1}[from == IDNone]; n != want {
			t.Errorf("%s: said %d times, want %d:\n%s", from, n, want, out.String())
		}
	}
}

func TestIDFilesReadable(t *testing.T) {
	for _, c := range []struct {
		p     device.Profile
		long  bool
		wants bool
	}{
		{device.JB7(), true, true},
		{device.JB7(), false, false},
		{device.Profile{IDFile: "id"}, false, true},        // a player that reads short names
		{device.Profile{LongNamesOnly: true}, true, false}, // no id file at all
	} {
		if got := IDFilesReadable(&drive.Drive{Profile: c.p, ShortNamesLong: c.long}); got != c.wants {
			t.Errorf("%+v, long names %v: %v", c.p.IDFile, c.long, got)
		}
	}
}

// Without id files: an album added before with an id file and other track
// names is still found by the id file it would have, so it's replaced, not
// written again as "(2)"; one left as it is gets a hint; a dry run with
// MusicBrainz doesn't promise a lookup; --existing stop says no more (D55).
func TestAddWithoutIDFilesFindsOldCopies(t *testing.T) {
	drive.ShortNamesGetLongEntries = false
	t.Cleanup(func() { drive.ShortNamesGetLongEntries = true })
	root, _ := fakeDrive(t)
	s, err := Open(root, device.JB7(), true, func(string, ...any) {})
	if err != nil {
		t.Fatal(err)
	}
	music := filepath.Join(root, "hardfi", "music")
	old := filepath.Join(music, "Dido   No Angel")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"id": "Dido / No Angel\r\r\n", "Here With Me.wav": "w", "Hunter.wav": "w"} {
		if err := os.WriteFile(filepath.Join(old, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(o AddOptions) string {
		t.Helper()
		var out strings.Builder
		ui := UI{Say: func(f string, a ...any) { fmt.Fprintf(&out, f, a...) },
			Confirm: func(context.Context, string) (bool, error) { return true, nil }}
		err := s.Add(context.Background(), []*library.Album{album(t)}, o, ui)
		if err != nil && o.Existing != drive.Stop {
			t.Fatal(err)
		}
		return out.String()
	}
	out := run(AddOptions{IDFiles: IDFromMusicBrainz, MusicBrainz: askedFinder{t}, DryRun: true})
	if !strings.Contains(out, "Dido   No Angel  (has an id file)") || !strings.Contains(out, "added by an older version") ||
		strings.Contains(out, "looked up on MusicBrainz") {
		t.Errorf("left as it is:\n%s", out)
	}
	if out := run(AddOptions{Existing: drive.Stop}); strings.Contains(out, "No id files") {
		t.Errorf("stop:\n%s", out)
	}
	out = run(AddOptions{Existing: drive.Replace, MusicBrainz: askedFinder{t}, IDFiles: IDFromMusicBrainz})
	if strings.Contains(out, "older version") || strings.Contains(out, "\n\n\n") {
		t.Errorf("replaced:\n%q", out)
	}
	entries, _ := os.ReadDir(music)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if len(names) != 1 || names[0] != "Dido   No Angel" {
		t.Fatalf("music holds %q", names)
	}
	if _, err := os.Stat(filepath.Join(old, "Hunter.mp3")); err != nil {
		t.Error("not replaced")
	}
	if _, err := os.Stat(filepath.Join(old, "id")); err == nil {
		t.Error("the old id file stayed")
	}
}

// The app names the id file in its own words.
func TestAddNoIDFilesInTheAppsWords(t *testing.T) {
	drive.ShortNamesGetLongEntries = false
	t.Cleanup(func() { drive.ShortNamesGetLongEntries = true })
	root, _ := fakeDrive(t)
	s, err := Open(root, device.JB7(), true, func(string, ...any) {})
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	ui := UI{Say: func(f string, a ...any) { fmt.Fprintf(&out, f, a...) }, Terms: Terms{Details: "album details file"}}
	if err := s.Add(context.Background(), []*library.Album{album(t)}, AddOptions{DryRun: true}, ui); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "No album details files: the Brennan JB7 can't read one") {
		t.Error(out.String())
	}
}

// What each drive error says to do, for the B2 family and a JB7 user given
// a B2-family drive.
func TestDriveErrorsForB2(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "b2Export"), 0o755); err != nil {
		t.Fatal(err)
	}
	b2, jb7 := device.B2(), device.JB7()
	for _, c := range []struct {
		p    device.Profile
		err  error
		want string
	}{
		{jb7, drive.ErrNoMusicDir, "add --device b2"},
		{b2, drive.ErrNoMusicDir, "not a link to another drive"},
		{b2, drive.ErrNotTop, "/media/you/STICK on Linux"},
		{b2, drive.ErrOtherPlayer, "use another drive"},
		{b2, drive.ErrInTheWay, "Rename or move that file"},
		{device.B2Share(), drive.ErrNotShare, "bottom left of its display"},
		{device.B2Share(), drive.ErrShareFolder, "lists the folders at the top of its share as artists"},
		{b2, fmt.Errorf("%w (%w)", drive.ErrIsShare, drive.ErrNotFAT), "--device b2-share"},
		{device.B2Share(), drive.ErrOtherShare, "isn't written to"},
		{device.B2Share(), fs.ErrNotExist, "is the Brennan B2, B3, B3+ or BB1's music share connected?"},
	} {
		if got := driveError(root, c.p, fmt.Errorf("x: %w", c.err)); !errors.Is(got, c.err) && !errors.Is(c.err, drive.ErrNoMusicDir) && !errors.Is(c.err, fs.ErrNotExist) ||
			!strings.Contains(got.Error(), c.want) {
			t.Errorf("%s, %v: %v", c.p.ID, c.err, got)
		}
	}
	// A JB7 drive without b2Export gets the JB7's advice.
	if got := driveError(t.TempDir(), jb7, drive.ErrNoMusicDir); !strings.Contains(got.Error(), "Backup Music") {
		t.Errorf("%v", got)
	}
}

// The plan says which players the rules haven't been tried on.
func TestAddSaysUntried(t *testing.T) {
	root, _ := fakeDrive(t)
	for _, p := range []device.Profile{device.JB7(), device.B2()} {
		s, err := Open(root, p, false, nil)
		if err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		say := func(f string, a ...any) { fmt.Fprintf(&out, f, a...) }
		if err := s.Add(context.Background(), []*library.Album{album(t)}, AddOptions{DryRun: true}, UI{Say: say}); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(out.String(), "tried on a BB1 but not yet on a B2, B3 or B3+"); got != (p.Untried != "") {
			t.Errorf("%s: %v\n%s", p.ID, got, out.String())
		}
		s.Close()
	}
}

// Writing to a player's network share: its top is the music folder, and it
// isn't ejected (even if asked): the player reads it once it scans.
func TestAddToShare(t *testing.T) {
	root, _ := fakeDrive(t)
	ejected := false
	Env.Eject = func(context.Context, *drive.Drive) error { ejected = true; return nil }
	s, err := Open(root, device.B2Share(), true, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var out strings.Builder
	say := func(f string, a ...any) { fmt.Fprintf(&out, f, a...) }
	if err := s.Add(context.Background(), []*library.Album{album(t)}, AddOptions{Eject: true}, UI{Say: say}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "Dido", "No Angel", "01 Here With Me.mp3")); err != nil {
		t.Errorf("not on the share: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "Note: adding albums this way hasn't been tried on a player yet") {
		t.Errorf("no untried note:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "Share: "+root) {
		t.Errorf("no share header:\n%s", out.String())
	}
	// Adding it again with Replace says the player's own copy goes.
	out.Reset()
	if err := s.Add(context.Background(), []*library.Album{album(t)}, AddOptions{Existing: drive.Replace}, UI{Say: say}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "deletes the player's own copy, then writes this one") {
		t.Errorf("replace:\n%s", out.String())
	}
	if ejected || strings.Contains(out.String(), "Eject") || !strings.Contains(out.String(), "Then, on the Brennan B2, B3, B3+ or BB1: Scan Disk, under Settings & Tools > Maintenance (on a B2, under Settings).") {
		t.Errorf("ejected %v:\n%s", ejected, out.String())
	}
}

// Shrink, fix and idfile refuse a B2-family drive's music as they do a JB7's.
func TestPlayerDrive(t *testing.T) {
	root := t.TempDir()
	for path, want := range map[string]string{
		filepath.Join(root, "hardfi", "music", "A"):            "a JB7 drive",
		filepath.Join(root, "B2EXPORT", "music", "Dido", "No"): "a B2, B3, B3+ or BB1 drive",
		filepath.Join(root, "Music", "Dido"):                   "",
		"":                                                     "",
	} {
		if got := PlayerDrive(path); got != want || OnJB7(path) != (want != "") {
			t.Errorf("%s: %q", path, got)
		}
	}
	// The player's music share, over the network: its own library.
	share := filepath.Join(root, "Volumes", "music")
	old := onPlayerShare
	t.Cleanup(func() { onPlayerShare = old })
	onPlayerShare = func(p string) bool { return Within(p, share) }
	if got := PlayerDrive(filepath.Join(share, "Dido")); got != ShareTerm || USBPlayerDrive(share) != "" {
		t.Errorf("share: %q", got)
	}
	if err := RefuseFix(&library.Library{Root: share, Albums: []*library.Album{{Dir: filepath.Join(share, "Dido", "No Angel")}}}); err == nil ||
		!strings.Contains(err.Error(), "network share called music") {
		t.Errorf("fix's scan: %v", err)
	}
	if err := CheckShrink(shrink.Options{Root: share}, Terms{}); err == nil || !strings.Contains(err.Error(), "network share") {
		t.Errorf("shrink: %v", err)
	}
	if _, err := CheckFix(share, ""); err == nil || !strings.Contains(err.Error(), "network share") {
		t.Errorf("fix: %v", err)
	}
	// Mounted inside a folder of the computer's: each album is judged.
	in := &library.Album{Dir: filepath.Join(share, "Dido", "No Angel")}
	local := &library.Album{Dir: filepath.Join(root, "Music", "Moby", "Play")}
	if err := JB7Albums([]*library.Album{local, in}, "advice"); err == nil || !strings.Contains(err.Error(), "looks the same). advice") {
		t.Errorf("mounted inside: %v", err)
	}
	if err := JB7Albums([]*library.Album{local}, "advice"); err != nil {
		t.Errorf("local: %v", err)
	}
	onPlayerShare = old
	a := &library.Album{Dir: filepath.Join(root, "b2Export", "music", "Dido", "No Angel")}
	if err := JB7Albums([]*library.Album{a}, "advice"); err == nil || !strings.Contains(err.Error(), "B2, B3, B3+ or BB1 drive. advice") {
		t.Errorf("%v", err)
	}
	if _, err := CheckFix(a.Dir, ""); err == nil || !strings.Contains(err.Error(), "is on a B2, B3, B3+ or BB1 drive") {
		t.Errorf("%v", err)
	}
}

// Lossy tracks made bigger MP3s are noted in the plan, with the rate that
// keeps them about the size they are; lossless made WAV (bigger by choice) and
// MP3s that shrink aren't counted. A B2-family player plays AAC, so the note
// doesn't say it can't.
func TestAddPlanBigger(t *testing.T) {
	const mb = 1 << 20
	secs := 8 * mb * 8 / 256000.0 // 8 MB of 256k AAC
	long := time.Duration(secs * float64(time.Second))
	aac := &library.Track{Size: 8 * mb, Info: probe.Info{Codec: "aac", Duration: long}}
	alac := &library.Track{Size: 8 * mb, Info: probe.Info{Codec: "alac", BitsPerSample: 16, Duration: long}}
	vorbis := &library.Track{Size: 8 * mb, Info: probe.Info{Codec: "vorbis", Duration: long}}
	mp3 := encode.Target{Format: encode.MP3, Bitrate: 320}
	it := transfer.Item{
		Source: &library.Album{},
		Album: drive.Album{Dir: "Dido/No Angel", Files: []drive.File{
			{Name: "01 a.mp3", Size: 10 * mb}, {Name: "02 b.wav", Size: 30 * mb}, {Name: "03 c.mp3", Size: 7 * mb}, {Name: "04 d.mp3", Size: 8*mb + mb/4}}},
		Convert: []transfer.Convert{{File: 0, Track: aac, Target: mp3}, {File: 1, Track: alac, Target: encode.Target{Format: encode.CDWAV}},
			{File: 2, Track: vorbis, Target: mp3}, {File: 3, Track: aac, Target: mp3}},
	}
	if g, tg := growing([]transfer.Item{it}); g.n != 1 || g.was != 8*mb || g.will != 10*mb || tg != mp3 {
		t.Errorf("growing: %+v %v", g, tg)
	}
	for _, c := range []struct {
		p     device.Profile
		terms Terms
		want  string
	}{
		{device.JB7(), Terms{}, "With --bitrate 256k they'd stay"},
		{device.B2(), Terms{Bitrate: `"MP3 quality"`}, `With "MP3 quality" 256k they'd stay`},
	} {
		var out strings.Builder
		say := func(f string, a ...any) { fmt.Fprintf(&out, f, a...) }
		d := &drive.Drive{Root: t.TempDir(), Profile: c.p}
		d.Music = d.Root
		showPlan(say, d, transfer.Plan{Items: []transfer.Item{it}}, drive.Skip, c.terms)
		if !strings.Contains(out.String(), "Note: 1 lossy track will be bigger as MP3 320k than they are, and sound no better: 8.4 MB now, about 10.5 MB. "+c.want) ||
			strings.Contains(out.String(), "can't play") {
			t.Errorf("%s: %s", c.p.ID, out.String())
		}
	}
}
