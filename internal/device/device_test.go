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
		{"Latin-1 tag", Album{Artist: "Bj\xf6rk", Title: "Homogenic"}, "Björk   Homogenic"},
		{"decomposed tag", Album{Artist: "Bjo\u0308rk", Title: "Homogenic"}, "Björk   Homogenic"},
		{"leading dots", Album{Artist: "...And You Will Know Us", Title: "Source Tags"}, "And You Will Know Us   Source Tags"},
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
		if artist != layout.Clean(a.Artist) || album != layout.Clean(a.Title) {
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
		{"numbered without a number", Track{Title: "T", Numbered: true, Ext: "mp3"}, "T.mp3"},
		{"as the JB7 names it", Track{Title: "What Do I Do Now?", Artist: "Sleeper", Compilation: true, Ext: "WAV"},
			"Sleeper   What Do I Do Now.wav"},
		{"underscore", Track{Title: "track_one", Ext: "mp3"}, "track-one.mp3"},
		{"medley", Track{Title: "Medley: A / B", Ext: "mp3"}, "Medley A B.mp3"},
		{"empty title", Track{Title: "", Ext: "mp3"}, "Unknown Track.mp3"},
		{"dots", Track{Title: "..", Ext: "mp3"}, "Unknown Track.mp3"},
		{"reserved name", Track{Title: "Con.Air", Ext: "mp3"}, "Con-.Air.mp3"},
		{"no extension", Track{Title: "T"}, "T"},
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
	want := []string{"Intro.mp3", "intro (2).mp3", "Intro (3).mp3"}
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
