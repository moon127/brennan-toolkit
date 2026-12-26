package library

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/moon127/brennan-toolkit/internal/probe"
)

// fakeProber answers by file name; unknown names get a plain MP3.
type fakeProber struct {
	mu    sync.Mutex
	infos map[string]probe.Info
	errs  map[string]error
	calls int
	delay time.Duration
}

func (f *fakeProber) Probe(ctx context.Context, path string) (probe.Info, error) {
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return probe.Info{}, ctx.Err()
		}
	}
	name := filepath.Base(path)
	if err := f.errs[name]; err != nil {
		return probe.Info{}, err
	}
	if info, ok := f.infos[name]; ok {
		return info, nil
	}
	return probe.Info{Codec: "mp3", BitRate: 320000, Duration: time.Second}, nil
}

func files(t *testing.T, root string, paths ...string) {
	t.Helper()
	for _, p := range paths {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("audio"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func scan(t *testing.T, root string, p Prober) *Library {
	t.Helper()
	lib, err := Scan(context.Background(), root, Options{Prober: p, Workers: 3})
	if err != nil {
		t.Fatal(err)
	}
	return lib
}

func find(lib *Library, title string) *Album {
	for _, a := range lib.Albums {
		if a.Title == title {
			return a
		}
	}
	return nil
}

func TestScanLayouts(t *testing.T) {
	root := filepath.Join(t.TempDir(), "My Music")
	files(t, root,
		// iTunes: Artist/Album/track
		"Dido/Life For Rent/01 White Flag.mp3", "Dido/Life For Rent/02 Stoned.mp3",
		"Dido/Life For Rent/cover.jpg", "Dido/Life For Rent/.DS_Store",
		// iTunes compilations
		"Compilations/Ladykillers/1-01 Stupid Girl.m4a",
		// VinylStudio / JB7: "Artist   Album" with a [..] suffix
		"Pink Floyd   Dark Side [LP]/Speak To Me.flac",
		// loose: names from tags
		"Misc/Untitled/a.ogg",
		"loose.wav",
		// hidden folders and AppleDouble files are skipped
		".Trash/x.mp3", "Dido/Life For Rent/._01 White Flag.mp3",
		// other extensions, any case
		"Dido/No Angel/01 Here With Me.WAV", "Dido/No Angel/02 Hunter.wave", "Dido/No Angel/03 x.aif",
		"Dido/No Angel/04 y.aiff", "Dido/No Angel/05 z.wma", "Dido/No Angel/06 a.aac", "Dido/No Angel/07 b.mp4",
		"Dido/No Angel/notes.txt",
	)
	p := &fakeProber{infos: map[string]probe.Info{
		"a.ogg":     {Codec: "vorbis", Tags: probe.Tags{Artist: "Tag Artist", Album: "Tag Album"}},
		"loose.wav": {Codec: "pcm_s16le", Tags: probe.Tags{AlbumArtist: "Loose AA", Artist: "Loose A"}},
	}}
	lib := scan(t, root, p)

	type want struct {
		artist string
		kind   Kind
		tracks int
		comp   bool
	}
	for title, w := range map[string]want{
		"Life For Rent": {"Dido", KindITunes, 2, false},
		"Ladykillers":   {CompilationArtist, KindITunes, 1, true},
		"Dark Side":     {"Pink Floyd", KindVinylStudio, 1, false},
		"Tag Album":     {"Tag Artist", KindFolder, 1, false}, // the tags all say another artist than "Misc"
		"No Angel":      {"Dido", KindITunes, 7, false},
		"My Music":      {"Loose AA", KindFolder, 1, false}, // loose files: the chosen folder's name
	} {
		a := find(lib, title)
		if a == nil {
			t.Errorf("no album %q", title)
			continue
		}
		if a.Artist != w.artist || a.Kind != w.kind || len(a.Tracks) != w.tracks || a.Compilation != w.comp {
			t.Errorf("%q: artist %q, kind %q, %d tracks, compilation %v; want %+v", title, a.Artist, a.Kind, len(a.Tracks), a.Compilation, w)
		}
	}
	if len(lib.Albums) != 6 {
		t.Errorf("%d albums, want 6", len(lib.Albums))
	}
	// Sorted by artist, then title, ignoring case.
	var order []string
	for _, a := range lib.Albums {
		order = append(order, a.Artist+"/"+a.Title)
	}
	wantOrder := "Dido/Life For Rent Dido/No Angel Loose AA/My Music Pink Floyd/Dark Side Tag Artist/Tag Album Various Artists/Ladykillers"
	if got := strings.Join(order, " "); got != wantOrder {
		t.Errorf("order\n got  %s\n want %s", got, wantOrder)
	}
	var artists []string
	for _, a := range lib.Artists() {
		artists = append(artists, a.Name)
	}
	if got := strings.Join(artists, ","); got != "Dido,Loose AA,Pink Floyd,Tag Artist,Various Artists" {
		t.Errorf("Artists = %s", got)
	}
	if got := len(lib.Artists()[0].Albums); got != 2 {
		t.Errorf("Dido has %d albums", got)
	}
	if a := lib.Album(find(lib, "No Angel").Dir); a == nil || a.Title != "No Angel" {
		t.Errorf("Album(dir) = %+v", a)
	}
	if lib.Album("/nowhere") != nil {
		t.Error("Album(/nowhere) found something")
	}
	// Tracks are in file-name order, with sizes.
	lfr := find(lib, "Life For Rent")
	if lfr.Tracks[0].Name != "01 White Flag.mp3" || lfr.Tracks[1].Name != "02 Stoned.mp3" || lfr.Tracks[0].Size != 5 {
		t.Errorf("tracks %+v %+v", lfr.Tracks[0], lfr.Tracks[1])
	}
	if p.calls != 13 {
		t.Errorf("%d probes, want 13", p.calls)
	}
}

// A folder at the top named only by tags, and one with no tags at all.
func TestScanLooseFolders(t *testing.T) {
	root := t.TempDir()
	files(t, root, "Tagged/a.mp3", "Tagged/b.mp3", "Tagged/c.mp3", "Plain/x.mp3")
	p := &fakeProber{infos: map[string]probe.Info{
		"a.mp3": {Tags: probe.Tags{Artist: "Garbage", Album: "Version 2.0", Compilation: true}},
		"b.mp3": {Tags: probe.Tags{Artist: "Garbage", Album: "Version 2.0", Compilation: true}},
		"c.mp3": {Tags: probe.Tags{Artist: "Other", Album: "Version 2.0"}},
	}}
	lib := scan(t, root, p)
	v := find(lib, "Version 2.0")
	if v == nil || v.Kind != KindFolder || !v.Compilation || v.Artist != CompilationArtist {
		t.Fatalf("Version 2.0: %+v", v)
	}
	plain := find(lib, "Plain")
	if plain == nil || plain.Artist != "Unknown Artist" {
		t.Fatalf("Plain: %+v", plain)
	}
}

// A JB7 backup drive: the scan starts in hardfi/music.
func TestScanFindsHardfi(t *testing.T) {
	root := t.TempDir()
	files(t, root, "hardfi/music/Dido   No Angel/Here With Me.wav", "hardfi/id", "notes.txt")
	lib := scan(t, root, &fakeProber{})
	if lib.Root != filepath.Join(root, "hardfi", "music") || len(lib.Albums) != 1 || lib.Albums[0].Artist != "Dido" {
		t.Fatalf("root %s, albums %d", lib.Root, len(lib.Albums))
	}
	// hardfi without music: start in hardfi.
	root2 := t.TempDir()
	files(t, root2, "hardfi/A   B/t.mp3")
	if got := Root(root2); got != filepath.Join(root2, "hardfi") {
		t.Errorf("Root = %s", got)
	}
}

func TestScanFlags(t *testing.T) {
	root := t.TempDir()
	files(t, root,
		"A/Full/01 a.mp3", "A/Full/02 b.mp3", "A/Full/03 c.mp3", "A/Full/04 d.mp3",
		"A/Small/01 a.mp3",
		"A/Unnumbered/01 a.mp3", "A/Unnumbered/b.mp3", "A/Unnumbered/03 c.mp3", "A/Unnumbered/04 d.mp3",
		"B/Locked/01 a.m4p", "B/Locked/02 b.m4a", "B/Locked/03 c.m4a", "B/Locked/04 d.flac", "B/Locked/05 e.mp4",
	)
	p := &fakeProber{
		infos: map[string]probe.Info{"03 c.m4a": {Codec: "aac", Protected: true}},
		errs: map[string]error{
			"01 a.m4p":  errors.New("unreadable"),
			"02 b.m4a":  errors.New("unreadable"), // an unreadable .m4a may be protected
			"04 d.flac": errors.New("broken"),     // an unreadable .flac isn't
			"05 e.mp4":  errors.New("unreadable"),
		},
	}
	lib := scan(t, root, p)
	if lib.MinTracks != DefaultMinTracks {
		t.Errorf("MinTracks %d", lib.MinTracks)
	}
	full, small, unnum, locked := find(lib, "Full"), find(lib, "Small"), find(lib, "Unnumbered"), find(lib, "Locked")
	if full.Small || full.OrderUnknown() || full.Protected() {
		t.Error("Full: no flags expected")
	}
	if !small.Small {
		t.Error("Small: should be small")
	}
	if !unnum.OrderUnknown() {
		t.Error("Unnumbered: the play order should be unknown")
	}
	if !locked.Protected() {
		t.Error("Locked: should be protected")
	}
	var prot, maybe []string
	for _, tr := range locked.Tracks {
		if tr.Protected {
			prot = append(prot, tr.Name)
		}
		if tr.MaybeProtected {
			maybe = append(maybe, tr.Name)
		}
	}
	if got := strings.Join(prot, ","); got != "01 a.m4p,03 c.m4a" {
		t.Errorf("protected: %s", got)
	}
	if got := strings.Join(maybe, ","); got != "02 b.m4a,05 e.mp4" {
		t.Errorf("maybe protected: %s", got)
	}

	// The DRM list (SC-9), with titles from file names.
	list := lib.Protected()
	if len(list) != 4 || list[0].Track != "a" || list[0].Artist != "B" || list[0].Album != "Locked" || list[0].Maybe || !list[1].Maybe {
		t.Fatalf("Protected = %+v", list)
	}
	var buf bytes.Buffer
	if err := WriteProtectedCSV(&buf, list); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 5 || lines[0] != "Artist,Album,Track,Status,File" || !strings.Contains(lines[2], "protected or damaged") {
		t.Errorf("CSV:\n%s", buf.String())
	}
}

// Cells a spreadsheet would run as formulas are defused.
func TestProtectedCSVFormulas(t *testing.T) {
	var buf bytes.Buffer
	err := WriteProtectedCSV(&buf, []ProtectedTrack{{Artist: "=HYPERLINK(1)", Album: "+x", Track: "-y", Path: "@z"}, {Artist: "Fine", Track: "Title"}})
	if err != nil {
		t.Fatal(err)
	}
	want := "Artist,Album,Track,Status,File\n'=HYPERLINK(1),'+x,'-y,protected,'@z\nFine,,Title,protected,\n"
	if buf.String() != want {
		t.Errorf("CSV %q", buf.String())
	}
	if err := WriteProtectedCSV(failWriter{}, nil); err == nil {
		t.Error("a failing writer should be an error")
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestSummarise(t *testing.T) {
	root := t.TempDir()
	files(t, root, "A/B/01 a.flac", "A/B/02 b.flac", "A/B/03 c.mp3", "A/B/04 d.mp3", "A/B/05 e.mp3", "A/B/06 f.m4p", "A/B/07 g.m4a")
	p := &fakeProber{
		infos: map[string]probe.Info{
			"01 a.flac": {Codec: "flac", BitRate: 900000, Duration: 2 * time.Second},
			"02 b.flac": {Codec: "flac", BitRate: 1100000, Duration: 3 * time.Second},
			"03 c.mp3":  {Codec: "mp3", BitRate: 128000},
			"04 d.mp3":  {Codec: "mp3", BitRate: 320000},
			"05 e.mp3":  {Codec: "mp3"},
		},
		errs: map[string]error{"06 f.m4p": errors.New("unreadable"), "07 g.m4a": errors.New("unreadable")},
	}
	s := scan(t, root, p).Summarise()
	if s.Tracks != 7 || s.Albums != 1 || s.Artists != 1 || s.Size != 35 || s.Duration != 5*time.Second {
		t.Errorf("summary %+v", s)
	}
	want := []CodecCount{
		{Codec: "mp3", Tracks: 3, MinBitRate: 128000, MaxBitRate: 320000},
		{Codec: "flac", Tracks: 2, MinBitRate: 900000, MaxBitRate: 1100000, Compressible: true},
		{Codec: "unreadable", Tracks: 2},
	}
	if len(s.Codecs) != len(want) {
		t.Fatalf("codecs %+v", s.Codecs)
	}
	for i := range want {
		if s.Codecs[i] != want[i] {
			t.Errorf("codec %d = %+v, want %+v", i, s.Codecs[i], want[i])
		}
	}
	wantTypes := []TypeCount{{Ext: "mp3", Tracks: 3}, {Ext: "flac", Tracks: 2}, {Ext: "m4a", Tracks: 1, MaybeProtected: 1}, {Ext: "m4p", Tracks: 1, Protected: 1}}
	for i := range wantTypes {
		if s.Types[i] != wantTypes[i] {
			t.Errorf("type %d = %+v, want %+v", i, s.Types[i], wantTypes[i])
		}
	}
}

func TestScanProgressAndCancel(t *testing.T) {
	root := t.TempDir()
	for i := range 20 {
		files(t, root, filepath.Join("A", "B", string(rune('a'+i))+".mp3"))
	}
	var mu sync.Mutex
	var last, calls int
	_, err := Scan(context.Background(), root, Options{Prober: &fakeProber{}, Progress: func(p Progress) {
		mu.Lock()
		defer mu.Unlock()
		if p.Phase != Reading {
			return
		}
		calls++
		if p.Total != 20 || p.Done != last+1 {
			t.Errorf("progress %d/%d after %d", p.Done, p.Total, last)
		}
		last = p.Done
	}})
	if err != nil || calls != 20 {
		t.Fatalf("err %v, %d progress calls", err, calls)
	}

	ctx, cancel := context.WithCancel(context.Background())
	p := &fakeProber{delay: 50 * time.Millisecond}
	go func() { time.Sleep(80 * time.Millisecond); cancel() }()
	_, err = Scan(ctx, root, Options{Prober: p, Workers: 1})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if p.calls >= 20 {
		t.Errorf("probed all %d files after a cancel", p.calls)
	}

	// Cancelled before the walk.
	ctx, cancel = context.WithCancel(context.Background())
	cancel()
	if _, err := Scan(ctx, root, Options{Prober: &fakeProber{}}); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}

func TestScanErrors(t *testing.T) {
	if _, err := Scan(context.Background(), t.TempDir(), Options{}); !errors.Is(err, ErrNoProber) {
		t.Errorf("no prober: %v", err)
	}
	if _, err := Scan(context.Background(), filepath.Join(t.TempDir(), "missing"), Options{Prober: &fakeProber{}}); err == nil {
		t.Error("a missing folder should be an error")
	}
	f := filepath.Join(t.TempDir(), "file.mp3")
	files(t, filepath.Dir(f), "file.mp3")
	if _, err := Scan(context.Background(), f, Options{Prober: &fakeProber{}}); err == nil {
		t.Error("a file should be an error")
	}
	lib := scan(t, t.TempDir(), &fakeProber{})
	if len(lib.Albums) != 0 || lib.Summarise().Tracks != 0 {
		t.Error("an empty folder has nothing")
	}
}

// Links: a linked file is read, a linked folder isn't followed (no loops), and
// a broken link is skipped.
func TestScanLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	root, elsewhere := t.TempDir(), t.TempDir()
	files(t, root, "A/B/01 real.mp3")
	files(t, elsewhere, "C/D/01 outside.mp3", "song.mp3")
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.Symlink(filepath.Join(elsewhere, "C"), filepath.Join(root, "C")))
	must(os.Symlink(filepath.Join(elsewhere, "song.mp3"), filepath.Join(root, "A", "B", "02 link.mp3")))
	must(os.Symlink(filepath.Join(elsewhere, "gone.mp3"), filepath.Join(root, "A", "B", "03 broken.mp3")))
	must(os.Symlink(root, filepath.Join(root, "A", "loop")))
	must(os.Mkdir(filepath.Join(root, "A", "B", "dir.mp3"), 0o755))
	lib := scan(t, root, &fakeProber{})
	if len(lib.Albums) != 1 || len(lib.Albums[0].Tracks) != 2 {
		t.Fatalf("albums %d, tracks %v", len(lib.Albums), lib.Albums)
	}
}

// An unreadable folder doesn't stop the scan.
func TestScanUnreadableFolder(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs Unix permissions and a non-root user")
	}
	root := t.TempDir()
	files(t, root, "A/B/01 a.mp3", "Locked/X/01 x.mp3")
	if err := os.Chmod(filepath.Join(root, "Locked"), 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(root, "Locked"), 0o755) })
	lib := scan(t, root, &fakeProber{})
	if len(lib.Albums) != 1 {
		t.Errorf("%d albums", len(lib.Albums))
	}
	// ...but it's reported.
	if len(lib.Skipped) != 1 || lib.Skipped[0].Path != filepath.Join(root, "Locked") || lib.Skipped[0].Err == nil {
		t.Errorf("Skipped = %+v", lib.Skipped)
	}
}

