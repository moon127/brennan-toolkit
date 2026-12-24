package transfer

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/encode"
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
	if len(plan.Items) != 1 || string(plan.Items[0].Album.Info) != own || !plan.Items[0].KeptInfo ||
		len(plan.Items[0].Part.Tracks) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	// Edited in a text editor that added a byte-order mark and curly quotes,
	// and an accent: spelled in plain ASCII, not refused.
	if err := os.WriteFile(filepath.Join(dir, "id"), []byte("\ufeffVarious / Ladykillers\n\nBritpop\nGarbage / Don’t Cry, Café\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := string(Make([]*library.Album{a}, device.JB7(), Options{}).Items[0].Album.Info); got !=
		"Various / Ladykillers\r\r\n\r\r\nBritpop\r\r\nGarbage / Don't Cry, Cafe\r\r\n" {
		t.Errorf("edited id = %q", got)
	}
	// Edited by hand with an empty title line, a CR inside a line and extra
	// spaces: cleaned as made ones are.
	if err := os.WriteFile(filepath.Join(dir, "id"), []byte("\r\n1996\r\nBrit\rpop\r\n  Garbage  /  Stupid Girl \r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := string(Make([]*library.Album{a}, device.JB7(), Options{}).Items[0].Album.Info); got !=
		"Unknown Artist / Unknown Album\r\r\n1996\r\r\nBrit pop\r\r\nGarbage / Stupid Girl\r\r\n" {
		t.Errorf("cleaned id = %q", got)
	}
	// Edited by hand, saved with LF endings and a tab: written with CR CR LF.
	if err := os.WriteFile(filepath.Join(dir, "id"), []byte("Various / Ladykillers\n1996\nBrit\tpop\nGarbage / Stupid Girl\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := string(Make([]*library.Album{a}, device.JB7(), Options{}).Items[0].Album.Info); got !=
		"Various / Ladykillers\r\r\n1996\r\r\nBrit pop\r\r\nGarbage / Stupid Girl\r\r\n" {
		t.Errorf("hand-edited id = %q", got)
	}
	if it := Make([]*library.Album{a}, device.JB7(), Options{NoInfo: true}).Items[0]; it.Album.Info != nil || it.KeptInfo {
		t.Error("--id-files none wrote an info file")
	}
	if plan.Items[0].Album.Files[0].Name != "Garbage   Stupid Girl.wav" {
		t.Errorf("name = %q", plan.Items[0].Album.Files[0].Name)
	}
	p := device.JB7()
	p.IDFile = ""
	if it := Make([]*library.Album{a}, p, Options{}).Items[0]; it.Album.Info != nil || it.KeptInfo {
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
	own := "A / B (chosen)\r\r\n2000\r\r\nPop\r\r\nFirst\r\r\nb\r\r\nc\r\r\nd\r\r\n"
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
	// The source's own id file (one line a track) is kept, with only the lines
	// of the tracks going.
	if got := string(plan.Items[0].Album.Info); got != "A / B (chosen)\r\r\n2000\r\r\nPop\r\r\nFirst\r\r\n" ||
		!plan.Items[0].KeptInfo {
		t.Errorf("id = %q", got)
	}
	// One that doesn't line up with the tracks (a JB7 backup's lists the whole
	// CD): one is made from the tags instead.
	if err := os.WriteFile(filepath.Join(dir, "id"), []byte(own+"e\r\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan = Make([]*library.Album{a}, device.JB7(), Options{})
	if got := string(plan.Items[0].Album.Info); got != "A / B\r\r\n\r\r\n\r\r\nOne\r\r\n" || plan.Items[0].KeptInfo {
		t.Errorf("id = %q", got)
	}
}

// An info file is kept only when it fits the album, and Unfit says why not.
func TestUnfit(t *testing.T) {
	for in, want := range map[string]string{
		"A / B\r\r\n\r\r\n\r\r\nOne\r\r\n": "",
		"A / B\n1999\nPop\nOne\n":          "",
		"\ufeffBjörk / Don’t\n\n\nOne\n":   "",
		"A / B\n1999\nPop\nOne\nTwo\n":     "it has 5 lines, and the album needs 4",
		"A / B\n1999\nOne\n":               "it has 3 lines, and the album needs 4",
		"A / B\r\r\rOne\r":                 "it has 1 line,",
		"A / B\n\n\n\xe9t\xe9\n":           "isn't saved as UTF-8",
		"":                                 "it's empty",
	} {
		if got := Unfit([]byte(in), 1); want == "" && got != "" || want != "" && !strings.Contains(got, want) {
			t.Errorf("Unfit(%q) = %q, want %q", in, got, want)
		}
	}
	if got := Unfit(make([]byte, 2<<20), 1); got != "it's over 1 MB" {
		t.Error(got)
	}
	if got := Unfit([]byte("A\n\n\n"), 2); !strings.Contains(got, "each of its 2 tracks") {
		t.Error(got)
	}
	if got := Unfit([]byte("A\n\n\nx\n"), 2); !strings.Contains(got, "1 track") && !strings.Contains(got, "2 tracks") {
		t.Error(got)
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

func track(name, title, codec string, n int, info probe.Info) *library.Track {
	info.Codec = codec
	info.Tags = probe.Tags{Title: title, Track: n}
	return &library.Track{Path: "/src/" + name, Name: name, Size: 1000, Info: info}
}

// allPlain has every WAV count as having the plain header, for tests whose
// files don't exist.
func allPlain(t *testing.T) {
	t.Helper()
	old := plainWAV
	plainWAV = func(string) bool { return true }
	t.Cleanup(func() { plainWAV = old })
}

func TestMakeConverts(t *testing.T) {
	allPlain(t)
	minute := probe.Info{Duration: time.Minute}
	cd := probe.Info{Duration: time.Minute, SampleRate: 44100, Channels: 2}
	hires := probe.Info{Duration: time.Minute, SampleRate: 96000, Channels: 2, BitsPerSample: 24}
	album := func() *library.Album {
		return &library.Album{Dir: t.TempDir(), Artist: "Bjork", Title: "Homogenic", Tracks: []*library.Track{
			track("01 Hunter.flac", "Hunter", "flac", 1, minute),
			track("02 Joga.mp3", "Joga", "mp3", 2, minute),
			track("03 Unravel.wav", "Unravel", "pcm_s16le", 3, cd),
			track("04 Bachelorette.wav", "Bachelorette", "pcm_s24le", 4, hires),
			track("05 All Neon Like.m4a", "All Neon Like", "alac", 5, minute),
		}}
	}
	mp3At := func(k int) encode.Target { return encode.Target{Format: encode.MP3, Bitrate: k} }
	wav := encode.Target{Format: encode.CDWAV}
	for _, c := range []struct {
		opt   Options
		names string
		conv  map[int]encode.Target
	}{
		{Options{As: AsAuto}, "Hunter.mp3|Joga.mp3|Unravel.wav|Bachelorette.mp3|All Neon Like.mp3",
			map[int]encode.Target{0: mp3At(0), 3: mp3At(0), 4: mp3At(0)}},
		{Options{As: AsMP3, Bitrate: 192}, "Hunter.mp3|Joga.mp3|Unravel.mp3|Bachelorette.mp3|All Neon Like.mp3",
			map[int]encode.Target{0: mp3At(192), 2: mp3At(192), 3: mp3At(192), 4: mp3At(192)}},
		{Options{As: AsWAV}, "Hunter.wav|Joga.mp3|Unravel.wav|Bachelorette.wav|All Neon Like.wav",
			map[int]encode.Target{0: wav, 3: wav, 4: wav}},
	} {
		plan := Make([]*library.Album{album()}, device.JB7(), c.opt)
		if len(plan.Items) != 1 {
			t.Fatalf("%s: %+v", c.opt.As, plan)
		}
		it := plan.Items[0]
		var names []string
		for _, f := range it.Album.Files {
			names = append(names, f.Name)
		}
		if got := strings.Join(names, "|"); got != c.names {
			t.Errorf("%s: names %s, want %s", c.opt.As, got, c.names)
		}
		got := map[int]encode.Target{}
		for _, cv := range it.Convert {
			got[cv.File] = cv.Target
			if cv.Track != it.Source.Tracks[cv.File] || it.Album.Files[cv.File].Source != cv.Track.Path {
				t.Errorf("%s: convert %+v", c.opt.As, cv)
			}
			if want := encode.Estimate(cv.Track.Info, cv.Track.Size, cv.Target); it.Album.Files[cv.File].Size != want {
				t.Errorf("%s: size %d, want the estimate %d", c.opt.As, it.Album.Files[cv.File].Size, want)
			}
		}
		if !maps.Equal(got, c.conv) {
			t.Errorf("%s: converts %v, want %v", c.opt.As, got, c.conv)
		}
		if it.Album.Files[1].Size != 1000 {
			t.Errorf("%s: a copied file's size is its own: %d", c.opt.As, it.Album.Files[1].Size)
		}
	}
	// As it is: the album isn't added.
	plan := Make([]*library.Album{album()}, device.JB7(), Options{})
	if len(plan.Items) != 0 || len(plan.Refused) != 1 || !strings.Contains(plan.Refused[0].Reason, "1 FLAC track, which needs converting") {
		t.Errorf("as it is: %+v", plan)
	}
}

func TestMakeRefusesConversionsOver4GB(t *testing.T) {
	long := track("01 Side A.flac", "Side A", "flac", 1, probe.Info{Duration: 7 * time.Hour})
	a := &library.Album{Dir: t.TempDir(), Artist: "Eno", Title: "Long", Tracks: []*library.Track{long}}
	if plan := Make([]*library.Album{a}, device.JB7(), Options{As: AsWAV}); len(plan.Refused) != 1 ||
		!strings.Contains(plan.Refused[0].Reason, "over 4 GB") {
		t.Errorf("WAV: %+v", plan)
	}
	if plan := Make([]*library.Album{a}, device.JB7(), Options{As: AsAuto}); len(plan.Items) != 1 {
		t.Errorf("MP3 fits: %+v", plan)
	}
}

func TestMakeJudgesByWhatsInside(t *testing.T) {
	fake := track("01 Hunter.mp3", "Hunter", "aac", 1, probe.Info{Duration: time.Minute})
	a := &library.Album{Dir: t.TempDir(), Artist: "Bjork", Title: "Homogenic", Tracks: []*library.Track{fake}}
	plan := Make([]*library.Album{a}, device.JB7(), Options{As: AsAuto})
	if len(plan.Items) != 1 || len(plan.Items[0].Convert) != 1 || plan.Items[0].Album.Files[0].Name != "Hunter.mp3" {
		t.Errorf("an .mp3 holding AAC is converted: %+v", plan)
	}
	plan = Make([]*library.Album{a}, device.JB7(), Options{})
	if len(plan.Refused) != 1 || plan.Refused[0].Reason != "has 1 MP3 track that holds aac, which needs converting" {
		t.Errorf("as it is: %+v", plan.Refused)
	}
}

func TestMakeLeavesOutWhatCantBeDecoded(t *testing.T) {
	voice := track("01 Memo.wav", "Memo", "adpcm_ima_wav", 1, probe.Info{Duration: time.Minute, SampleRate: 8000, Channels: 1})
	song := track("02 Song.flac", "Song", "flac", 2, probe.Info{Duration: time.Minute})
	a := &library.Album{Dir: t.TempDir(), Artist: "Me", Title: "Memos", Tracks: []*library.Track{voice, song}}
	plan := Make([]*library.Album{a}, device.JB7(), Options{As: AsAuto})
	if len(plan.Items) != 1 || len(plan.Items[0].Album.Files) != 1 || len(plan.Items[0].Left) != 1 ||
		plan.Items[0].Left[0].Reason != "in a format that can't be converted (adpcm_ima_wav)" {
		t.Errorf("plan %+v", plan)
	}
	a.Tracks = a.Tracks[:1]
	plan = Make([]*library.Album{a}, device.JB7(), Options{As: AsAuto})
	if len(plan.Refused) != 1 || !strings.Contains(plan.Refused[0].Reason, "has no tracks that can be added: in a format that can't be converted") {
		t.Errorf("only that track: %+v", plan.Refused)
	}
}

func TestMakeRewritesWAVsWithExtraChunks(t *testing.T) {
	old := plainWAV
	plainWAV = func(path string) bool { return !strings.Contains(path, "tagged") }
	t.Cleanup(func() { plainWAV = old })
	cd := probe.Info{Duration: time.Minute, SampleRate: 44100, Channels: 2}
	a := &library.Album{Dir: t.TempDir(), Artist: "Bjork", Title: "Homogenic", Tracks: []*library.Track{
		track("01 Plain.wav", "Plain", "pcm_s16le", 1, cd),
		track("02 tagged.wav", "Tagged", "pcm_s16le", 2, cd),
	}}
	wav := encode.Target{Format: encode.CDWAV}
	for _, as := range []As{AsAuto, AsWAV} {
		plan := Make([]*library.Album{a}, device.JB7(), Options{As: as})
		if len(plan.Items) != 1 || len(plan.Items[0].Convert) != 1 || plan.Items[0].Convert[0].File != 1 ||
			plan.Items[0].Convert[0].Target != wav {
			t.Errorf("%s: %+v", as, plan.Items)
		}
	}
	// As it is: copied as it is.
	if plan := Make([]*library.Album{a}, device.JB7(), Options{}); len(plan.Items) != 1 || len(plan.Items[0].Convert) != 0 {
		t.Errorf("as it is: %+v", plan)
	}
}

// Each WAV's header is read once a plan, however often its target is asked.
func TestMakeReadsEachHeaderOnce(t *testing.T) {
	reads := map[string]int{}
	old := plainWAV
	plainWAV = func(p string) bool { reads[p]++; return false }
	t.Cleanup(func() { plainWAV = old })
	cd := probe.Info{Duration: time.Minute, SampleRate: 44100, Channels: 2}
	a := &library.Album{Dir: t.TempDir(), Artist: "A", Title: "B", Tracks: []*library.Track{
		track("01 One.wav", "One", "pcm_s16le", 1, cd), track("02 Two.wav", "Two", "pcm_s16le", 2, cd)}}
	plan := Make([]*library.Album{a}, device.JB7(), Options{As: AsAuto})
	if len(plan.Items) != 1 || len(plan.Items[0].Convert) != 2 {
		t.Fatalf("both rewritten: %+v", plan)
	}
	for p, n := range reads {
		if n != 1 {
			t.Errorf("%s read %d times", p, n)
		}
	}
	if len(reads) != 2 {
		t.Errorf("reads: %v", reads)
	}
	// Without Make (no cache), it's read each time.
	if (Options{As: AsAuto}).isPlain("x"); reads["x"] != 1 {
		t.Errorf("uncached: %v", reads)
	}
}

// Options.Suffix goes after a disc's " CD<n>", an album's own suffix wins, and
// two albums of one name still get " (2)".
func TestMakeSuffix(t *testing.T) {
	t1, t2 := mp3("1-01 a.mp3", "Porcelain", 1), mp3("2-01 b.mp3", "Honey", 1)
	t1.Disc, t2.Disc = 1, 2
	discs := &library.Album{Dir: t.TempDir(), Artist: "Moby", Title: "Play", Tracks: []*library.Track{t1, t2}}
	own := &library.Album{Dir: t.TempDir(), Artist: "Garbage", Title: "Version 2.0", Suffix: "[CD]",
		Tracks: []*library.Track{mp3("01 a.mp3", "Temptation Waits", 1)}}
	same1 := &library.Album{Dir: t.TempDir(), Artist: "Dido", Title: "No Angel", Tracks: []*library.Track{mp3("01 a.mp3", "Here With Me", 1)}}
	same2 := &library.Album{Dir: t.TempDir(), Artist: "Dido", Title: "No Angel", Tracks: []*library.Track{mp3("01 b.mp3", "Hunter", 1)}}
	plan := Make([]*library.Album{discs, own, same1, same2}, device.JB7(), Options{Suffix: "[DL]"})
	var dirs []string
	for _, it := range plan.Items {
		dirs = append(dirs, it.Album.Dir)
	}
	if got := strings.Join(dirs, "|"); got != "Moby   Play CD1 [DL]|Moby   Play CD2 [DL]|Garbage   Version 2.0 [CD]|"+
		"Dido   No Angel [DL]|Dido   No Angel [DL] (2)" {
		t.Errorf("dirs = %s", got)
	}
}

// Best sound: lossless tracks the player can't play stay lossless (as CD WAV
// for the JB7), lossy ones become MP3 at the chosen quality, and what it plays
// is copied as it is.
func TestMakeBest(t *testing.T) {
	allPlain(t)
	minute := probe.Info{Duration: time.Minute}
	cd := probe.Info{Duration: time.Minute, SampleRate: 44100, Channels: 2}
	hires := probe.Info{Duration: time.Minute, SampleRate: 96000, Channels: 2, BitsPerSample: 24}
	a := &library.Album{Dir: t.TempDir(), Artist: "Bjork", Title: "Homogenic", Tracks: []*library.Track{
		track("01 Hunter.flac", "Hunter", "flac", 1, minute),
		track("02 Joga.mp3", "Joga", "mp3", 2, minute),
		track("03 Unravel.wav", "Unravel", "pcm_s16le", 3, cd),
		track("04 Bachelorette.wav", "Bachelorette", "pcm_s24le", 4, hires),
		track("05 All Neon Like.m4a", "All Neon Like", "alac", 5, minute),
		track("06 5 Years.aiff", "5 Years", "pcm_s16be", 6, cd),
		track("07 Immature.m4a", "Immature", "aac", 7, minute),
		track("08 Alarm Call.ogg", "Alarm Call", "vorbis", 8, minute),
	}}
	plan := Make([]*library.Album{a}, device.JB7(), Options{As: AsBest, Bitrate: 256})
	if len(plan.Items) != 1 {
		t.Fatalf("%+v", plan)
	}
	it := plan.Items[0]
	var names []string
	for _, f := range it.Album.Files {
		names = append(names, f.Name)
	}
	want := "Hunter.wav|Joga.mp3|Unravel.wav|Bachelorette.wav|All Neon Like.wav|5 Years.wav|Immature.mp3|Alarm Call.mp3"
	if got := strings.Join(names, "|"); got != want {
		t.Errorf("names %s, want %s", got, want)
	}
	wav, mp3 := encode.Target{Format: encode.CDWAV}, encode.Target{Format: encode.MP3, Bitrate: 256}
	conv := map[int]encode.Target{}
	for _, c := range it.Convert {
		conv[c.File] = c.Target
	}
	if !maps.Equal(conv, map[int]encode.Target{0: wav, 3: wav, 4: wav, 5: wav, 6: mp3, 7: mp3}) {
		t.Errorf("converts %v", conv)
	}
	// A player with no lossless format of its own: lossless tracks become MP3.
	p := device.JB7()
	p.Lossless = ""
	plan = Make([]*library.Album{a}, p, Options{As: AsBest, Bitrate: 256})
	for _, c := range plan.Items[0].Convert {
		if c.Target != mp3 {
			t.Errorf("track %d: %v", c.File, c.Target)
		}
	}
}

// Every player's lossless format is one the app can make, and lossless.
func TestProfilesLossless(t *testing.T) {
	for _, p := range device.Profiles() {
		if f := encode.Format(p.Lossless); f != "" && f != encode.CDWAV && f != encode.FLAC {
			t.Errorf("%s: Lossless %q isn't a lossless format the app makes", p.ID, p.Lossless)
		}
	}
}

// A player that plays FLAC (as later ones will): Best sound copies its FLACs
// as they are and makes other lossless tracks into FLAC; lossy ones still MP3.
func TestMakeBestFLACPlayer(t *testing.T) {
	minute := probe.Info{Duration: time.Minute}
	p := device.JB7()
	p.Formats = append(p.Formats, "flac")
	p.Lossless = "flac"
	a := &library.Album{Dir: t.TempDir(), Artist: "A", Title: "B", Tracks: []*library.Track{
		track("01 One.flac", "One", "flac", 1, minute),
		track("02 Two.m4a", "Two", "alac", 2, minute),
		track("03 Three.m4a", "Three", "aac", 3, minute),
		track("04 Four.flac", "Four", "mp3", 4, minute), // MP3 inside (lossy): converted to MP3
	}}
	plan := Make([]*library.Album{a}, p, Options{As: AsBest, Bitrate: 320})
	conv := map[int]encode.Format{}
	for _, c := range plan.Items[0].Convert {
		conv[c.File] = c.Target.Format
	}
	if !maps.Equal(conv, map[int]encode.Format{1: encode.FLAC, 2: encode.MP3, 3: encode.MP3}) {
		t.Errorf("converts %v", conv)
	}
}

// A disc's own folder pictures come before the album's, then the tracks'
// own; a link or something too big is passed over.
func TestCoversForADisc(t *testing.T) {
	dir := t.TempDir()
	for name, size := range map[string]int{"CD1/folder.jpg": 4, "CD1/scan.png": 4, "cover.jpg": 4, "big.jpg": library.MaxFolderImage + 1} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(dir, "big.jpg"), filepath.Join(dir, "CD1", "front.jpg")); err != nil {
		t.Skip(err) // no links here (Windows without the right)
	}
	one, two := mp3("01 A.mp3", "A", 1), mp3("01 B.mp3", "B", 1)
	one.Path, one.Disc, one.Info.HasCover = filepath.Join(dir, "CD1", "01 A.mp3"), 1, true
	two.Path, two.Disc = filepath.Join(dir, "CD2", "01 B.mp3"), 2
	a := &library.Album{Dir: dir, Artist: "Moby", Title: "Play", Tracks: []*library.Track{one, two}}
	plan := Make([]*library.Album{a}, device.B2(), Options{})
	want := []CoverSource{{Path: filepath.Join(dir, "CD1", "folder.jpg")}, {Path: filepath.Join(dir, "CD1", "scan.png")},
		{Path: filepath.Join(dir, "cover.jpg")}, {Path: one.Path, InTags: true}}
	if len(plan.Items) != 2 || !slices.Equal(plan.Items[0].Covers, want) || plan.Items[0].CoverSide != 500 ||
		plan.Items[0].Album.Cover.Name != "cover.jpg" || !slices.Equal(plan.Items[1].Covers, want[2:3]) {
		t.Errorf("%+v\n%+v", plan.Items[0].Covers, plan.Items[1].Covers)
	}
	if jb7 := Make([]*library.Album{a}, device.JB7(), Options{}); jb7.Items[0].Covers != nil || jb7.Items[0].Album.Cover.Name != "" {
		t.Error("a cover for the JB7")
	}
}
