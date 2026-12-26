package device

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/moon127/brennan-toolkit/internal/layout"
)

func TestJB7Plays(t *testing.T) {
	for ext, want := range map[string]bool{
		"mp3": true, ".MP3": true, "wav": true, ".wav": true,
		"flac": false, "m4a": false, "": false, "wave": false,
	} {
		if got := JB7().Plays(ext); got != want {
			t.Errorf("Plays(%q) = %v, want %v", ext, got, want)
		}
	}
}

func TestJB7MusicPath(t *testing.T) {
	if got, want := JB7().MusicPath("/Volumes/JB7"), filepath.Join("/Volumes/JB7", "hardfi", "music"); got != want {
		t.Errorf("MusicPath = %q, want %q", got, want)
	}
}

// Each call is a fresh copy: changing one profile can't change another.
func TestProfilesAreCopies(t *testing.T) {
	p := JB7()
	p.Formats = append(p.Formats[:0], "flac")
	p.Replace['x'] = "y"
	p.MusicDir[0] = "elsewhere"
	q := JB7()
	if !q.Plays("mp3") || q.Plays("flac") || q.Replace['x'] != "" || q.MusicDir[0] != "hardfi" {
		t.Errorf("JB7() was changed through a copy: %+v", q)
	}
}

func TestByID(t *testing.T) {
	if p, ok := ByID("jb7"); !ok || p.Name != "Brennan JB7" {
		t.Errorf("ByID(jb7) = %+v, %v", p, ok)
	}
	if _, ok := ByID("b9"); ok {
		t.Error("ByID(b9) found something")
	}
	if len(Profiles()) == 0 {
		t.Error("no profiles")
	}
}

// The same players over the network: their share's top is the music folder.
func TestB2Share(t *testing.T) {
	p, ok := ByID("b2-share")
	b2 := B2()
	if !ok || !p.Share || len(p.MusicDir) != 0 || p.MakeMusicDir || p.MaxDrive != 0 || p.MBR || p.MusicPath("music") != "music" ||
		p.Name != b2.Name || p.Cover != b2.Cover || p.Numbered != b2.Numbered || !strings.Contains(p.Load, "Scan Disk") || b2.Share {
		t.Errorf("%+v", p)
	}
	if p.AlbumDir(Album{Artist: "Dido", Title: "No Angel"}) != b2.AlbumDir(Album{Artist: "Dido", Title: "No Angel"}) {
		t.Error("named apart from a USB drive's")
	}
}

func TestJB7AlbumDir(t *testing.T) {
	tests := []struct {
		name string
		a    Album
		want string
	}{
		{"plain", Album{Artist: "Dido", Title: "Life For Rent"}, "Dido   Life For Rent"},
		{"compilation uses Various", Album{Artist: "Garbage", Title: "Ladykillers - 23 Tracks To Die For", Compilation: true},
			"Various   Ladykillers - 23 Tracks To Die For"},
		{"one disc of several", Album{Artist: "Pink Floyd", Title: "The Wall", Disc: 2}, "Pink Floyd   The Wall CD2"},
		{"suffix", Album{Artist: "Dido", Title: "No Angel", Suffix: "[DL]"}, "Dido   No Angel [DL]"},
		{"disc and suffix", Album{Artist: "A", Title: "B", Disc: 1, Suffix: "[DL]"}, "A   B CD1 [DL]"},
		{"underscore replaced (LY-2)", Album{Artist: "the_band", Title: "an_album"}, "the-band   an-album"},
		{"FAT32-illegal dropped", Album{Artist: "AC/DC", Title: "Who Made Who?"}, "ACDC   Who Made Who"},
		{"dropped character between spaces", Album{Artist: "AC / DC", Title: "Back In Black"}, "AC DC   Back In Black"},
		{"tag whitespace can't fake the separator", Album{Artist: "Simon  &   Garfunkel", Title: " Bookends "},
			"Simon & Garfunkel   Bookends"},
		{"empty title", Album{Artist: "Dido", Title: ""}, "Dido   Unknown Album"},
		{"empty artist", Album{Artist: "", Title: "Life For Rent"}, "Unknown Artist   Life For Rent"},
		{"artist that cleans to nothing", Album{Artist: "???", Title: "X"}, "Unknown Artist   X"},
		{"Latin-1 tag, in ASCII as the JB7 spells it", Album{Artist: "Bj\xf6rk", Title: "Homogenic"}, "Bjork   Homogenic"},
		{"decomposed tag", Album{Artist: "Bjo\u0308rk", Title: "Homogenic"}, "Bjork   Homogenic"},
		{"no ASCII spelling", Album{Artist: "坂本龍一", Title: "Thousand Knives"}, "Unknown Artist   Thousand Knives"},
		{"leading dots", Album{Artist: "...And You Will Know Us", Title: "Source Tags"}, "And You Will Know Us   Source Tags"},
		{"a symbol spelled with a slash keeps a mark", Album{Artist: "Ed Sheeran", Title: "+-=÷× (Tour Collection)"},
			"Ed Sheeran   +-=-x (Tour Collection)"},
		{"÷ alone is a word", Album{Artist: "Ed Sheeran", Title: " ÷ "}, "Ed Sheeran   Divide"},
		{"÷ beside an invisible mark", Album{Artist: "Ed Sheeran", Title: "\ufeff÷\u200b"}, "Ed Sheeran   Divide"},
		{"a full-width slash is the tag's own", Album{Artist: "AC／DC", Title: "X"}, "ACDC   X"},
		{"a division slash too", Album{Artist: "A", Title: "1∕3 ⅓"}, "A   1-3 1-3"},
		{"subtract stays itself", Album{Artist: "Ed Sheeran", Title: "-"}, "Ed Sheeran   -"},
		{"a fraction isn't a number", Album{Artist: "A", Title: "Live ½"}, "A   Live 1-2"},
		{"a tag's own slash still dropped", Album{Artist: "AC/DC ÷", Title: "1/2"}, "ACDC -   12"},
	}
	for _, tt := range tests {
		if got := JB7().AlbumDir(tt.a); got != tt.want {
			t.Errorf("%s: AlbumDir = %q, want %q", tt.name, got, tt.want)
		}
		if got := JB7().AlbumPath(tt.a); len(got) != 1 || got[0] != tt.want {
			t.Errorf("%s: AlbumPath = %q", tt.name, got)
		}
	}
}

