package fix

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/probe"
	"github.com/moon127/brennan-toolkit/internal/tagwrite"
)

// paths gives the album's tracks paths in its folder, as a scan would.
func paths(a *library.Album) *library.Album {
	for i, t := range a.Tracks {
		t.Path = filepath.Join(a.Dir, fmt.Sprintf("%02d %s", i+1, t.Name))
	}
	return a
}

// proposal is the one proposal for kind k, failing if there isn't one.
func proposal(t *testing.T, lib *library.Library, k Kind) Proposal {
	t.Helper()
	for _, p := range Propose(lib, Check(lib)) {
		if p.Kind == k {
			return p
		}
	}
	t.Fatalf("no proposal for %s", k)
	return Proposal{}
}

// changes is "field: old → new" per change, in order.
func changes(p Proposal) string {
	var out []string
	for _, c := range p.Changes {
		out = append(out, fmt.Sprintf("%s %s: %q→%q", c.Track.Name, c.Field, c.Old, c.New))
	}
	return strings.Join(out, "; ")
}

func TestProposeOneArtistCompilation(t *testing.T) {
	a := paths(alb("/m/Hits", tr(1, "Simon & Garfunkel", "Boxer", compilation), tr(2, "Simon & Garfunkel", "Cecilia", compilation, albumArtist("Various"))))
	other := paths(alb("/m/Bridge", tr(1, "Simon and Garfunkel", "Bridge"), tr(2, "Simon and Garfunkel", "Cecilia"), tr(3, "Simon and Garfunkel", "Keep")))
	p := proposal(t, &library.Library{Albums: []*library.Album{a, other}}, OneArtistCompiled)
	// The library's usual spelling, and only what differs.
	want := `Boxer.flac compilation: "1"→""; Boxer.flac album_artist: ""→"Simon and Garfunkel"; ` +
		`Cecilia.flac compilation: "1"→""; Cecilia.flac album_artist: "Various"→"Simon and Garfunkel"`
	if got := changes(p); got != want {
		t.Errorf("changes\n got %s\nwant %s", got, want)
	}
	if !strings.Contains(p.What, "an album by “Simon and Garfunkel”, not a compilation") || p.Source != FromTags {
		t.Errorf("what %q, source %s", p.What, p.Source)
	}
	if f := p.Fields(); len(f) != 2 || f[0] != tagwrite.AlbumArtist || f[1] != tagwrite.Compilation {
		t.Errorf("fields %v", f)
	}
}

func TestProposeAlbumArtist(t *testing.T) {
	guests := paths(alb("/m/G", tr(1, "Dido", "a"), tr(2, "Dido", "b"), tr(3, "Eminem", "c")))
	if p := proposal(t, &library.Library{Albums: []*library.Album{guests}}, NoAlbumArtist); !strings.Contains(p.What, "“Dido”") ||
		len(p.Changes) != 3 || p.Changes[2].New != "Dido" {
		t.Errorf("guests: %s / %s", p.What, changes(p))
	}
	mixed := paths(alb("/m/M", tr(1, "A", "a"), tr(2, "B", "b"), tr(3, "C", "c")))
	p := proposal(t, &library.Library{Albums: []*library.Album{mixed}}, NoAlbumArtist)
	if !strings.Contains(p.What, "compilation") || len(p.Changes) != 6 {
		t.Errorf("mixed: %s / %s", p.What, changes(p))
	}
}

func TestProposeAgreement(t *testing.T) {
	a := paths(alb("/m/A", tr(1, "X", "a", albumArtist("X")), tr(2, "X", "b", onAlbum("Albm"), albumArtist("X")),
		tr(3, "X", "c", albumArtist("x"))))
	lib := &library.Library{Albums: []*library.Album{a}}
	if p := proposal(t, lib, AlbumTitleDiffers); changes(p) != `b.flac album: "Albm"→"Album"` {
		t.Errorf("title: %s", changes(p))
	}
	if p := proposal(t, lib, AlbumArtistDiffers); changes(p) != `c.flac album_artist: "x"→"X"` {
		t.Errorf("album artist: %s", changes(p))
	}
}

func TestProposeSpelling(t *testing.T) {
	a := paths(alb("/m/A", tr(1, "Beatles", "a"), tr(2, "Beatles", "b"), tr(3, "Beatles", "c")))
	b := paths(alb("/m/B", tr(1, "The Beatles", "a"), tr(2, "The Beatles", "b"), tr(3, "The Beatles", "c"), tr(4, "The Beatles", "d")))
	p := proposal(t, &library.Library{Albums: []*library.Album{a, b}}, ArtistSpelling)
	if p.Album != a || len(p.Changes) != 3 || p.Changes[0].New != "The Beatles" || p.What != "Use each artist's usual spelling: Beatles → The Beatles" {
		t.Errorf("spelling: %s / %s", p.What, changes(p))
	}
}

