package transfer

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/probe"
)

func mp3(name, title string, n int) *library.Track {
	return &library.Track{Path: "/src/" + name, Name: name, Size: 100,
		Info: probe.Info{Codec: "mp3", Tags: probe.Tags{Title: title, Track: n}}}
}

func TestMakeNamesAlbumsAndTracks(t *testing.T) {
	a := &library.Album{Dir: t.TempDir(), Artist: "Dido", Title: "No Angel", Tracks: []*library.Track{
		mp3("01 Here With Me.mp3", "Here With Me", 1),
		mp3("02 Hunter.mp3", "Hunter", 2),
		mp3("03 intro.mp3", "intro", 3),
		mp3("04 Hunter.mp3", "Hunter", 4),
	}}
	a.Tracks[0].Info.Tags.Year = 1999
	a.Tracks[1].Info.Tags.Genre = "Pop"
	plan := Make([]*library.Album{a}, device.JB7(), Options{})
	if len(plan.Refused) != 0 || len(plan.Items) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	it := plan.Items[0]
	if it.Album.Dir != "Dido   No Angel" || it.Source != a || it.Disc != 0 {
		t.Errorf("item = %+v", it)
	}
	var names []string
	for _, f := range it.Album.Files {
		names = append(names, f.Name)
	}
	// The JB7's own style; "intro" gets its number so the JB7 can see it, and a
	// repeated title is made unique.
	if got := strings.Join(names, "|"); got != "Here With Me.mp3|Hunter.mp3|03 intro.mp3|Hunter (2).mp3" {
		t.Errorf("names = %s", got)
	}
	if it.Album.Files[1].Source != "/src/02 Hunter.mp3" || it.Album.Files[1].Size != 100 {
		t.Errorf("file = %+v", it.Album.Files[1])
	}
	want := "Dido / No Angel\r\r\n1999\r\r\nPop\r\r\nHere With Me\r\r\nHunter\r\r\nintro\r\r\nHunter\r\r\n"
	if string(it.Album.Info) != want {
		t.Errorf("id =\n%q\nwant\n%q", it.Album.Info, want)
	}
	if plan.Size() != 400+int64(len(want)) {
		t.Errorf("Size = %d", plan.Size())
	}
	numbered := Make([]*library.Album{a}, device.JB7(), Options{Numbered: true})
	if got := numbered.Items[0].Album.Files[1].Name; got != "02 Hunter.mp3" {
		t.Errorf("numbered = %s", got)
	}
}

func TestMakeCompilationAndDiscs(t *testing.T) {
	t1 := mp3("1-01 a.mp3", "Stupid Girl", 1)
	t1.Info.Tags.Artist, t1.Disc = "Garbage", 1
	t2 := mp3("2-01 b.mp3", "Weak", 1)
	t2.Info.Tags.Artist, t2.Disc = "Skunk Anansie", 2
	a := &library.Album{Dir: t.TempDir(), Artist: library.CompilationArtist, Title: "Ladykillers", Compilation: true,
		Suffix: "[DL]", Tracks: []*library.Track{t1, t2}}
	plan := Make([]*library.Album{a}, device.JB7(), Options{})
	if len(plan.Items) != 2 {
		t.Fatalf("items = %d", len(plan.Items))
	}
	one, two := plan.Items[0], plan.Items[1]
	if one.Album.Dir != "Various   Ladykillers CD1 [DL]" || two.Album.Dir != "Various   Ladykillers CD2 [DL]" || two.Disc != 2 {
		t.Errorf("dirs = %q, %q", one.Album.Dir, two.Album.Dir)
	}
	if one.Album.Files[0].Name != "Garbage   Stupid Girl.mp3" {
		t.Errorf("track = %q", one.Album.Files[0].Name)
	}
	if want := "Various / Ladykillers CD2\r\r\n\r\r\n\r\r\nSkunk Anansie / Weak\r\r\n"; string(two.Album.Info) != want {
		t.Errorf("id = %q", two.Album.Info)
	}
}

// Two albums that would share a folder get distinct ones.
func TestMakeKeepsFoldersApart(t *testing.T) {
	a := &library.Album{Dir: "/x", Artist: "A", Title: "Hits", Tracks: []*library.Track{mp3("1.mp3", "One", 1)}}
	b := &library.Album{Dir: "/y", Artist: "a", Title: "hits", Tracks: []*library.Track{mp3("1.mp3", "One", 1)}}
	plan := Make([]*library.Album{a, b}, device.JB7(), Options{})
	if plan.Items[0].Album.Dir != "A   Hits" || plan.Items[1].Album.Dir != "a   hits (2)" {
		t.Errorf("dirs = %q, %q", plan.Items[0].Album.Dir, plan.Items[1].Album.Dir)
	}
}

