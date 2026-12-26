package layout

import (
	"strings"
	"testing"
)

func TestClean(t *testing.T) {
	tests := []struct{ in, want string }{
		{"White Flag", "White Flag"},
		{"What Do I Do Now?", "What Do I Do Now"}, // as the JB7 names it
		{`a"b*c:d<e>f?g\h|i`, "abcdefghi"},
		// Dropped characters mustn't leave runs of spaces that fake a separator.
		{"AC / DC", "AC DC"},
		{"Medley: A / B", "Medley A B"},
		{"Simon  &   Garfunkel", "Simon & Garfunkel"},
		{"  padded\t\n", "padded"},
		{"tab\there", "tab here"},
		{"nul\x00ctl\x7f\u0092", "nulctl"},       // C0, DEL and C1 controls
		{"\ufeffDido\u200b\u200e\u202e", "Dido"}, // BOM, zero-width, direction marks
		{"Bj\xf6rk", "Björk"},                    // ID3v1 Latin-1 / Windows-1252
		{"Björk\xff", "Björkÿ"},                  // only the bad byte is reread
		{"A\x81\x8d\x8f\x90\x9dB", "AB"},         // bytes Windows-1252 leaves undefined
		{"👨\u200d👩\u200d👧", "👨\u200d👩\u200d👧"},   // a joined emoji family stays joined
		{"می\u200cخواهم", "می\u200cخواهم"},       // Persian spelling needs its ZWNJ
		{"🏴\U000e0067\U000e0062\U000e0065\U000e006e\U000e0067\U000e007f", "🏴\U000e0067\U000e0062\U000e0065\U000e006e\U000e0067\U000e007f"}, // England's flag
		{"\x93Quoted\x94", "\u201cQuoted\u201d"}, // Windows-1252 curly quotes
		{"Bjo\u0308rk", "Björk"},                 // NFD becomes NFC
		{"bad\uFFFDchar", "badchar"},
		{"???", ""},
		{"", ""},
		{"日本 🎵", "日本 🎵"},
	}
	for _, tt := range tests {
		if got := Clean(tt.in); got != tt.want {
			t.Errorf("Clean(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestFit(t *testing.T) {
	if got := Fit("short", 10); got != "short" {
		t.Errorf("Fit short = %q", got)
	}
	if got := Fit("abc def", 4); got != "abc" {
		t.Errorf("Fit trims the space at the cut: %q", got)
	}
	if got := Fit("ab. cd", 4); got != "ab" {
		t.Errorf("Fit trims dots and spaces at the cut: %q", got)
	}
	// Characters outside the BMP take two units and aren't split.
	if got := Fit("🎵🎵🎵", 5); got != "🎵🎵" {
		t.Errorf("Fit split a character: %q", got)
	}
}

func TestFinish(t *testing.T) {
	tests := []struct{ name, ext, want string }{
		{"White Flag", "mp3", "White Flag.mp3"},
		{"Dido   Life For Rent", "", "Dido   Life For Rent"}, // inner runs of spaces kept
		{"..", "mp3", "Unknown.mp3"},
		{"...And You Will Know Us", "", "And You Will Know Us"}, // no hidden dot names
		{"._foo", "", "_foo"},                                   // never AppleDouble-looking
		{"trailing. . ", "", "trailing"},
		{"", "", "Unknown"},
		{"CON", "", "CON-"},
		{"con", "mp3", "con-.mp3"},
		{"Con.Air", "mp3", "Con-.Air.mp3"}, // Windows reads NUL.tar.gz as NUL
		{"Nul .x", "wav", "Nul-.x.wav"},
		{"LPT¹", "", "LPT¹-"},
		{"CONSOLE", "mp3", "CONSOLE.mp3"},
	}
	for _, tt := range tests {
		if got := Finish(tt.name, tt.ext); got != tt.want {
			t.Errorf("Finish(%q, %q) = %q, want %q", tt.name, tt.ext, got, tt.want)
		}
	}
	long := Finish(strings.Repeat("a", 300), "flac")
	if Units(long) != MaxNameUnits || !strings.HasSuffix(long, ".flac") {
		t.Errorf("long name: %d units, %q...", Units(long), long[len(long)-8:])
	}
	if got := Finish(strings.Repeat("a", 300), ""); Units(got) != MaxNameUnits {
		t.Errorf("long folder name: %d units", Units(got))
	}
}

func TestTakenClaim(t *testing.T) {
	taken := make(Taken)
	got := []string{
		taken.Claim("Intro", "mp3"),
		taken.Claim("intro", "mp3"), // FAT32 ignores case
		taken.Claim("INTRO", "mp3"),
		taken.Claim("Intro", "wav"), // a different extension is a different name
		taken.Claim("Björk", ""),
		taken.Claim("Bjo\u0308rk", ""), // the same name, decomposed
	}
	want := []string{"Intro.mp3", "intro (2).mp3", "INTRO (3).mp3", "Intro.wav", "Björk", "Bjo\u0308rk (2)"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("claim %d = %q, want %q", i, got[i], want[i])
		}
	}

	// Claim finishes the name: never a hidden dot name.
	if got := make(Taken).Claim("..", "mp3"); got != "Unknown.mp3" {
		t.Errorf("Claim(..) = %q", got)
	}

	// ClaimFile keeps the extension after the mark; ClaimDir treats dots as text.
	taken = make(Taken)
	if a, b := taken.ClaimFile("Intro.mp3"), taken.ClaimFile("Intro.mp3"); a != "Intro.mp3" || b != "Intro (2).mp3" {
		t.Errorf("ClaimFile = %q, %q", a, b)
	}
	if got := taken.ClaimFile("noext"); got != "noext" {
		t.Errorf("ClaimFile without an extension = %q", got)
	}
	if a, b := taken.ClaimDir("Vol. 2"), taken.ClaimDir("Vol. 2"); a != "Vol. 2" || b != "Vol. 2 (2)" {
		t.Errorf("ClaimDir = %q, %q", a, b)
	}

	// What's already in the folder counts.
	taken = make(Taken)
	taken.Add("Dido   No Angel")
	if got := taken.Claim("DIDO   NO ANGEL", ""); got != "DIDO   NO ANGEL (2)" {
		t.Errorf("claim after Add = %q", got)
	}

	// The number fits within the limit even for a name already at it.
	taken = make(Taken)
	long := strings.Repeat("x", MaxNameUnits-4)
	first := taken.Claim(long, "mp3")
	second := taken.Claim(long, "mp3")
	if first == second || Units(second) > MaxNameUnits || !strings.HasSuffix(second, " (2).mp3") {
		t.Errorf("long clash: %q (%d units)", second[len(second)-10:], Units(second))
	}
}

// Cases ported from itunes-to-jb7's tests.
func TestHasTrackNumber(t *testing.T) {
	tests := map[string]bool{
		"01 Track.mp3": true, "01.Track.mp3": true, "01-Track.mp3": true,
		"01_Track.mp3": true, "01)Track.mp3": true, "12 Track.mp3": true,
		"101 Track.mp3": true, "001 Track.mp3": true, "1-01 Track.mp3": true,
		"12-01 Track.mp3": true, "01 Song.flac": true,
		"Track.mp3": false, "01Track.mp3": false, "A01 Track.mp3": false,
		"01.mp3": false, ".mp3": false, "12345.m4a": false, "": false,
	}
	for in, want := range tests {
		if got := HasTrackNumber(in); got != want {
			t.Errorf("HasTrackNumber(%q) = %v, want %v", in, got, want)
		}
	}
}

// Cases ported from vinylstudio-to-jb7's tests.
func TestStripTrackNumber(t *testing.T) {
	tests := map[string]string{
		"01 White Flag.mp3": "White Flag.mp3", "10 Stoned.mp3": "Stoned.mp3",
		"White Flag.mp3": "White Flag.mp3", "123 Song.mp3": "Song.mp3",
		"001 Track.mp3": "Track.mp3", "1979.mp3": "1979.mp3",
	}
	for in, want := range tests {
		if got := StripTrackNumber(in); got != want {
			t.Errorf("StripTrackNumber(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseDiscPrefix(t *testing.T) {
	tests := []struct {
		in      string
		disc    int
		rest    string
		hasDisc bool
	}{
		{"1-01 Intro.m4a", 1, "01 Intro.m4a", true},
		{"2-13 Outro.m4a", 2, "13 Outro.m4a", true},
		{"12-01 Track.mp3", 12, "01 Track.mp3", true},
		{"2-123 Song.mp3", 2, "123 Song.mp3", true},
		{"1_01 Song.mp3", 0, "1_01 Song.mp3", false},
		{"01 Intro.m4a", 0, "01 Intro.m4a", false},
		{"01-Intro.m4a", 0, "01-Intro.m4a", false},
		{"0-01 Zero.m4a", 0, "0-01 Zero.m4a", false},
		{"99999999999999999999-01 x.mp3", 0, "99999999999999999999-01 x.mp3", false},
	}
	for _, tt := range tests {
		disc, rest, ok := ParseDiscPrefix(tt.in)
		if disc != tt.disc || rest != tt.rest || ok != tt.hasDisc {
			t.Errorf("ParseDiscPrefix(%q) = %d, %q, %v; want %d, %q, %v",
				tt.in, disc, rest, ok, tt.disc, tt.rest, tt.hasDisc)
		}
	}
}

// Cases ported from vinylstudio-to-jb7's tests.
func TestParseAlbumDir(t *testing.T) {
	tests := []struct{ in, artist, album string }{
		{"Dido   Life For Rent", "Dido", "Life For Rent"},
		{"Dido  Life For Rent", "Dido", "Life For Rent"},
		{"AlbumOnly", "AlbumOnly", "AlbumOnly"},
		{"  Dido   Life For Rent  ", "Dido", "Life For Rent"},
		{"Pink Floyd   Dark Side", "Pink Floyd", "Dark Side"},
		{"Dido   Life For Rent [CD]", "Dido", "Life For Rent"},
		{"Dido   Life For Rent [DL]", "Dido", "Life For Rent"},
		{"Dido   Life For Rent [WEB-FLAC]", "Dido", "Life For Rent"},
		{"Pink Floyd   Dark Side [LP]", "Pink Floyd", "Dark Side"},
		{"Artist   Album [CD] [Deluxe]", "Artist", "Album"},
		{"Dido   Life For Rent  [CD]", "Dido", "Life For Rent"},
		{"AlbumOnly [CD]", "AlbumOnly [CD]", "AlbumOnly [CD]"},
		{"Various   Ladykillers - 23 Tracks To Die For", "Various", "Ladykillers - 23 Tracks To Die For"},
	}
	for _, tt := range tests {
		artist, album := ParseAlbumDir(tt.in)
		if artist != tt.artist || album != tt.album {
			t.Errorf("ParseAlbumDir(%q) = %q, %q; want %q, %q", tt.in, artist, album, tt.artist, tt.album)
		}
	}
}

func TestShortNameOnly(t *testing.T) {
	for name, want := range map[string]bool{
		// Seen without an LFN on a FAT32 image written by macOS.
		"intro.mp3": true, "1979.mp3": true, "ABBA.mp3": true, "id": true,
		// Seen with an LFN.
		"Hunter.mp3": false, "Here With Me.mp3": false,
		// The rules.
		"INTRO.MP3": true, "abcdefgh.wav": true, "abcdefghi.wav": false, "a.wave": false,
		"a.b.mp3": false, "a+b.mp3": false, "a[1].mp3": false, "x.": false, ".mp3": false,
		"Ab.mp3": false, "ab.Mp3": false, "café.mp3": true, "Café.mp3": false, "07 a.mp3": false,
		"a~1.mp3": true, "": false,
	} {
		if got := ShortNameOnly(name); got != want {
			t.Errorf("ShortNameOnly(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestASCII(t *testing.T) {
	for in, want := range map[string]string{
		"Björk": "Bjork", "Motörhead": "Motorhead", "Sigur Rós": "Sigur Ros", "Beyoncé": "Beyonce",
		"Straße": "Strasse", "Røyksopp": "Royksopp", "Œuvre": "OEuvre", "Łódź": "Lodz",
		"Don’t Stop — “Now”…": `Don't Stop - "Now"...`, "ﬁne": "fine", "Ｗide": "Wide", "x²": "x2", "Live ½": "Live 1/2", "÷×": "/x",
		"日本 Mix": "?? Mix", "plain": "plain", "": "",
	} {
		if got := ASCII(in, "?"); got != want {
			t.Errorf("ASCII(%q) = %q, want %q", in, got, want)
		}
	}
	if got := ASCII("日本 Mix", ""); got != " Mix" {
		t.Errorf("ASCII with no stand-in = %q", got)
	}
}

// A Nested player's "Artist/Album" is claimed in its album part only.
func TestClaimPath(t *testing.T) {
	taken := make(Taken)
	long := strings.Repeat("a", 250)
	if got := taken.ClaimDir("Dido/No Angel"); got != "Dido/No Angel" {
		t.Errorf("%q", got)
	}
	if got := taken.ClaimDir("dido/no angel"); got != "dido/no angel (2)" {
		t.Errorf("%q", got)
	}
	if got := taken.ClaimDir("Cher/No Angel"); got != "Cher/No Angel" {
		t.Errorf("another artist: %q", got)
	}
	if got := taken.ClaimDir(long + "/" + long); got != long+"/"+long {
		t.Errorf("each part is a name of its own: %q", got)
	}
	if got := taken.ClaimDir("Dido/.."); got != "Dido/Unknown" && !strings.HasPrefix(got, "Dido/") {
		t.Errorf("%q", got)
	}
}

func TestParsePosition(t *testing.T) {
	for in, want := range map[string]Position{
		"A1": {1, 0, 1, 0}, "B12": {2, 0, 12, 0}, "AA1": {1, 1, 1, 0}, "C3": {3, 0, 3, 0}, "B6.1": {2, 0, 6, 1},
		"B6-1": {2, 0, 6, 1}, "A1a": {1, 0, 1, 1}, "A1b": {1, 0, 1, 2}, "B4-a": {2, 0, 4, 1}, "B4.a": {2, 0, 4, 1},
		"A": {1, 0, 0, 0}, "D2": {4, 0, 2, 0}, "L1": {12, 0, 1, 0}, "M1": {13, 0, 1, 0},
	} {
		if got, ok := ParsePosition(in); !ok || got != want {
			t.Errorf("ParsePosition(%q) = %v %v, want %v", in, got, ok, want)
		}
	}
	if got, ok := ParsePosition(" D2 "); !ok || got != (Position{4, 0, 2, 0}) { // a tag's spaces
		t.Errorf("spaces: %v %v", got, ok)
	}
	for _, in := range []string{"", "1", "3/7", "a1", "AB1", "A1 x", "CD1", "DVD1", "A123", "AAA1", "Side A", "1A", "B/2", "A1-1999"} {
		if got, ok := ParsePosition(in); ok {
			t.Errorf("ParsePosition(%q) = %v, want none", in, got)
		}
	}
}

func TestNamePosition(t *testing.T) {
	for in, want := range map[string]struct {
		p     Position
		title string
	}{
		"A1-Here With Me": {Position{1, 0, 1, 0}, "Here With Me"}, "A1 - Here With Me": {Position{1, 0, 1, 0}, "Here With Me"},
		"B2. Hunter": {Position{2, 0, 2, 0}, "Hunter"}, "C10-Last": {Position{3, 0, 10, 0}, "Last"},
		"B6.1-Part One": {Position{2, 0, 6, 1}, "Part One"}, "A1-A Song": {Position{1, 0, 1, 0}, "A Song"},
		"A1-1999": {Position{1, 0, 1, 0}, "1999"}, "AA1-Flip": {Position{1, 1, 1, 0}, "Flip"},
		"B6-1-Part": {Position{2, 0, 6, 0}, "1-Part"}, // a hyphenated part only from tags
	} {
		if p, title, ok := NamePosition(in); !ok || p != want.p || title != want.title {
			t.Errorf("NamePosition(%q) = %v %q %v", in, p, title, ok)
		}
	}
	for _, in := range []string{"A Song", "01 Hunter", "A1", "A1-", "Abba - Waterloo", "A1title", "Hunter", "CD1 Track",
		"B2 Hunter", "A1   Caught In The Middle", "B52s   Love Shack", "A1a-Intro", "M1-Box"} {
		if p, title, ok := NamePosition(in); ok || title != in {
			t.Errorf("NamePosition(%q) = %v %q %v, want none", in, p, title, ok)
		}
	}
	if !(Position{1, 0, 2, 0}).Less(Position{2, 0, 1, 0}) || !(Position{1, 0, 1, 0}).Less(Position{1, 0, 2, 0}) ||
		!(Position{2, 0, 6, 1}).Less(Position{2, 0, 6, 2}) || (Position{2, 0, 1, 0}).Less(Position{1, 0, 9, 0}) ||
		!(Position{1, 0, 9, 0}).Less(Position{1, 1, 1, 0}) {
		t.Error("Less")
	}
}
