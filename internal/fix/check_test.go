package fix

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/probe"
	"github.com/moon127/brennan-toolkit/internal/tagwrite"
)

// tr is a track with these tags and a picture; tweak it with the options.
func tr(n int, artist, title string, opts ...func(*probe.Info)) *library.Track {
	info := probe.Info{HasCover: true, Tags: probe.Tags{
		Track: n, Artist: artist, Title: title, Album: "Album", Year: 2001,
	}}
	for _, o := range opts {
		o(&info)
	}
	return &library.Track{Name: title + ".flac", Info: info}
}

func albumArtist(s string) func(*probe.Info) { return func(i *probe.Info) { i.Tags.AlbumArtist = s } }
func compilation(i *probe.Info)              { i.Tags.Compilation = true }
func disc(d, total int) func(*probe.Info) {
	return func(i *probe.Info) { i.Tags.Disc, i.Tags.DiscTotal = d, total }
}
func noCover(i *probe.Info)              { i.HasCover = false }
func noYear(i *probe.Info)               { i.Tags.Year = 0 }
func untitled(i *probe.Info)             { i.Tags.Title = "" }
func onAlbum(s string) func(*probe.Info) { return func(i *probe.Info) { i.Tags.Album = s } }
func untagged(i *probe.Info)             { i.Tags = probe.Tags{} }

// numbered gives a track the number its file name starts with.
func numbered(t *library.Track, n int) *library.Track { t.Number = n; return t }

// alb is an album, a compilation when most tracks are tagged so, as the
// scan decides.
func alb(dir string, tracks ...*library.Track) *library.Album {
	return &library.Album{Dir: dir, Artist: "A", Title: "Album", Tracks: tracks, Compilation: compilationTagged(tracks)}
}

// kinds is each problem as "dir: kind".
func kinds(ps []Problem) []string {
	var out []string
	for _, p := range ps {
		out = append(out, filepath.Base(p.Album.Dir)+": "+string(p.Kind))
	}
	return out
}

func why(t *testing.T, ps []Problem, k Kind) string {
	t.Helper()
	for _, p := range ps {
		if p.Kind == k {
			return p.Why
		}
	}
	t.Fatalf("no %s in %q", k, kinds(ps))
	return ""
}

func TestCheckCleanAlbum(t *testing.T) {
	lib := &library.Library{Albums: []*library.Album{alb(t.TempDir(),
		tr(1, "Dido", "Here With Me"), tr(2, "Dido", "Hunter"), tr(3, "Dido", "Don't Think of Me"))}}
	if ps := Check(lib); len(ps) != 0 {
		t.Errorf("a well-tagged album has problems: %q", kinds(ps))
	}
}