// The folder name reads back as the same artist and album (LY-7), whatever the tags.
func TestJB7AlbumDirRoundTrip(t *testing.T) {
	for _, a := range []Album{
		{Artist: "AC / DC", Title: "Back : In ? Black"},
		{Artist: "A \xff B", Title: "X  \t Y"},
		{Artist: "Simon  &   Garfunkel", Title: "Bookends"},
		{Artist: "\ufeffDido", Title: "No\u200b Angel"},
	} {
		dir := JB7().AlbumDir(a)
		artist, album := layout.ParseAlbumDir(dir)
		ascii := func(s string) string { return layout.Clean(layout.ASCII(layout.FixEncoding(s), "")) }
		if artist != ascii(a.Artist) || album != ascii(a.Title) {
			t.Errorf("%+v: dir %q reads back as %q / %q", a, dir, artist, album)
		}
	}
}

// Shortening keeps the disc number and suffix, so discs never merge.
func TestJB7AlbumDirLong(t *testing.T) {
	long := strings.Repeat("x", 300)
	one := JB7().AlbumDir(Album{Artist: "A", Title: long, Disc: 1, Suffix: "[DL]"})
	two := JB7().AlbumDir(Album{Artist: "A", Title: long, Disc: 2, Suffix: "[DL]"})
	if one == two || !strings.HasSuffix(one, " CD1 [DL]") || !strings.HasSuffix(two, " CD2 [DL]") {
		t.Errorf("discs merged or lost their marks: ...%q / ...%q", one[len(one)-12:], two[len(two)-12:])
	}
	if layout.Units(one) > layout.MaxNameUnits {
		t.Errorf("%d units, over %d", layout.Units(one), layout.MaxNameUnits)
	}
	// A long artist keeps half the room for the title.
	d := JB7().AlbumDir(Album{Artist: long, Title: "Title " + long})
	if _, title := layout.ParseAlbumDir(d); !strings.HasPrefix(title, "Title ") || layout.Units(d) > layout.MaxNameUnits {
		t.Errorf("long artist squeezed out the title: %q", title)
	}
}