// With a real ffprobe, scan the probe package's tagged test files.
func TestScanReal(t *testing.T) {
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("no ffprobe on PATH")
	}
	root := t.TempDir()
	for _, name := range []string{"tagged.m4a", "compilation.mp3"} {
		b, err := os.ReadFile(filepath.Join("..", "probe", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		files(t, root, "Music/"+name)
		if err := os.WriteFile(filepath.Join(root, "Music", name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lib := scan(t, root, probe.Prober{FFprobe: ffprobe})
	if len(lib.Albums) != 1 || len(lib.Albums[0].Tracks) != 2 {
		t.Fatalf("albums %+v", lib.Albums)
	}
	for _, tr := range lib.Albums[0].Tracks {
		if tr.Err != nil || tr.Protected {
			t.Errorf("%s: err %v, protected %v", tr.Name, tr.Err, tr.Protected)
		}
	}
}

// A JB7 backup kept inside a music library doesn't hide the rest of it.
func TestScanHardfiInsideLibrary(t *testing.T) {
	root := t.TempDir()
	files(t, root, "Abba/Gold/01 Dancing Queen.mp3", "hardfi/music/X   Y/01.mp3")
	if got := Root(root); got != root {
		t.Errorf("Root = %s, want the whole library", got)
	}
	if got := Root(filepath.Join(root, "missing")); got != filepath.Join(root, "missing") {
		t.Errorf("Root of a missing folder = %s", got)
	}
	plain := t.TempDir()
	files(t, plain, "song.mp3")
	if got := Root(plain); got != plain {
		t.Errorf("Root without hardfi = %s", got)
	}
	// A hardfi that's a file, and hardfi with neither music nor anything else.
	odd := t.TempDir()
	files(t, odd, "hardfi")
	if got := Root(odd); got != odd {
		t.Errorf("Root with a hardfi file = %s", got)
	}
}

// If ffprobe can't run at all, the scan fails: it doesn't call every iTunes file
// protected.
func TestScanFFprobeCantRun(t *testing.T) {
	root := t.TempDir()
	files(t, root, "A/B/01 a.m4a", "A/B/02 b.m4a", "A/B/03 c.mp3")
	_, err := Scan(context.Background(), root, Options{Prober: probe.Prober{FFprobe: filepath.Join(t.TempDir(), "none")}})
	if !errors.Is(err, probe.ErrCantRun) {
		t.Fatalf("err = %v, want ErrCantRun", err)
	}
}

// Damaged files aren't called protected: an empty .m4a, or an .mp4 with no audio.
func TestScanDamagedNotProtected(t *testing.T) {
	root := t.TempDir()
	files(t, root, "A/B/01 video.mp4")
	if err := os.WriteFile(filepath.Join(root, "A", "B", "02 empty.m4a"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	p := &fakeProber{errs: map[string]error{"01 video.mp4": probe.ErrNoAudio, "02 empty.m4a": errors.New("invalid data")}}
	for _, tr := range scan(t, root, p).Albums[0].Tracks {
		if tr.Protected || tr.MaybeProtected {
			t.Errorf("%s flagged as protected", tr.Name)
		}
	}
}

// JB7-style names have no numbers; tags give the order, so it's known.
func TestScanTagNumbers(t *testing.T) {
	root := t.TempDir()
	files(t, root, "Dido   No Angel/Here With Me.wav", "Dido   No Angel/Hunter.wav")
	p := &fakeProber{infos: map[string]probe.Info{
		"Here With Me.wav": {Tags: probe.Tags{Track: 1}},
		"Hunter.wav":       {Tags: probe.Tags{Track: 2}},
	}}
	a := scan(t, root, p).Albums[0]
	if a.OrderUnknown() || a.Tracks[0].Name != "Here With Me.wav" {
		t.Errorf("order unknown %v, first %s", a.OrderUnknown(), a.Tracks[0].Name)
	}
}

// Disc folders join their album; iTunes "1-01" names give the disc; the order is
// by disc, then number, naturally.
func TestScanDiscs(t *testing.T) {
	root := t.TempDir()
	files(t, root,
		"Pink Floyd/The Wall/CD1/01 In The Flesh.mp3", "Pink Floyd/The Wall/CD1/02 The Thin Ice.mp3",
		"Pink Floyd/The Wall/Disc 2/01 Hey You.mp3",
		"Queen/Live/2-01 b.m4a", "Queen/Live/1-02 a2.m4a", "Queen/Live/1-01 a1.m4a",
		"X/Y/9 nine.mp3", "X/Y/10 ten.mp3", "X/Y/2 two.mp3",
		"Dido   No Angel CD2/Here With Me.wav",
	)
	lib := scan(t, root, &fakeProber{})
	wall := find(lib, "The Wall")
	if wall == nil || wall.Artist != "Pink Floyd" || len(wall.Tracks) != 3 || !slices.Equal(wall.Discs(), []int{1, 2}) {
		t.Fatalf("The Wall: %+v", wall)
	}
	if wall.Tracks[2].Name != "01 Hey You.mp3" || wall.Tracks[2].Disc != 2 || wall.Tracks[2].Number != 1 {
		t.Errorf("The Wall order: %s (disc %d)", wall.Tracks[2].Name, wall.Tracks[2].Disc)
	}
	live := find(lib, "Live")
	var names []string
	for _, tr := range live.Tracks {
		names = append(names, tr.Name)
	}
	if got := strings.Join(names, ","); got != "1-01 a1.m4a,1-02 a2.m4a,2-01 b.m4a" {
		t.Errorf("Live order: %s", got)
	}
	if live.Tracks[2].Title() != "b" || live.Tracks[2].Number != 1 {
		t.Errorf("2-01 b: title %q, number %d", live.Tracks[2].Title(), live.Tracks[2].Number)
	}
	names = nil
	for _, tr := range find(lib, "Y").Tracks {
		names = append(names, tr.Name)
	}
	if got := strings.Join(names, ","); got != "2 two.mp3,9 nine.mp3,10 ten.mp3" {
		t.Errorf("natural order: %s", got)
	}
	// The JB7 names one disc of several "Album CD2".
	if na := find(lib, "No Angel"); na == nil || na.Disc != 2 || na.Discs() != nil {
		t.Errorf("No Angel CD2: %+v", na)
	}
}

// The kind decides where names come from.
func TestScanKinds(t *testing.T) {
	root := t.TempDir()
	files(t, root, "Downloads/Some  Album/01 a.mp3", "Downloads/Some  Album/02 b.mp3")
	p := &fakeProber{infos: map[string]probe.Info{
		"01 a.mp3": {Tags: probe.Tags{Artist: "Band", Album: "Real Title"}},
		"02 b.mp3": {Tags: probe.Tags{Artist: "Band", Album: "Real Title"}},
	}}
	for kind, want := range map[Kind]string{
		KindAuto:        "Band/Real Title",       // the tags all agree, on another artist than "Downloads"
		KindITunes:      "Downloads/Some  Album", // a double space deeper down is just a name
		KindVinylStudio: "Some/Album",
		KindFolder:      "Band/Real Title",
	} {
		lib, err := Scan(context.Background(), root, Options{Prober: p, Kind: kind})
		if err != nil {
			t.Fatal(err)
		}
		a := lib.Albums[0]
		if got := a.Artist + "/" + a.Title; got != want || a.Kind == KindAuto {
			t.Errorf("%s: %s (kind %s), want %s", kind, got, a.Kind, want)
		}
	}
	if len(Kinds()) != 4 {
		t.Error("Kinds")
	}
}

// A JB7 backup's "Various   Album" is a compilation; artists group ignoring case.
func TestScanVariousAndCase(t *testing.T) {
	root := t.TempDir()
	files(t, root, "Various   Ladykillers/a.wav", "dido   Life For Rent/b.wav", "Dido   No Angel/c.wav")
	lib := scan(t, root, &fakeProber{})
	if a := find(lib, "Ladykillers"); a == nil || !a.Compilation || a.Artist != CompilationArtist {
		t.Errorf("Ladykillers: %+v", a)
	}
	if got := lib.Artists(); len(got) != 2 || len(got[0].Albums) != 2 {
		t.Errorf("Artists = %+v", got)
	}
}

// Windows' system folders at a drive's root are never music.
func TestScanSkipsSystemFolders(t *testing.T) {
	root := t.TempDir()
	files(t, root, "$RECYCLE.BIN/S-1-5-21/$R1.mp3", "System Volume Information/x.mp3", "A/B/01 a.mp3")
	if lib := scan(t, root, &fakeProber{}); len(lib.Albums) != 1 {
		t.Errorf("%d albums, want 1", len(lib.Albums))
	}
}

func TestTrackTitle(t *testing.T) {
	for name, want := range map[string]string{
		"01 White Flag.mp3": "White Flag", "1-03 Stoned.m4a": "Stoned", "07-Hunter.flac": "Hunter",
		"Here With Me.wav": "Here With Me", "1979.mp3": "1979", "05.mp3": "05",
	} {
		if got := (&Track{Name: name}).Title(); got != want {
			t.Errorf("Title(%q) = %q, want %q", name, got, want)
		}
	}
	if got := (&Track{Name: "01 x.mp3", Info: probe.Info{Tags: probe.Tags{Title: "Tagged"}}}).Title(); got != "Tagged" {
		t.Errorf("tag title: %q", got)
	}
}

func TestNaturalCompare(t *testing.T) {
	for _, c := range [][2]string{{"2 a", "10 a"}, {"a", "B"}, {"a1", "a02"}, {"x", "xy"}, {"007 a", "8 a"}} {
		if naturalCompare(c[0], c[1]) >= 0 || naturalCompare(c[1], c[0]) <= 0 {
			t.Errorf("%q should sort before %q", c[0], c[1])
		}
	}
	if naturalCompare("été", "über") >= 0 || naturalCompare("Éa", "éb") >= 0 {
		t.Error("accented letters should compare as letters")
	}
	if naturalCompare("01 A", "1 a") != 0 {
		t.Error("01 A and 1 a should tie")
	}
}

// Progress also reports the finding phase on big folders.
func TestScanFindingProgress(t *testing.T) {
	root := t.TempDir()
	for i := range 150 {
		files(t, root, filepath.Join("A", "B", strconv.Itoa(i)+".mp3"))
	}
	var finding int
	var mu sync.Mutex
	_, err := Scan(context.Background(), root, Options{Prober: &fakeProber{}, Progress: func(p Progress) {
		mu.Lock()
		defer mu.Unlock()
		if p.Phase == Finding {
			finding++
		}
	}})
	if err != nil || finding != 2 { // at 100 files, and the final count
		t.Errorf("err %v, %d finding reports", err, finding)
	}
}

// Numbered and unnumbered tracks mixed: a consistent order, numbered first.
func TestPlayOrderMixed(t *testing.T) {
	a := &Album{Tracks: []*Track{{Name: "a", Number: 2}, {Name: "m"}, {Name: "z", Number: 1}, {Name: "b"}}}
	var names []string
	for _, tr := range a.PlayOrder() {
		names = append(names, tr.Name)
	}
	if got := strings.Join(names, ","); got != "z,a,b,m" {
		t.Errorf("order %s", got)
	}
}

// Forcing VinylStudio on a folder without "Artist   Album" falls back to tags.
func TestScanForcedVinylStudioWithoutSeparator(t *testing.T) {
	root := t.TempDir()
	files(t, root, "Pink Floyd/The Wall/01 a.mp3")
	p := &fakeProber{infos: map[string]probe.Info{"01 a.mp3": {Tags: probe.Tags{Artist: "Pink Floyd", Album: "The Wall"}}}}
	lib, err := Scan(context.Background(), root, Options{Prober: p, Kind: KindVinylStudio})
	if err != nil {
		t.Fatal(err)
	}
	if a := lib.Albums[0]; a.Artist != "Pink Floyd" || a.Title != "The Wall" || a.Kind != KindFolder {
		t.Errorf("album %s / %s (%s)", a.Artist, a.Title, a.Kind)
	}
}

// A JB7 backup's compilation: untagged "Artist   Title.wav" names keep both
// parts, the "[DL]" suffix is kept, and the folder's order is the play order.
func TestScanJB7Backup(t *testing.T) {
	root := t.TempDir()
	files(t, root, "hardfi/music/Various   Ladykillers [DL]/Garbage   Stupid Girl.wav", "hardfi/id")
	for _, dir := range []string{root, filepath.Join(root, "hardfi")} {
		a := scan(t, dir, &fakeProber{}).Albums[0]
		tr := a.Tracks[0]
		if !a.Compilation || a.Title != "Ladykillers" || a.Suffix != "[DL]" || !a.FolderOrder || a.OrderUnknown() ||
			tr.Artist() != "Garbage" || tr.Title() != "Stupid Girl" {
			t.Errorf("from %s: album %+v, track %q / %q", dir, a, tr.Artist(), tr.Title())
		}
	}
	// A drive with other folders beside hardfi: still read as JB7 albums.
	files(t, root, "Other/Alb/01 x.mp3")
	if a := find(scan(t, root, &fakeProber{}), "Ladykillers"); a == nil || a.Kind != KindVinylStudio {
		t.Errorf("beside other folders: %+v", a)
	}
	plain := &Track{Name: "01 White Flag.mp3"}
	if plain.Artist() != "" || plain.Title() != "White Flag" {
		t.Errorf("plain track: %q / %q", plain.Artist(), plain.Title())
	}
	if got := (&Track{Name: "x.mp3", Info: probe.Info{Tags: probe.Tags{Artist: "Tagged"}}}).Artist(); got != "Tagged" {
		t.Errorf("tag artist %q", got)
	}
}

// Parts: one per disc, for one device folder each.
func TestAlbumParts(t *testing.T) {
	root := t.TempDir()
	files(t, root, "Pink Floyd/The Wall/CD1/01 a.mp3", "Pink Floyd/The Wall/CD2/01 b.mp3", "Pink Floyd/The Wall/bonus.mp3",
		"Dido/No Angel/01 x.mp3", "Dido   Life For Rent CD2/y.wav")
	lib := scan(t, root, &fakeProber{})
	wall := find(lib, "The Wall")
	parts := wall.Parts()
	if len(parts) != 2 || parts[0].Disc != 1 || len(parts[0].Tracks) != 2 || parts[1].Disc != 2 {
		t.Errorf("The Wall parts %+v", parts)
	}
	// The loose bonus track counts as disc 1: after disc 1's numbered track, before disc 2.
	if wall.Tracks[1].Name != "bonus.mp3" {
		t.Errorf("bonus track at %s", wall.Tracks[1].Name)
	}
	if p := find(lib, "No Angel").Parts(); len(p) != 1 || p[0].Disc != 0 {
		t.Errorf("No Angel parts %+v", p)
	}
	lfr := find(lib, "Life For Rent")
	if p := lfr.Parts(); len(p) != 1 || p[0].Disc != 2 || lfr.Tracks[0].Disc != 2 {
		t.Errorf("Life For Rent CD2 parts %+v", p)
	}
}

// Tracks without numbers in a JB7 folder keep the folder's own order.
func TestPlayOrderFolderOrder(t *testing.T) {
	a := &Album{FolderOrder: true, Tracks: []*Track{{Name: "a", entry: 2}, {Name: "b", entry: 0}, {Name: "c", entry: 1}}}
	var names []string
	for _, tr := range a.PlayOrder() {
		names = append(names, tr.Name)
	}
	if got := strings.Join(names, ","); got != "b,c,a" {
		t.Errorf("order %s", got)
	}
	if got := entryOrder(filepath.Join(t.TempDir(), "missing")); len(got) != 0 {
		t.Errorf("entryOrder(missing) = %v", got)
	}
}

// Disc folders right under the scanned folder take its name; long leading
// numbers are dates, not track numbers.
func TestScanRootDiscsAndLongNumbers(t *testing.T) {
	root := filepath.Join(t.TempDir(), "The Wall")
	files(t, root, "CD1/01 a.mp3", "CD2/01 b.mp3", "CD2/20240101 rec.mp3")
	a := scan(t, root, &fakeProber{}).Albums[0]
	if a.Title != "The Wall" || len(a.Tracks) != 3 {
		t.Errorf("album %q, %d tracks", a.Title, len(a.Tracks))
	}
	if last := a.Tracks[2]; last.Name != "20240101 rec.mp3" || last.Number != 0 || !a.OrderUnknown() {
		t.Errorf("last %s number %d", last.Name, last.Number)
	}
}

// A broken link to an audio file is listed, not silently dropped.
func TestScanBrokenLink(t *testing.T) {
	root := t.TempDir()
	files(t, root, "A/B/01 a.mp3")
	if err := os.Symlink(filepath.Join(root, "gone.mp3"), filepath.Join(root, "A", "B", "02 b.mp3")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	if lib := scan(t, root, &fakeProber{}); len(lib.Skipped) != 1 || len(lib.Albums[0].Tracks) != 1 {
		t.Errorf("skipped %+v", lib.Skipped)
	}
}

func TestKindLabels(t *testing.T) {
	seen := map[string]bool{}
	for _, k := range Kinds() {
		if l := k.Label(); l == "" || seen[l] {
			t.Errorf("%s: label %q", k, l)
		}
		seen[k.Label()] = true
	}
}

// Formats our ffmpeg converts are scanned, so they can be added.
func TestIsAudioConvertible(t *testing.T) {
	for _, name := range []string{"a.opus", "b.APE", "c.wv", "d.flac", "e.ogg"} {
		if !IsAudio(name) {
			t.Errorf("%s not scanned", name)
		}
	}
	for _, name := range []string{"cover.jpg", "notes.txt", "x.cue"} {
		if IsAudio(name) {
			t.Errorf("%s scanned", name)
		}
	}
}

// An album recorded from a record plays in side order (A1, A2, B1…), from its
// tags or file names, as one album: VinylFlow's two numberings, and names alone.
func TestScanSides(t *testing.T) {
	root := t.TempDir()
	tags := func(title, track, pos string, disc int) probe.Info {
		tg := probe.Tags{Title: title, Artist: "Dido", Album: "No Angel", Position: pos, Disc: disc}
		if pos == "" {
			tg.Artist, tg.Album = "Moby", "Play"
		}
		tg.Track, _ = strconv.Atoi(track)
		if tg.Track == 0 && pos == "" {
			tg.Position = track
		}
		return probe.Info{Codec: "flac", Duration: time.Second, Tags: tg}
	}
	files(t, root,
		// VinylFlow, sequential: disc per record, VINYLPOSITION kept
		"Dido - No Angel/A1-Here With Me.flac", "Dido - No Angel/A2-Hunter.flac", "Dido - No Angel/C1-Thank You.flac",
		"Dido - No Angel/B1-Isobel.flac", "Dido - No Angel/D1-Slide.flac",
		// VinylFlow, vinyl: "A1" in the track tag
		"Moby - Play/A1-Honey.mp3", "Moby - Play/A10-Last On A.mp3", "Moby - Play/B1-Porcelain.mp3", "Moby - Play/A2-Find.mp3",
		// no tags, names only, and the folder's name
		"Air - Moon Safari/B1-Kelly.wav", "Air - Moon Safari/A1-La Femme.wav", "Air - Moon Safari/A2 - Sexy Boy.wav",
		// not a record: no side A, two at one place, or one without
		"Misc - Songs/B52 - Rock.wav", "Misc - Songs/B53 - Lobster.wav",
		"Twice - Same/A1-One.wav", "Twice - Same/A1-Two.wav",
		"Some - None/A1-One.wav", "Some - None/Two.wav",
	)
	p := &fakeProber{infos: map[string]probe.Info{
		"A1-Here With Me.flac": tags("Here With Me", "1", "A1", 1), "A2-Hunter.flac": tags("Hunter", "2", "A2", 1),
		"B1-Isobel.flac": tags("Isobel", "3", "B1", 1), "C1-Thank You.flac": tags("Thank You", "1", "C1", 2),
		"D1-Slide.flac": tags("Slide", "2", "D1", 2),
		"A1-Honey.mp3":  tags("Honey", "A1", "", 0), "A2-Find.mp3": tags("Find", "A2", "", 0),
		"A10-Last On A.mp3": tags("Last On A", "A10", "", 0), "B1-Porcelain.mp3": tags("Porcelain", "B1", "", 0),
	}}
	lib := scan(t, root, p)
	order := func(title string) string {
		a := find(lib, title)
		if a == nil {
			return "missing"
		}
		var s []string
		for _, t := range a.Tracks {
			s = append(s, fmt.Sprintf("%d:%d %s", t.Disc, t.Number, t.Title()))
		}
		return a.Artist + ": " + strings.Join(s, ", ")
	}
	for title, want := range map[string]string{
		"No Angel":    "Dido: 0:1 Here With Me, 0:2 Hunter, 0:3 Isobel, 0:4 Thank You, 0:5 Slide",
		"Play":        "Moby: 0:1 Honey, 0:2 Find, 0:3 Last On A, 0:4 Porcelain",
		"Moon Safari": "Air: 0:1 La Femme, 0:2 Sexy Boy, 0:3 Kelly",
		"Songs":       "Misc: 0:0 B52 - Rock, 0:0 B53 - Lobster",
		"Same":        "Twice: 0:0 A1-One, 0:0 A1-Two",
		"None":        "Some: 0:0 A1-One, 0:0 Two",
	} {
		if got := order(title); got != want {
			t.Errorf("%s: %s, want %s", title, got, want)
		}
	}
	if a := find(lib, "No Angel"); a == nil || len(a.Parts()) != 1 || a.OrderUnknown() {
		t.Error("a double LP should be one album, in a known order")
	}
}

// The review's cases: a JB7 backup's names aren't side positions; records in
// disc folders, each with sides from A; an artist's folder of "Artist -
// Album" folders; the album folder chosen itself; tags' wider forms.
func TestScanSidesMore(t *testing.T) {
	root := t.TempDir()
	pos := func(p string) probe.Info {
		return probe.Info{Codec: "flac", Duration: time.Second, Tags: probe.Tags{Title: p, Artist: "Box", Album: "Wide", Position: p}}
	}
	files(t, root,
		"hardfi/music/Various   Hits/A1   Caught In The Middle.mp3", "hardfi/music/Various   Hits/B52s   Love Shack.mp3",
		"Box/Set/CD1/B1-Two.wav", "Box/Set/CD1/A1-One.wav", "Box/Set/CD2/A1-Three.wav", "Box/Set/CD2/B1-Four.wav",
		"Dido/Dido - No Angel/A1-Here With Me.wav", "Dido/Dido - No Angel/B1-Hunter.wav",
		"Tags/Wide/1.flac", "Tags/Wide/2.flac", "Tags/Wide/3.flac", "Tags/Wide/4.flac", "Tags/Wide/5.flac",
	)
	p := &fakeProber{infos: map[string]probe.Info{
		"1.flac": pos("M1"), "2.flac": pos("AA1"), "3.flac": pos("A1"), "4.flac": pos("B6-2"), "5.flac": pos("B6-1"),
	}}
	lib := scan(t, root, p)
	got := map[string]string{}
	for _, a := range lib.Albums {
		var s []string
		for _, t := range a.Tracks {
			s = append(s, fmt.Sprintf("%d:%d %s/%s", t.Disc, t.Number, t.Artist(), t.Title()))
		}
		if a.FolderOrder {
			slices.Sort(s) // the folder's own order, whatever it is
		}
		got[a.Artist+" | "+a.Title] = strings.Join(s, ", ")
	}
	for album, want := range map[string]string{
		"Various Artists | Hits": "0:0 A1/Caught In The Middle, 0:0 B52s/Love Shack",
		"Box | Set":              "1:1 /One, 1:2 /Two, 2:1 /Three, 2:2 /Four",
		"Dido | No Angel":        "0:1 /Here With Me, 0:2 /Hunter",
		"Box | Wide":             "0:1 Box/A1, 0:2 Box/AA1, 0:3 Box/B6-1, 0:4 Box/B6-2, 0:5 Box/M1",
	} {
		if got[album] != want {
			t.Errorf("%s: %q, want %q (all: %v)", album, got[album], want, got)
		}
	}
	// The album folder chosen itself, untagged: its name.
	one := filepath.Join(t.TempDir(), "Air - Moon Safari")
	files(t, one, "A1-La Femme.wav", "A2-Sexy Boy.wav")
	if lib := scan(t, one, &fakeProber{}); len(lib.Albums) != 1 || lib.Albums[0].Artist != "Air" || lib.Albums[0].Title != "Moon Safari" {
		t.Errorf("chosen itself: %+v", lib.Albums[0])
	}
}