func TestCheckFindsEachKind(t *testing.T) {
	dir := t.TempDir()
	d := func(name string) string { return filepath.Join(dir, name) }
	lib := &library.Library{Albums: []*library.Album{
		alb(d("untagged"), tr(1, "", "a", untagged), tr(2, "", "b", untagged)),
		alb(d("onecomp"), tr(1, "Dido", "a", compilation), tr(2, "Dido", "b", compilation)),
		alb(d("realcomp"), tr(1, "Dido", "a", compilation), tr(2, "Moby", "b", compilation)),
		alb(d("noaa"), tr(1, "Dido", "a"), tr(2, "Moby", "b")),
		alb(d("withaa"), tr(1, "Dido", "a", albumArtist("Dido")), tr(2, "Moby", "b", albumArtist("Dido"))),
		alb(d("titles"), tr(1, "Moby", "a"), tr(2, "Moby", "b", onAlbum("Albm"))),
		alb(d("aas"), tr(1, "Moby", "a", albumArtist("Moby")), tr(2, "Moby", "b", albumArtist("Moby & Co"))),
		alb(d("numbers"), tr(1, "Moby", "a"), tr(1, "Moby", "b"), tr(4, "Moby", "c"), tr(0, "Moby", "d")),
		alb(d("discs"), tr(1, "Moby", "a", disc(1, 2)), tr(1, "Moby", "b")),
		alb(d("noyear"), tr(1, "Moby", "a", noYear), tr(2, "Moby", "b", noYear)),
		alb(d("noart"), tr(1, "Moby", "a", noCover), tr(2, "Moby", "b", noCover)),
		alb(d("notitles"), tr(1, "Moby", "", untitled), tr(2, "Moby", "", untitled)),
	}}
	want := []string{
		"untagged: no-tags",
		"onecomp: one-artist-compilation",
		"noaa: no-album-artist",
		"titles: album-title-differs",
		"aas: album-artist-differs",
		"numbers: track-numbers",
		"discs: disc-numbers",
		"noyear: no-year",
		"noart: no-cover-art",
		"notitles: no-titles",
	}
	if got := kinds(Check(lib)); !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestCheckWhy(t *testing.T) {
	ps := Check(&library.Library{Albums: []*library.Album{
		alb(t.TempDir(), tr(1, "Dido", "a", compilation), tr(2, "Dido", "b", compilation))}})
	if w := why(t, ps, OneArtistCompiled); !strings.Contains(w, "every track is by Dido") || !strings.Contains(w, library.CompilationArtist) {
		t.Error(w)
	}
	ps = Check(&library.Library{Albums: []*library.Album{
		alb(t.TempDir(), tr(1, "Dido", "a"), tr(2, "Moby", "b"), tr(3, "Air", "c"))}})
	if w := why(t, ps, NoAlbumArtist); !strings.Contains(w, `"Dido", "Moby" and "Air"`) {
		t.Error(w)
	}
}

func TestTrackNumbers(t *testing.T) {
	for _, c := range []struct {
		name   string
		tracks []*library.Track
		want   string
	}{
		{"fine", []*library.Track{tr(1, "M", "a"), tr(2, "M", "b")}, ""},
		{"one loose track", []*library.Track{tr(0, "M", "a")}, ""},
		{"none", []*library.Track{tr(0, "M", "a"), tr(0, "M", "b")}, "none of its tracks has a track number, so the play order is a guess"},
		{"numbered names", []*library.Track{numbered(tr(0, "M", "a"), 1), numbered(tr(0, "M", "b"), 2)}, "the play order comes from the numbers in the file names"},
		{"some missing", []*library.Track{tr(1, "M", "a"), tr(0, "M", "b"), tr(0, "M", "c")}, "2 tracks of 3 have no track number"},
		{"one missing", []*library.Track{tr(1, "M", "a"), tr(0, "M", "b")}, "1 track of 2 has no track number"},
		{"repeat", []*library.Track{tr(1, "M", "a"), tr(1, "M", "b")}, "track 1 is used more than once (disc numbers may be missing)"},
		{"gaps", []*library.Track{tr(1, "M", "a"), tr(2, "M", "b"), tr(4, "M", "c"), tr(6, "M", "d")}, "no tracks 3 or 5"},
		{"partial album", []*library.Track{tr(9, "M", "a")}, ""},
		{"as many missing as there", []*library.Track{tr(1, "M", "a"), tr(4, "M", "b")}, ""},
		{"per disc", []*library.Track{tr(1, "M", "a", disc(1, 2)), tr(2, "M", "b", disc(1, 2)), tr(1, "M", "c", disc(2, 2)), tr(3, "M", "d", disc(2, 2)), tr(4, "M", "e", disc(2, 2))}, "no track 2 on disc 2"},
		{"repeat on a disc", []*library.Track{tr(1, "M", "a", disc(1, 2)), tr(1, "M", "b", disc(1, 2)), tr(1, "M", "c", disc(2, 2))}, "track 1 is used more than once on disc 1"},
	} {
		got := trackNumbers(c.tracks)
		if c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	if got := trackNumbers([]*library.Track{tr(1, "M", "a"), tr(1, "M", "b"), tr(2, "M", "c"), tr(2, "M", "d")}); !strings.Contains(got, "tracks 1 and 2 are each used more than once") {
		t.Error(got)
	}
}

func TestDiscNumbers(t *testing.T) {
	if got := discNumbers([]*library.Track{tr(1, "M", "a", disc(1, 2)), tr(2, "M", "b", disc(1, 3))}); !strings.Contains(got, "number of discs as 2 and 3") {
		t.Error(got)
	}
	if got := discNumbers([]*library.Track{tr(1, "M", "a", disc(1, 1)), tr(2, "M", "b"), tr(3, "M", "c")}); got != "1 track of 3 has a disc number and the rest don't" {
		t.Error(got)
	}
	if got := discNumbers([]*library.Track{tr(1, "M", "a", disc(1, 2)), tr(1, "M", "b", disc(2, 2))}); got != "" {
		t.Error(got)
	}
}

func TestSomeTitlesMissing(t *testing.T) {
	ps := Check(&library.Library{Albums: []*library.Album{
		alb(t.TempDir(), tr(1, "M", "a"), tr(2, "M", "", untitled))}})
	if w := why(t, ps, NoTitles); w != "1 track of 2 has no title tag, so its title comes from its file name" {
		t.Error(w)
	}
	ps = Check(&library.Library{Albums: []*library.Album{
		alb(t.TempDir(), tr(1, "M", "a"), tr(2, "M", "", untitled), tr(3, "M", "", untitled))}})
	if w := why(t, ps, NoTitles); w != "2 tracks of 3 have no title tag, so their titles come from the file names" {
		t.Error(w)
	}
}

func TestCoverArtInTheFolder(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{".hidden.jpg", "notes.txt", "cover.JPG"} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "art.png"), 0o755); err != nil {
		t.Fatal(err)
	}
	ps := Check(&library.Library{Albums: []*library.Album{alb(dir, tr(1, "M", "a", noCover))}})
	if w := why(t, ps, NoCoverArt); !strings.Contains(w, "the folder has cover.JPG") {
		t.Error(w)
	}
	if folderImage(filepath.Join(dir, "missing")) != "" {
		t.Error("a missing folder has a picture")
	}
	// The usual cover names come first; else the first picture.
	other := t.TempDir()
	for _, n := range []string{"back.jpg", "Front.png", "scan.jpg", "CD.jpg"} {
		if err := os.WriteFile(filepath.Join(other, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := folderImage(other); got != "Front.png" {
		t.Errorf("chose %s", got)
	}
	_ = os.Remove(filepath.Join(other, "Front.png"))
	if got := folderImage(other); got != "scan.jpg" {
		t.Errorf("chose %s", got)
	}
	// Never the back or the disc; never one too big to copy into each track.
	_ = os.Remove(filepath.Join(other, "scan.jpg"))
	if got := folderImage(other); got != "" {
		t.Errorf("chose %s", got)
	}
	if err := os.WriteFile(filepath.Join(other, "cover.jpg"), make([]byte, maxFolderImage+1), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := folderImage(other); got != "" {
		t.Errorf("chose %s", got)
	}
}

func TestUnreadableTracksAreLeftOut(t *testing.T) {
	bad := tr(0, "", "", untagged)
	bad.Err = errors.New("damaged")
	ps := Check(&library.Library{Albums: []*library.Album{
		alb(t.TempDir(), bad),
		alb(t.TempDir(), tr(1, "M", "a"), bad),
	}})
	if len(ps) != 0 {
		t.Errorf("unreadable tracks were checked: %q", kinds(ps))
	}
}

func TestArtistSpelling(t *testing.T) {
	dir := t.TempDir()
	d := func(name string) string { return filepath.Join(dir, name) }
	lib := &library.Library{Albums: []*library.Album{
		alb(d("a"), tr(1, "The Beatles", "a"), tr(2, "The Beatles", "b")),
		alb(d("b"), tr(1, "Beatles", "a"), tr(2, "Beatles", "b")),
		alb(d("c"), tr(1, "beatles", "a", albumArtist("The Beatles"))),
		alb(d("d"), tr(1, "Simon & Garfunkel", "a")),
		alb(d("e"), tr(1, "Simon and Garfunkel", "a")),
		alb(d("f"), tr(1, "Beyonce", "a")),
		alb(d("g"), tr(1, "Beyoncé", "a")),
	}}
	ps := Check(lib)
	// c: its album artist and track artist spell it two ways.
	want := []string{"b: artist-spelling", "c: artist-spelling", "e: artist-spelling", "f: artist-spelling"}
	if got := kinds(ps); !slices.Equal(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	if ps[0].Why != `"Beatles" here; "The Beatles" on 3 tracks elsewhere` {
		t.Error(ps[0].Why)
	}
	// A tie goes to the more careful spelling: capitals, then accents.
	if ps[1].Why != `its tracks spell an artist as "beatles" and "The Beatles"` {
		t.Error(ps[1].Why)
	}
	if !strings.Contains(ps[2].Why, `"Simon & Garfunkel" on 1 track`) || !strings.Contains(ps[3].Why, `"Beyoncé"`) {
		t.Error(ps[2].Why, ps[3].Why)
	}
}

func TestCompilationRules(t *testing.T) {
	lib := func(as ...*library.Album) *library.Library { return &library.Library{Albums: as} }
	// One track, or a compilation tag on only some tracks: not reported.
	if ps := Check(lib(alb(t.TempDir(), tr(1, "Dido", "a", compilation)))); len(ps) != 0 {
		t.Errorf("one track: %q", kinds(ps))
	}
	if ps := Check(lib(alb(t.TempDir(), tr(1, "Dido", "a", compilation), tr(2, "Dido", "b"), tr(3, "Dido", "c")))); len(ps) != 0 {
		t.Errorf("tagged on 1 of 3: %q", kinds(ps))
	}
	// Filed under Various by its folder or album artist name.
	a := alb(t.TempDir(), tr(1, "Dido", "a", albumArtist("Various Artists")), tr(2, "Dido", "b", albumArtist("Various Artists")))
	a.Compilation = true
	if w := why(t, Check(lib(a)), OneArtistCompiled); !strings.Contains(w, `its folder or album artist says "Various"`) {
		t.Error(w)
	}
	// Tracks all by "Various": a compilation, not one artist's.
	a = alb(t.TempDir(), tr(1, "Various", "a"), tr(2, "Various", "b"))
	a.Compilation = true
	if ps := Check(lib(a)); len(ps) != 0 {
		t.Errorf("tracks by Various: %q", kinds(ps))
	}
	// ...and with several artists, it's a real compilation: no album artist is needed.
	a = alb(t.TempDir(), tr(1, "Dido", "a"), tr(2, "Moby", "b"))
	a.Compilation = true
	if ps := Check(lib(a)); len(ps) != 0 {
		t.Errorf("a compilation by its folder: %q", kinds(ps))
	}
}

func TestSpellingTieGoesToCapitals(t *testing.T) {
	ps := Check(&library.Library{Albums: []*library.Album{
		alb(filepath.Join(t.TempDir(), "x"), tr(1, "beatles", "a")),
		alb(filepath.Join(t.TempDir(), "y"), tr(1, "Beatles", "a")),
	}})
	if len(ps) != 1 || filepath.Base(ps[0].Album.Dir) != "x" || !strings.Contains(ps[0].Why, `"Beatles" on 1 track`) {
		t.Errorf("%q %v", kinds(ps), ps)
	}
}

// One artist spelt two ways within an album is a spelling problem, not
// several artists, and doesn't stop a one-artist compilation being found.
func TestSpeltTwoWaysInOneAlbum(t *testing.T) {
	ps := Check(&library.Library{Albums: []*library.Album{
		alb(t.TempDir(), tr(1, "Lonnie Donegan", "a"), tr(2, "lonnie donegan", "b"), tr(3, "Lonnie Donegan", "c"))}})
	if got := kinds(ps); len(got) != 1 || !strings.HasSuffix(got[0], ": artist-spelling") {
		t.Fatalf("%q", got)
	}
	if ps[0].Why != `its tracks spell an artist as "Lonnie Donegan" and "lonnie donegan"` {
		t.Error(ps[0].Why)
	}
	ps = Check(&library.Library{Albums: []*library.Album{
		alb(t.TempDir(), tr(1, "The Jam", "a", compilation), tr(2, "Jam", "b", compilation))}})
	if w := why(t, ps, OneArtistCompiled); !strings.Contains(w, "every track is by The Jam") {
		t.Error(w)
	}
}

func TestKey(t *testing.T) {
	for in, want := range map[string]string{
		"The Beatles":           "beatles",
		"  Simon  &  Garfunkel": "simonandgarfunkel",
		"Beyoncé":               "beyonce",
		"AC/DC":                 "acdc",
		"Crosby, Stills + Nash": "crosbystillsandnash",
		"!!!":                   "!!!",
		"The The":               "thethe",
		"...":                   "...",
	} {
		if got := key(in); got != want {
			t.Errorf("key(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestKinds(t *testing.T) {
	seen := map[string]bool{}
	for _, k := range Kinds() {
		l := k.Label()
		if l == string(k) || seen[l] {
			t.Errorf("%s has no label of its own: %q", k, l)
		}
		seen[l] = true
	}
	if Kind("other").Label() != "other" {
		t.Error("an unknown kind isn't its own label")
	}
}

func TestList(t *testing.T) {
	for _, c := range []struct {
		in   []string
		want string
	}{
		{[]string{"a"}, `"a"`},
		{[]string{"a", "2"}, `"a" and 2`},
		{[]string{"1", "2", "3", "4", "5"}, "1, 2, 3, 4 and 5"},
		{[]string{"1", "2", "3", "4", "5", "6"}, "1, 2, 3, 4 and 2 more"},
		{[]string{"1", "2", "3", "4", "5", "6"}, "1, 2, 3, 4 and 2 more"},
		{[]string{""}, `""`},
	} {
		if got := list(c.in); got != c.want {
			t.Errorf("list(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// An album in CD1 and CD2 folders with no disc tags: its numbers repeat only
// across discs, so the problem is the missing disc tags.
func TestDiscFolders(t *testing.T) {
	inDisc := func(tk *library.Track, d int) *library.Track { tk.Disc = d; return tk }
	ps := Check(&library.Library{Albums: []*library.Album{alb(t.TempDir(),
		inDisc(tr(1, "M", "a"), 1), inDisc(tr(2, "M", "b"), 1), inDisc(tr(1, "M", "c"), 2), inDisc(tr(2, "M", "d"), 2))}})
	if got := kinds(ps); len(got) != 1 || !strings.HasSuffix(got[0], ": disc-numbers") {
		t.Fatalf("%q", got)
	}
	if !strings.Contains(ps[0].Why, "in disc folders") {
		t.Error(ps[0].Why)
	}
}

func TestSomeTracksBlank(t *testing.T) {
	ps := Check(&library.Library{Albums: []*library.Album{alb(t.TempDir(),
		tr(1, "M", "a", albumArtist("M")), tr(2, "M", "b", onAlbum("")))}})
	if w := why(t, ps, AlbumTitleDiffers); w != "1 track of 2 has no album title" {
		t.Error(w)
	}
	if w := why(t, ps, AlbumArtistDiffers); w != "1 track of 2 has no album artist" {
		t.Error(w)
	}
	// Several artists with no album artist on some: no-album-artist says it once.
	ps = Check(&library.Library{Albums: []*library.Album{alb(t.TempDir(),
		tr(1, "Dido", "a", albumArtist("Dido")), tr(2, "Moby", "b"))}})
	if got := kinds(ps); len(got) != 1 || !strings.HasSuffix(got[0], ": no-album-artist") {
		t.Errorf("%q", got)
	}
}

// A compilation's track artists are checked against the library too.
func TestCompilationTrackArtistSpelling(t *testing.T) {
	dir := t.TempDir()
	ps := Check(&library.Library{Albums: []*library.Album{
		alb(filepath.Join(dir, "a"), tr(1, "Dido", "a"), tr(2, "Dido", "b")),
		alb(filepath.Join(dir, "b"), tr(1, "dido", "a", compilation), tr(2, "Moby", "b", compilation)),
	}})
	if got := kinds(ps); len(got) != 1 || got[0] != "b: artist-spelling" || !strings.Contains(ps[0].Why, `"dido" here; "Dido" on 2 tracks elsewhere`) {
		t.Errorf("%q %v", got, ps)
	}
}

func TestWildTrackNumber(t *testing.T) {
	if got := trackNumbers([]*library.Track{tr(1, "M", "a"), tr(2000000, "M", "b")}); got != "" {
		t.Errorf("%q", got)
	}
	if missingNumbers([]int{1, 2, 4}) == nil {
		t.Error("a small gap is lost")
	}
}

type sideProber struct{}

func (sideProber) Probe(_ context.Context, path string) (probe.Info, error) {
	pos, _, _ := strings.Cut(filepath.Base(path), "-")
	return probe.Info{Codec: "flac", Duration: time.Second, Tags: probe.Tags{Title: "x", Artist: "Moby", Album: "Play", Position: pos}}, nil
}

// A record's tracks tagged by side (VinylFlow's "A1" in the track tag) have
// a known order: no track number problem, so nothing proposed (D78).
func TestTrackNumbersBySide(t *testing.T) {
	root := t.TempDir()
	for _, n := range []string{"A1-Honey.flac", "A2-Find.flac", "B1-Porcelain.flac"} {
		if err := os.MkdirAll(filepath.Join(root, "Moby - Play"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "Moby - Play", n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lib, err := library.Scan(context.Background(), root, library.Options{Prober: sideProber{}})
	if err != nil || len(lib.Albums) != 1 {
		t.Fatal(lib, err)
	}
	tracks := lib.Albums[0].Tracks
	if !tracks[0].Sided() || tracks[2].Number != 3 {
		t.Fatalf("not in side order: %+v", tracks[2])
	}
	if got := trackNumbers(tracks); got != "" {
		t.Errorf("trackNumbers: %q", got)
	}
}

// sidedAlbum scans a record's tracks named by side, tagged by prober.
func sidedAlbum(t *testing.T, p library.Prober, names ...string) *library.Album {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "Moby - Play"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(root, "Moby - Play", n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lib, err := library.Scan(context.Background(), root, library.Options{Prober: p})
	if err != nil || len(lib.Albums) != 1 {
		t.Fatal(lib, err)
	}
	return lib.Albums[0]
}

type untaggedProber struct{}

func (untaggedProber) Probe(context.Context, string) (probe.Info, error) {
	return probe.Info{Codec: "pcm_s16le", Duration: time.Second}, nil
}

// A double LP in side order fits a release of two discs; a lookup leaves its
// track and disc tags as they are, and so does tagging it from its names (D78).
func TestSidedLookups(t *testing.T) {
	a := sidedAlbum(t, sideProber{}, "A1-a.flac", "A2-b.flac", "B1-c.flac", "C1-d.flac", "D1-e.flac")
	if len(a.Parts()) != 1 {
		t.Fatalf("parts %d", len(a.Parts()))
	}
	r := rel("Play", "Moby", []ReleaseTrack{rt("a", 0), rt("b", 0), rt("c", 0)}, []ReleaseTrack{rt("d", 0), rt("e", 0)})
	if m := Fit(a, r); strings.Contains(m.Why, "disc") || !discsFit(a, []int{3, 2}) || discsFit(a, []int{3, 3}) {
		t.Errorf("fit: %+v", m)
	}
	props := FromRelease(a, Fit(a, r), "")
	if len(props) == 0 {
		t.Fatal("nothing proposed")
	}
	for _, p := range props {
		for _, c := range p.Changes {
			if c.Field == tagwrite.Track || c.Field == tagwrite.Disc {
				t.Errorf("changes %s: %+v", c.Field, c)
			}
		}
	}
	u := sidedAlbum(t, untaggedProber{}, "A1-One.wav", "A2-Two.wav", "B1-Three.wav")
	p, ok := propose(Problem{Album: u, Kind: NoTags}, nil)
	if !ok {
		t.Fatal("no proposal")
	}
	for _, c := range p.Changes {
		if c.Field == tagwrite.Track {
			t.Errorf("track numbered: %+v", c)
		}
		if c.Field == tagwrite.Title && strings.Contains(c.New, "1-") {
			t.Errorf("title %q", c.New)
		}
	}
}