func TestJB7TrackFile(t *testing.T) {
	tests := []struct {
		name string
		t    Track
		want string
	}{
		{"JB7 style", Track{Title: "White Flag", Number: 1, Ext: "mp3"}, "White Flag.mp3"},
		{"compilation", Track{Title: "Stupid Girl", Artist: "Garbage", Compilation: true, Ext: ".wav"},
			"Garbage   Stupid Girl.wav"},
		{"compilation without an artist", Track{Title: "Song", Compilation: true, Ext: "mp3"}, "Song.mp3"},
		{"compilation artist with a dropped character", Track{Title: "Song", Artist: "X / Y", Compilation: true, Ext: "wav"},
			"X Y   Song.wav"},
		{"numbered", Track{Title: "Stoned", Number: 2, Numbered: true, Ext: "mp3"}, "02 Stoned.mp3"},
		{"numbered compilation", Track{Title: "T", Artist: "A", Number: 12, Numbered: true, Compilation: true, Ext: "mp3"},
			"12 A   T.mp3"},
		{"numbered without a number", Track{Title: "Stoned", Numbered: true, Ext: "mp3"}, "Stoned.mp3"},
		{"numbered without a number, short name", Track{Title: "T", Numbered: true, Ext: "mp3"}, "01 T.mp3"},
		// The JB7 can't see a file an OS stores without a long name (plan §2.0).
		{"short lower-case name gets its number", Track{Title: "intro", Number: 7, Ext: "mp3"}, "07 intro.mp3"},
		{"short upper-case name gets its number", Track{Title: "ABBA", Number: 3, Ext: "MP3"}, "03 ABBA.mp3"},
		{"short digits name gets its number", Track{Title: "1979", Number: 4, Ext: "mp3"}, "04 1979.mp3"},
		{"mixed case keeps its name", Track{Title: "Hunter", Number: 2, Ext: "mp3"}, "Hunter.mp3"},
		{"accents in ASCII", Track{Title: "Café Ölé", Ext: "mp3"}, "Cafe Ole.mp3"},
		{"÷ alone as a track", Track{Title: "÷", Ext: "mp3"}, "Divide.mp3"},
		{"accent folding can make a short name", Track{Title: "été", Number: 1, Ext: "wav"}, "01 ete.wav"},
		{"as the JB7 names it", Track{Title: "What Do I Do Now?", Artist: "Sleeper", Compilation: true, Ext: "WAV"},
			"Sleeper   What Do I Do Now.wav"},
		{"underscore", Track{Title: "track_one", Ext: "mp3"}, "track-one.mp3"},
		{"medley", Track{Title: "Medley: A / B", Ext: "mp3"}, "Medley A B.mp3"},
		{"empty title", Track{Title: "", Ext: "mp3"}, "Unknown Track.mp3"},
		{"dots", Track{Title: "..", Ext: "mp3"}, "Unknown Track.mp3"},
		{"reserved name", Track{Title: "Con.Air", Ext: "mp3"}, "Con-.Air.mp3"},
		{"no extension", Track{Title: "T"}, "01 T"},
	}
	for _, tt := range tests {
		if got := JB7().TrackFile(tt.t); got != tt.want {
			t.Errorf("%s: TrackFile = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestJB7TrackFileLong(t *testing.T) {
	long := strings.Repeat("y", 300)
	f := JB7().TrackFile(Track{Title: "Song", Artist: long, Compilation: true, Number: 3, Numbered: true, Ext: "mp3"})
	if !strings.HasPrefix(f, "03 ") || !strings.HasSuffix(f, "   Song.mp3") || layout.Units(f) > layout.MaxNameUnits {
		t.Errorf("long compilation artist: %q... (%d units)", f[:10], layout.Units(f))
	}
	f = JB7().TrackFile(Track{Title: long, Ext: "flac"})
	if !strings.HasSuffix(f, ".flac") || layout.Units(f) != layout.MaxNameUnits-layout.MarkRoom {
		t.Errorf("long title: %d units", layout.Units(f))
	}
}

// Repeated titles get distinct names, still ending in .mp3, through
// layout.Taken.ClaimFile.
func TestJB7RepeatedTitles(t *testing.T) {
	taken := make(layout.Taken)
	var got []string
	for _, title := range []string{"Intro", "intro", "Intro?"} {
		got = append(got, taken.ClaimFile(JB7().TrackFile(Track{Title: title, Ext: "mp3"})))
	}
	want := []string{"Intro.mp3", "01 intro.mp3", "Intro (2).mp3"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("claim %d = %q, want %q", i, got[i], want[i])
		}
	}
}

// Making a long name unique doesn't cut its disc number or suffix.
func TestJB7LongNameClaimKeepsTail(t *testing.T) {
	a := Album{Artist: "A", Title: strings.Repeat("x", 300), Disc: 1, Suffix: "[DL]"}
	taken := make(layout.Taken)
	taken.ClaimDir(JB7().AlbumDir(a))
	second := taken.ClaimDir(JB7().AlbumDir(a))
	if !strings.HasSuffix(second, " CD1 [DL] (2)") || layout.Units(second) > layout.MaxNameUnits {
		t.Errorf("...%q (%d units)", second[len(second)-16:], layout.Units(second))
	}
}

// A huge suffix is capped, so the artist and title survive.
func TestJB7LongSuffix(t *testing.T) {
	d := JB7().AlbumDir(Album{Artist: "A", Title: "B", Suffix: strings.Repeat("s", 300)})
	if !strings.HasPrefix(d, "A   B ") || layout.Units(d) > layout.MaxNameUnits {
		t.Errorf("AlbumDir = %q...", d[:12])
	}
}

// Shortening a part of mostly dots leaves the stand-in, not nothing.
func TestJB7FitEmptiesPart(t *testing.T) {
	d := JB7().AlbumDir(Album{Artist: strings.Repeat("a", 200), Title: strings.Repeat(".", 200) + "x"})
	if artist, album := layout.ParseAlbumDir(d); album != UnknownAlbum || !strings.HasPrefix(artist, "aaa") {
		t.Errorf("AlbumDir reads back as %q / %q", artist, album)
	}
	f := JB7().TrackFile(Track{Title: strings.Repeat(".", 300) + "x", Ext: "mp3"})
	if f != UnknownTrack+".mp3" {
		t.Errorf("TrackFile = %q", f)
	}
}

// A profile without ASCIIOnly keeps accents.
func TestAccentsKeptWithoutASCIIOnly(t *testing.T) {
	p := JB7()
	p.ASCIIOnly = false
	if got := p.AlbumDir(Album{Artist: "Björk", Title: "Homogenic"}); got != "Björk   Homogenic" {
		t.Errorf("AlbumDir = %q", got)
	}
	p.LongNamesOnly = false
	if got := p.TrackFile(Track{Title: "intro", Number: 3, Ext: "mp3"}); got != "intro.mp3" {
		t.Errorf("TrackFile = %q", got)
	}
}

// The id file matches the JB7's own bytes (plan §2.0.1 #4).
func TestJB7IDText(t *testing.T) {
	got := string(JB7().IDText(Info{
		Artist: "Garbage", Title: "Ladykillers - 23 Tracks To Die For", Compilation: true,
		Tracks: []InfoTrack{{Artist: "Garbage", Title: "Stupid Girl"}, {Artist: "Sleeper", Title: "What Do I Do Now?"}},
	}))
	want := "Various / Ladykillers - 23 Tracks To Die For\r\r\n\r\r\n\r\r\n" +
		"Garbage / Stupid Girl\r\r\nSleeper / What Do I Do Now?\r\r\n"
	if got != want {
		t.Errorf("compilation:\n got %q\nwant %q", got, want)
	}
	got = string(JB7().IDText(Info{
		Artist: "Bj\xf6rk", Title: "Homo\ngenic", Year: "1997", Genre: " Electronic ",
		Tracks: []InfoTrack{{Artist: "Björk", Title: "Jóga"}, {Title: "日本"}, {Title: "  "}},
	}))
	want = "Bjork / Homo genic\r\r\n1997\r\r\nElectronic\r\r\nJoga\r\r\n??\r\r\nUnknown Track\r\r\n"
	if got != want {
		t.Errorf("album:\n got %q\nwant %q", got, want)
	}
	if got := string(JB7().IDText(Info{})); got != "Unknown Artist / Unknown Album\r\r\n\r\r\n\r\r\n" {
		t.Errorf("empty: %q", got)
	}
	p := JB7()
	p.IDFile = ""
	if p.IDText(Info{Title: "x"}) != nil {
		t.Error("a profile without an id file wrote one")
	}
}

func TestShows(t *testing.T) {
	p := JB7()
	for s, want := range map[string]bool{"Björk": true, "Кино": false, "日本 Mix": true, "": true, "???": true, "...": true} {
		if got := p.Shows(s); got != want {
			t.Errorf("Shows(%q) = %v", s, got)
		}
	}
	p.ASCIIOnly = false
	if !p.Shows("Кино") {
		t.Error("without ASCIIOnly, Cyrillic isn't shown")
	}
}

func TestInfoLine(t *testing.T) {
	p := JB7()
	for in, want := range map[string]string{
		"\ufeffBrit\u2028pop\t ": "Brit pop", "  ": "stand-in", "Bj\u00f6rk  /\rX": "Bjork / X",
	} {
		if got := p.InfoLine(in, "stand-in"); got != want {
			t.Errorf("InfoLine(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestB2Names(t *testing.T) {
	p := B2()
	if got, ok := ByID("b2"); !ok || got.Name != p.Name || !p.Plays(".FLAC") || !p.Plays("m4a") || p.Plays("aiff") || p.IDFile != "" || p.Paced {
		t.Fatalf("profile %+v", got)
	}
	for _, c := range []struct {
		a    Album
		want []string
	}{
		{Album{Artist: "Dido", Title: "No Angel"}, []string{"Dido", "No Angel"}},
		{Album{Artist: "Dido", Title: "Life for Rent", Compilation: true}, []string{"Various Artists", "Life for Rent"}},
		{Album{Artist: "The Beatles", Title: "The Beatles", Disc: 2}, []string{"The Beatles", "The Beatles (Disc 2)"}},
		{Album{Artist: "Sigur Rós", Title: "Ágætis byrjun_", Suffix: "[DL]"}, []string{"Sigur Rós", "Ágætis byrjun_ [DL]"}},
		{Album{Artist: "AC/DC", Title: "Back in Black?"}, []string{"ACDC", "Back in Black"}},
		{Album{}, []string{UnknownArtist, UnknownAlbum}},
	} {
		if got := p.AlbumPath(c.a); strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("AlbumPath(%+v) = %q, want %q", c.a, got, c.want)
		}
	}
	for _, c := range []struct {
		tr   Track
		want string
	}{
		{Track{Title: "Here With Me", Number: 1, Ext: "flac"}, "01 Here With Me.flac"},
		{Track{Title: "intro", Ext: ".m4a"}, "01 intro.m4a"},
		{Track{Title: "White Flag", Artist: "Dido", Number: 3, Compilation: true, Ext: "mp3"}, "03 Dido - White Flag.mp3"},
		{Track{Title: "Last", Number: 100, Total: 100, Ext: "wav"}, "100 Last.wav"},
		{Track{Title: "First", Number: 1, Total: 120, Ext: "wav"}, "001 First.wav"},
	} {
		if got := p.TrackFile(c.tr); got != c.want {
			t.Errorf("TrackFile(%+v) = %q, want %q", c.tr, got, c.want)
		}
	}
	// Names fit in 175 characters, with room for a " (2)" mark.
	long := strings.Repeat("Long Title ", 40)
	// (An artist folder needs no room for one: its albums share it.)
	path := p.AlbumPath(Album{Artist: long, Title: long, Disc: 3})
	if n := layout.Units(path[0]); n > 175 || n < 170 {
		t.Errorf("artist folder: %d units: %q", n, path[0])
	}
	for _, name := range []string{path[1], p.TrackFile(Track{Title: long, Artist: long, Compilation: true, Number: 7, Ext: "flac"})} {
		if n := layout.Units(name); n > 175-layout.MarkRoom {
			t.Errorf("%d units: %q", n, name)
		}
	}
	// The JB7 keeps two-digit numbers on a long album.
	if got := JB7().TrackFile(Track{Title: "A", Number: 5, Total: 120, Numbered: true, Ext: "mp3"}); got != "05 A.mp3" {
		t.Errorf("JB7: %q", got)
	}
	if d := p.AlbumPath(Album{Artist: "A", Title: long, Disc: 3})[1]; !strings.HasSuffix(d, " (Disc 3)") {
		t.Errorf("the disc was cut: %q", d)
	}
}

// The id file keeps "/" as the JB7 does, and spells a lone "÷" as names do.
func TestInfoLineDivide(t *testing.T) {
	p := JB7()
	for in, want := range map[string]string{"÷": "Divide", "+-=÷×": "+-=/x", "Live ½": "Live 1/2", "AC/DC": "AC/DC", "AC∕DC": "AC/DC"} {
		if got := p.InfoLine(in, "X"); got != want {
			t.Errorf("InfoLine(%q) = %q, want %q", in, got, want)
		}
	}
	p.ASCIIOnly = false
	if got := p.InfoLine("÷", "X"); got != "÷" {
		t.Errorf("without ASCIIOnly: %q", got)
	}
}

// The B2 family keeps symbols as they are: names aren't spelled in ASCII.
func TestB2KeepsSymbols(t *testing.T) {
	got := B2().AlbumPath(Album{Artist: "Ed Sheeran", Title: "÷"})
	if len(got) != 2 || got[1] != "÷" {
		t.Errorf("AlbumPath = %q", got)
	}
}