// A JB7 backup's own id file is kept as the JB7 wrote it.
func TestMakeKeepsTheSourcesIDFile(t *testing.T) {
	dir := t.TempDir()
	own := "Various / Ladykillers\r\r\n\r\r\n\r\r\nGarbage / Stupid Girl\r\r\n"
	if err := os.WriteFile(filepath.Join(dir, "id"), []byte(own), 0o644); err != nil {
		t.Fatal(err)
	}
	wav := &library.Track{Path: filepath.Join(dir, "Garbage   Stupid Girl.wav"), Name: "Garbage   Stupid Girl.wav",
		Info: probe.Info{Codec: "pcm_s16le", SampleRate: 44100, Channels: 2, BitsPerSample: 16}}
	a := &library.Album{Dir: dir, Artist: "Various", Title: "Ladykillers", Compilation: true, FolderOrder: true,
		Tracks: []*library.Track{wav}}
	plan := Make([]*library.Album{a}, device.JB7(), Options{})
	if len(plan.Items) != 1 || string(plan.Items[0].Album.Info) != own {
		t.Fatalf("plan = %+v", plan)
	}
	if plan.Items[0].Album.Files[0].Name != "Garbage   Stupid Girl.wav" {
		t.Errorf("name = %q", plan.Items[0].Album.Files[0].Name)
	}
	p := device.JB7()
	p.IDFile = ""
	if Make([]*library.Album{a}, p, Options{}).Items[0].Album.Info != nil {
		t.Error("an info file for a profile without one")
	}
}

func TestMakeRefuses(t *testing.T) {
	flac := &library.Track{Name: "a.flac", Info: probe.Info{Codec: "flac"}}
	m4p := &library.Track{Name: "b.m4p", Protected: true}
	maybe := &library.Track{Name: "c.m4a", MaybeProtected: true, Err: errors.New("x")}
	broken := &library.Track{Name: "d.mp3", Err: errors.New("x")}
	hires := &library.Track{Name: "e.wav", Info: probe.Info{Codec: "pcm_s24le", SampleRate: 96000, Channels: 2, BitsPerSample: 24}}
	mono := &library.Track{Name: "f.WAV", Info: probe.Info{Codec: "pcm_s16le", SampleRate: 44100, Channels: 1}}
	noext := &library.Track{Name: "g", Info: probe.Info{Codec: "mp3"}}
	surround := &library.Track{Name: "s.wav", Info: probe.Info{Codec: "pcm_s16le", SampleRate: 48000, Channels: 6}}
	good := mp3("h.mp3", "H", 1)
	for _, tt := range []struct {
		tracks []*library.Track
		want   string
	}{
		{nil, "no tracks"},
		{[]*library.Track{good, flac, flac}, "has 2 FLAC tracks, which need converting"},
		{[]*library.Track{m4p, maybe}, "has no tracks that can be added: copy-protected (DRM)"},
		{[]*library.Track{broken, flac}, "has 1 FLAC track, which needs converting"},
		{[]*library.Track{{Name: "big.wav", Size: 1 << 32, Info: probe.Info{Codec: "pcm_s16le", SampleRate: 44100, Channels: 2}}},
			"has 1 track over 4 GB, too big for a FAT32 drive"},
		{[]*library.Track{mp3("1.mp3", "Звезда", 1)}, "has 1 track whose name has no letters the JB7 can show " +
			"(it shows plain A to Z), which needs a romanised name in its tags"},
		{[]*library.Track{hires}, "has 1 WAV track that isn't CD quality (24-bit, 96 kHz, stereo), which needs converting"},
		{[]*library.Track{mono}, "has 1 WAV track that isn't CD quality (16-bit, 44.1 kHz, mono), which needs converting"},
		{[]*library.Track{surround}, "has 1 WAV track that isn't CD quality (16-bit, 48 kHz, 6 channels), which needs converting"},
		{[]*library.Track{noext}, "has 1 unknown-format track, which needs converting"},
	} {
		a := &library.Album{Dir: "/x", Artist: "A", Title: "B", Tracks: tt.tracks}
		plan := Make([]*library.Album{a}, device.JB7(), Options{})
		if len(plan.Items) != 0 || len(plan.Refused) != 1 || plan.Refused[0].Reason != tt.want || plan.Refused[0].Source != a {
			t.Errorf("got %+v, want %q", plan, tt.want)
		}
	}
}