func TestProposeNumbers(t *testing.T) {
	noTags := func(i *probe.Info) { i.Tags.Track = 0 }
	a := paths(alb("/m/A", numbered(tr(0, "X", "a", noTags), 1), numbered(tr(0, "X", "b", noTags), 2), tr(3, "X", "c")))
	if p := proposal(t, &library.Library{Albums: []*library.Album{a}}, TrackNumbers); changes(p) != `a.flac track: ""→"1"; b.flac track: ""→"2"` || p.Source != FromNames {
		t.Errorf("numbers: %s", changes(p))
	}
	// A file-name number that repeats one in the tags: no proposal.
	b := paths(alb("/m/B", numbered(tr(0, "X", "a", noTags), 1), tr(1, "X", "b"), tr(2, "X", "c")))
	for _, p := range Propose(&library.Library{Albums: []*library.Album{b}}, Check(&library.Library{Albums: []*library.Album{b}})) {
		if p.Kind == TrackNumbers {
			t.Errorf("proposed %s", changes(p))
		}
	}
	// Disc folders without disc tags.
	d1, d2 := tr(1, "X", "a"), tr(1, "X", "b")
	d1.Disc, d2.Disc = 1, 2
	c := paths(alb("/m/C", d1, d2))
	if p := proposal(t, &library.Library{Albums: []*library.Album{c}}, DiscNumbers); changes(p) != `a.flac disc: ""→"1"; b.flac disc: ""→"2"` {
		t.Errorf("discs: %s", changes(p))
	}
}

func TestProposeNamesAndCover(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "folder.jpg"), []byte("jpg"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := alb(dir, tr(1, "X", "a", noCover), tr(2, "X", "", noCover))
	a.Tracks[1].Name = "02 Lost Song.flac"
	a.Tracks[1].Path = filepath.Join(dir, a.Tracks[1].Name)
	lib := &library.Library{Albums: []*library.Album{a}}
	if p := proposal(t, lib, NoCoverArt); p.Cover != filepath.Join(dir, "folder.jpg") || !strings.Contains(p.What, "folder.jpg") {
		t.Errorf("cover %+v", p)
	}
	if p := proposal(t, lib, NoTitles); changes(p) != `02 Lost Song.flac title: ""→"Lost Song"` {
		t.Errorf("titles %s", changes(p))
	}
	// No picture: nothing proposed for the art.
	b := paths(alb(t.TempDir(), tr(1, "X", "a", noCover), tr(2, "X", "b", noCover)))
	for _, p := range Propose(&library.Library{Albums: []*library.Album{b}}, Check(&library.Library{Albums: []*library.Album{b}})) {
		if p.Kind == NoCoverArt {
			t.Error("proposed art with no picture")
		}
	}
}

func TestProposeNoTags(t *testing.T) {
	a := paths(&library.Album{Dir: "/m/Dido   No Angel", Artist: "Dido", Title: "No Angel",
		Tracks: []*library.Track{numbered(tr(0, "", "", untagged), 1), numbered(tr(0, "", "", untagged), 2)}})
	a.Tracks[0].Name, a.Tracks[1].Name = "01 Here With Me.wav", "02 Hunter.wav"
	p := proposal(t, &library.Library{Albums: []*library.Album{a}}, NoTags)
	got := changes(p)
	for _, want := range []string{`01 Here With Me.wav artist: ""→"Dido"`, `album: ""→"No Angel"`, `title: ""→"Here With Me"`, `02 Hunter.wav track: ""→"2"`} {
		if !strings.Contains(got, want) {
			t.Errorf("no tags: %s lacks %s", got, want)
		}
	}
	// A compilation: track artists from the names, "Various Artists" for the album.
	c := paths(&library.Album{Dir: "/m/Various   Hits", Artist: "Various", Title: "Hits", Compilation: true,
		Tracks: []*library.Track{tr(0, "", "", untagged), tr(0, "", "", untagged)}})
	c.Tracks[0].Name, c.Tracks[1].Name = "Dido   Hunter.wav", "Moby   Porcelain.wav"
	c.Tracks[1].Disc = 1
	p = proposal(t, &library.Library{Albums: []*library.Album{c}}, NoTags)
	for _, want := range []string{`Dido   Hunter.wav artist: ""→"Dido"`, `compilation: ""→"1"`, `album_artist: ""→"Various Artists"`, `disc: ""→"1"`} {
		if !strings.Contains(changes(p), want) {
			t.Errorf("compilation: %s lacks %s", changes(p), want)
		}
	}
}