// Copy-protected and unreadable tracks are left out; the rest goes.
func TestMakeLeavesOutTracks(t *testing.T) {
	m4p := &library.Track{Name: "02 b.m4p", Protected: true}
	maybe := &library.Track{Name: "03 c.m4a", MaybeProtected: true, Err: errors.New("x")}
	broken := &library.Track{Name: "04 d.mp3", Err: errors.New("x")}
	dir := t.TempDir()
	own := "A / B\r\r\n\r\r\n\r\r\nOne\r\r\nb\r\r\nc\r\r\nd\r\r\n"
	if err := os.WriteFile(filepath.Join(dir, "id"), []byte(own), 0o644); err != nil {
		t.Fatal(err)
	}
	a := &library.Album{Dir: dir, Artist: "A", Title: "B", Tracks: []*library.Track{mp3("01 a.mp3", "One", 1), m4p, maybe, broken}}
	plan := Make([]*library.Album{a}, device.JB7(), Options{})
	if len(plan.Items) != 1 || len(plan.Items[0].Album.Files) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	var why []string
	for _, l := range plan.Items[0].Left {
		why = append(why, l.Track.Name+": "+l.Reason)
	}
	if got := strings.Join(why, "|"); got != "02 b.m4p: copy-protected (DRM)|03 c.m4a: possibly copy-protected (DRM): "+
		"it couldn't be read|04 d.mp3: couldn't be read" {
		t.Errorf("left = %s", got)
	}
	// The source's id file lists tracks that aren't going: one is made instead.
	if got := string(plan.Items[0].Album.Info); got != "A / B\r\r\n\r\r\n\r\r\nOne\r\r\n" {
		t.Errorf("id = %q", got)
	}
}

// An info file is kept only when it fits the album.
func TestFits(t *testing.T) {
	p := device.JB7()
	for in, want := range map[string]bool{
		"A / B\r\r\n\r\r\n\r\r\nOne\r\r\n": true,
		"A / B\n1999\nPop\nOne\n":          true,
		"A / B\n1999\nPop\nOne\nTwo\n":     false,
		"Björk / B\n\n\nOne\n":             false,
		"":                                 false,
	} {
		if got := fits([]byte(in), 1, p); got != want {
			t.Errorf("fits(%q) = %v", in, got)
		}
	}
	p.ASCIIOnly = false
	if !fits([]byte("Björk / B\n\n\nOne\n"), 1, p) {
		t.Error("non-ASCII refused without ASCIIOnly")
	}
	if fits(make([]byte, 2<<20), 1, p) {
		t.Error("a huge file kept")
	}
}

func TestMakeRefusesUnshowableNames(t *testing.T) {
	for _, a := range []*library.Album{
		{Dir: "/x", Artist: "Кино", Title: "Звезда по имени Солнце", Tracks: []*library.Track{mp3("1.mp3", "Song", 1)}},
		{Dir: "/y", Artist: "Kino", Title: "日本", Tracks: []*library.Track{mp3("1.mp3", "Song", 1)}},
	} {
		plan := Make([]*library.Album{a}, device.JB7(), Options{})
		if len(plan.Refused) != 1 || !strings.Contains(plan.Refused[0].Reason, "romanised artist and album") {
			t.Errorf("%s: %+v", a.Title, plan)
		}
	}
	// A compilation: the album artist doesn't matter, but each track's does.
	tr := mp3("1.mp3", "Song", 1)
	tr.Info.Tags.Artist = "Кино"
	comp := &library.Album{Dir: "/z", Artist: "Кино", Title: "Hits", Compilation: true, Tracks: []*library.Track{tr}}
	if plan := Make([]*library.Album{comp}, device.JB7(), Options{}); len(plan.Refused) != 1 {
		t.Errorf("compilation: %+v", plan)
	}
	p := device.JB7()
	p.ASCIIOnly = false
	if plan := Make([]*library.Album{comp}, p, Options{}); len(plan.Items) != 1 {
		t.Errorf("without ASCIIOnly: %+v", plan)
	}
}

func TestMakeSkipsRepeats(t *testing.T) {
	a := &library.Album{Dir: "/x", Artist: "A", Title: "B", Tracks: []*library.Track{mp3("1.mp3", "One", 1)}}
	b := *a
	if plan := Make([]*library.Album{a, &b}, device.JB7(), Options{}); len(plan.Items) != 1 {
		t.Errorf("items = %d", len(plan.Items))
	}
}