func TestAccepted(t *testing.T) {
	a := paths(alb("/m/Hits", tr(1, "Beatles", "a", compilation), tr(2, "Beatles", "b", compilation)))
	b := paths(alb("/m/B", tr(1, "The Beatles", "a"), tr(2, "The Beatles", "b"), tr(3, "The Beatles", "c")))
	lib := &library.Library{Albums: []*library.Album{a, b}}
	props := Propose(lib, Check(lib))
	all := Accepted(props, nil)
	if len(all) != 2 || all[0].Album != "/m/Hits" {
		t.Fatalf("files %+v", all)
	}
	// Two proposals on one track: both apply; the spelling proposal's album
	// artist wins over the compilation fix's, as it comes later.
	got := map[tagwrite.Field]string{}
	for _, c := range all[0].Edit.Changes {
		got[c.Field] = c.Value
	}
	if got[tagwrite.Compilation] != "" || got[tagwrite.Artist] != "The Beatles" || got[tagwrite.AlbumArtist] != "The Beatles" || len(got) != 3 {
		t.Errorf("changes %v", got)
	}
	// What each field was when proposed, to find tags changed since.
	if w := all[0].Was; w[tagwrite.Compilation] != "1" || w[tagwrite.Artist] != "Beatles" || len(w) != 3 {
		t.Errorf("was %v", w)
	}
	// Only some fields.
	only := Accepted(props, func(p Proposal, f tagwrite.Field) bool { return f == tagwrite.Compilation })
	if len(only) != 2 || len(only[0].Edit.Changes) != 1 {
		t.Errorf("only compilation %+v", only)
	}
	// Cover art goes to every track, and can be left out.
	dir := t.TempDir()
	c := paths(alb(dir, tr(1, "X", "a", noCover), tr(2, "X", "b", noCover)))
	p := Proposal{Album: c, Cover: filepath.Join(dir, "f.jpg")}
	if fc := Accepted([]Proposal{p}, nil); len(fc) != 2 || fc[1].Edit.Cover != p.Cover {
		t.Errorf("cover %+v", fc)
	}
	if fc := Accepted([]Proposal{p}, func(Proposal, tagwrite.Field) bool { return false }); len(fc) != 0 {
		t.Errorf("cover left out %+v", fc)
	}
}

func TestSourceLabel(t *testing.T) {
	for _, s := range []Source{FromTags, FromNames, FromMusicBrainz, FromDiscogs, "x"} {
		if s.Label() == "" {
			t.Errorf("%s has no label", s)
		}
	}
	if mostCommon(nil, func(*library.Track) string { return "" }) != "" {
		t.Error("mostCommon of nothing")
	}
}

func TestOverridden(t *testing.T) {
	a := paths(alb("/m/A", tr(1, "x", "One"), tr(2, "x", "Two")))
	t1, t2 := a.Tracks[0], a.Tracks[1]
	props := []Proposal{
		{Album: a, Changes: []TrackChange{{Track: t1, Field: tagwrite.AlbumArtist, New: "X"}, {Track: t2, Field: tagwrite.AlbumArtist, New: "X"}}},
		{Album: a, Changes: []TrackChange{{Track: t1, Field: tagwrite.AlbumArtist, New: "Y"}, {Track: t2, Field: tagwrite.AlbumArtist, New: "X"}}},
	}
	if n := Overridden(props); n != 1 {
		t.Errorf("%d", n)
	}
	if n := Overridden(props[:1]); n != 0 {
		t.Errorf("%d", n)
	}
}

func TestLimitAndCovers(t *testing.T) {
	a := paths(alb("/m/A", tr(1, "x", "One"), tr(2, "x", "Two")))
	t1 := a.Tracks[0]
	looked := Proposal{Album: a, Kind: LookedUp, Cover: "/c/mb.jpg", Changes: []TrackChange{
		{Track: t1, Field: tagwrite.Year, New: "2003"}, {Track: t1, Field: tagwrite.Title, New: "T"}}}
	own := Proposal{Album: a, Kind: NoCoverArt, Cover: "/m/A/cover.jpg"}
	got := Limit([]Proposal{looked, own}, []Kind{NoYear})
	if len(got) != 2 || len(got[0].Changes) != 1 || got[0].Changes[0].Field != tagwrite.Year || got[0].Cover != "" || len(looked.Changes) != 2 {
		t.Errorf("%+v", got)
	}
	if got := Limit([]Proposal{looked}, []Kind{AlbumTitleDiffers}); len(got) != 0 {
		t.Errorf("%+v", got)
	}
	if got := Limit([]Proposal{looked}, []Kind{NoCoverArt}); len(got) != 1 || got[0].Cover == "" || len(got[0].Changes) != 0 {
		t.Errorf("%+v", got)
	}
	if got := Limit([]Proposal{looked}, nil); len(got[0].Changes) != 2 {
		t.Errorf("%+v", got)
	}
	// The album's own picture wins, and two covers chosen is said.
	if n := Overridden([]Proposal{own, looked}); n != 2 {
		t.Errorf("overridden %d", n)
	}
	got = PreferOwnCovers([]Proposal{own, looked, {Album: a, Kind: LookedUp, Cover: "/c/mb.jpg"}})
	if len(got) != 2 || got[1].Cover != "" || got[0].Cover != own.Cover {
		t.Errorf("%+v", got)
	}
}
