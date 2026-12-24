package fix

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/moon127/brennan-toolkit/internal/discogs"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/musicbrainz"
	"github.com/moon127/brennan-toolkit/internal/probe"
)

// long gives a track a length.
func long(d time.Duration) func(*probe.Info) { return func(i *probe.Info) { i.Duration = d } }

// onDisc puts a track on a disc, as a scan does from its folder or tags.
func onDisc(t *library.Track, d int) *library.Track { t.Disc = d; return t }

func rel(title, artist string, discs ...[]ReleaseTrack) Release {
	return Release{Source: FromMusicBrainz, ID: "r1", Title: title, Artist: artist, Year: "1999", Genre: "Pop", Discs: discs}
}

func rt(title string, d time.Duration) ReleaseTrack {
	return ReleaseTrack{Artist: "A", Title: title, Length: d}
}

func TestFit(t *testing.T) {
	album := alb("/m/Album", tr(1, "A", "One", long(60*time.Second)), tr(2, "A", "Two", long(90*time.Second)))
	for _, c := range []struct {
		name  string
		a     *library.Album
		r     Release
		sure  bool
		why   string
		close bool // not sure, but only the lengths are off
	}{
		{"exact", album, rel("Album", "A", []ReleaseTrack{rt("One", 61*time.Second), rt("Two", 88*time.Second)}), true, "the same tracks, 2 of 2 the same length", false},
		{"lengths off", album, rel("Album", "A", []ReleaseTrack{rt("One", 10*time.Second), rt("Two", 88*time.Second)}), false, "only 1 of 2", true},
		{"no lengths", album, rel("Album", "A", []ReleaseTrack{rt("One", 0), rt("Two", 0)}), false, "no lengths to compare", true},
		{"other names", album, rel("Other", "B", []ReleaseTrack{rt("One", 60*time.Second), rt("Two", 90*time.Second)}), false, "but it's “Other” by “B”", false},
		{"more tracks", album, rel("Album", "A", []ReleaseTrack{rt("One", 0), rt("Two", 0), rt("Three", 0)}), false, "it has 3 tracks where the album has 2", false},
		{"two discs", album, rel("Album", "A", []ReleaseTrack{rt("One", 0)}, []ReleaseTrack{rt("Two", 0)}), false, "it has 2 discs", false},
	} {
		m := Fit(c.a, c.r)
		if m.Sure != c.sure || m.Close != c.close || !strings.Contains(m.Why, c.why) {
			t.Errorf("%s: sure %v, close %v, why %q", c.name, m.Sure, m.Close, m.Why)
		}
	}

	// A compilation's names: the title, and the release a compilation too.
	comp := alb("/m/Hits", tr(1, "X", "a", compilation, long(time.Minute)))
	r := rel("Album", "Various Artists", []ReleaseTrack{rt("a", time.Minute)})
	r.Compilation = true
	if m := Fit(comp, r); !m.Sure {
		t.Errorf("compilation: %+v", m)
	}

	// Discs 1 and 3 of a set go against discs 1 and 3; a folder that's disc 2
	// against disc 2.
	set := alb("/m/Set", onDisc(tr(1, "A", "a", long(time.Minute)), 1), onDisc(tr(1, "A", "c", long(3*time.Minute)), 3))
	three := rel("Album", "A", []ReleaseTrack{rt("a", time.Minute)}, []ReleaseTrack{rt("b", 2*time.Minute), rt("b2", 0)}, []ReleaseTrack{rt("c", 3*time.Minute)})
	if m := Fit(set, three); !m.Sure {
		t.Errorf("discs 1 and 3: %+v", m)
	}
	disc2 := alb("/m/Set CD2", tr(1, "A", "b", long(2*time.Minute)), tr(2, "A", "b2"))
	disc2.Disc = 2
	if m := Fit(disc2, three); !strings.Contains(m.Why, "1 of 1") {
		t.Errorf("disc 2: %+v", m)
	}
	disc2.Disc = 4
	if m := Fit(disc2, three); m.Sure || !strings.Contains(m.Why, "no disc 4") {
		t.Errorf("disc 4: %+v", m)
	}
	disc2.Disc = 1
	if m := Fit(disc2, three); m.Sure || !strings.Contains(m.Why, "its disc 1 has 1 track where the album's has 2") {
		t.Errorf("disc 1: %+v", m)
	}
}

// fakeService is a lookup service with releases by ID.
type fakeService struct {
	cands     []Candidate
	releases  map[string]Release
	searchErr error
	fetched   []string
	artist    string
	cover     []byte
	coverErr  error
	covers    int
}

func (f *fakeService) Source() Source { return FromMusicBrainz }

func (f *fakeService) Search(_ context.Context, artist, _ string) ([]Candidate, error) {
	f.artist = artist
	return f.cands, f.searchErr
}

func (f *fakeService) Release(_ context.Context, id string) (Release, error) {
	f.fetched = append(f.fetched, id)
	r, ok := f.releases[id]
	if !ok {
		return Release{}, errors.New("not found")
	}
	return r, nil
}

func (f *fakeService) CoverArt(context.Context, Release) ([]byte, string, error) {
	f.covers++
	return f.cover, ".jpg", f.coverErr
}

func TestLookup(t *testing.T) {
	ctx := context.Background()
	album := alb("/m/Album", tr(1, "A", "One", long(time.Minute)), tr(2, "A", "Two", long(time.Minute)))
	good := rel("Album", "A", []ReleaseTrack{rt("One", time.Minute), rt("Two", time.Minute)})
	meh := rel("Album", "A", []ReleaseTrack{rt("One", 0), rt("Two", 0)})
	s := &fakeService{
		cands:    []Candidate{{ID: "meh", Discs: []int{2}}, {ID: "wrong", Discs: []int{9}}, {ID: "good"}, {ID: "late"}},
		releases: map[string]Release{"meh": meh, "good": good},
	}
	ms, err := Lookup(ctx, s, album, 2)
	if err != nil {
		t.Fatal(err)
	}
	// Not fetched: the one whose search shows it can't fit, and those past the
	// limit. Sure ones first.
	if strings.Join(s.fetched, ",") != "meh,good" || len(ms) != 2 || !ms[0].Sure || ms[1].Sure || s.artist != "A" {
		t.Errorf("fetched %v, matches %+v, artist %q", s.fetched, ms, s.artist)
	}
	// None sure: close ones (only lengths off) first, the most lengths that
	// fit first among them; another title last.
	off := rel("Album", "A", []ReleaseTrack{rt("One", 3*time.Minute), rt("Two", 3*time.Minute)})
	half := rel("Album", "A", []ReleaseTrack{rt("One", time.Minute), rt("Two", 3*time.Minute)})
	other := rel("Album Live", "A", []ReleaseTrack{rt("One", time.Minute), rt("Two", time.Minute)})
	unsure := &fakeService{cands: []Candidate{{ID: "other"}, {ID: "off"}, {ID: "half"}},
		releases: map[string]Release{"other": other, "off": off, "half": half}}
	if ms, err := Lookup(ctx, unsure, album, 5); err != nil || len(ms) != 3 || ms[0].Release.Title != "Album" || !ms[0].Close ||
		!strings.Contains(ms[0].Why, "1 of 2") || ms[2].Release.Title != "Album Live" {
		t.Errorf("%v %+v", err, ms)
	}
	// A compilation is searched by title alone.
	comp := alb("/m/Hits", tr(1, "X", "a", compilation), tr(2, "Y", "b", compilation))
	if _, err := Lookup(ctx, s, comp, 1); err != nil || s.artist != "" {
		t.Errorf("compilation searched as %q: %v", s.artist, err)
	}
	s.cands = []Candidate{{ID: "missing"}}
	if _, err := Lookup(ctx, s, album, 5); err == nil {
		t.Error("a failed fetch passed")
	}
	s.searchErr = errors.New("offline")
	if _, err := Lookup(ctx, s, album, 5); err == nil {
		t.Error("a failed search passed")
	}
}

func TestDiscsFit(t *testing.T) {
	one := alb("/m/A", tr(1, "A", "a"), tr(2, "A", "b"))
	set := alb("/m/S", onDisc(tr(1, "A", "a"), 1), onDisc(tr(1, "A", "b"), 2), onDisc(tr(2, "A", "c"), 2))
	part := alb("/m/S CD2", tr(1, "A", "a"))
	part.Disc = 2
	for _, c := range []struct {
		a     *library.Album
		discs []int
		want  bool
	}{
		{one, []int{2}, true}, {one, []int{3}, false}, {one, []int{2, 2}, false},
		{set, []int{1, 2}, true}, {set, []int{1, 3}, false}, {set, []int{1}, false},
		{part, []int{5, 1}, true}, {part, []int{1}, false},
	} {
		if got := discsFit(c.a, c.discs); got != c.want {
			t.Errorf("%s %v: %v", c.a.Dir, c.discs, got)
		}
	}
}

func TestFromRelease(t *testing.T) {
	bad := tr(3, "A", "broken")
	bad.Err = errors.New("unreadable")
	a := paths(alb("/m/Album", tr(1, "B", "One", noYear, func(i *probe.Info) { i.Tags.Genre = "Rock" }), tr(0, "A", "", noCover, noYear), bad))
	r := rel("Album", "A", []ReleaseTrack{rt("One", 0), rt("Two", 0), rt("Three", 0)})
	ps := FromRelease(a, Match{Release: r, Why: "the same tracks", Sure: true}, "/c/cover.jpg")
	if len(ps) != 2 {
		t.Fatalf("proposals %+v", ps)
	}
	fill, differ := ps[0], ps[1]
	if fill.Replaces || !differ.Replaces || fill.Unsure || differ.Unsure || strings.Contains(fill.What, "may not be") {
		t.Errorf("replaces: fill %v, differ %v; unsure %v %v", fill.Replaces, differ.Replaces, fill.Unsure, differ.Unsure)
	}
	// From a release it isn't sure of: the same fixes, each marked, and says so.
	for _, p := range FromRelease(a, Match{Release: r, Why: "only 1 of 3", Close: true}, "/c/cover.jpg") {
		if !p.Unsure || !strings.Contains(p.What, "(only 1 of 3: it may not be this album, so check each change)") {
			t.Errorf("unsure: %v %q", p.Unsure, p.What)
		}
	}
	if fill.Kind != LookedUp || fill.Source != FromMusicBrainz || !strings.Contains(fill.What, "Fill in what's missing from MusicBrainz's “Album” (the same tracks)") {
		t.Errorf("fill %q", fill.What)
	}
	// Empty tags filled (the genre only where there's none); a cover isn't
	// put in unasked when some tracks have one.
	if got := changes(fill); !strings.Contains(got, `One.flac year: ""→"1999"`) || !strings.Contains(got, `.flac title: ""→"Two"`) ||
		!strings.Contains(got, `.flac track: ""→"2"`) || !strings.Contains(got, `genre: ""→"Pop"`) || strings.Contains(got, "broken") ||
		strings.Contains(got, `One.flac genre`) || fill.Cover != "" {
		t.Errorf("fill: %s, cover %q", got, fill.Cover)
	}
	// What differs, and the cover, are the second proposal.
	if got := changes(differ); got != `One.flac artist: "B"→"A"` || differ.Cover != "/c/cover.jpg" || !strings.Contains(differ.What, "Change what differs") {
		t.Errorf("differ: %s, cover %q", got, differ.Cover)
	}

	// A compilation release: "Various Artists", marked, and disc numbers for a set.
	comp := paths(alb("/m/Hits", onDisc(tr(1, "X", "a", noCover), 1), onDisc(tr(1, "Y", "b", noCover), 2)))
	cr := rel("Hits", "Various", []ReleaseTrack{rt("a", 0)}, []ReleaseTrack{rt("b", 0)})
	cr.Compilation = true
	ps = FromRelease(comp, Match{Release: cr, Sure: true}, "/c/x.jpg")
	all := changes(ps[0])
	if len(ps) > 1 {
		all += "; " + changes(ps[1])
	}
	for _, want := range []string{`album_artist: ""→"Various Artists"`, `compilation: ""→"1"`, `disc: "0"→"2"`} {
		if !strings.Contains(strings.ReplaceAll(all, `"0"`, `""`), strings.ReplaceAll(want, `"0"`, `""`)) {
			t.Errorf("compilation: missing %s in %s", want, all)
		}
	}
	if ps[0].Cover != "/c/x.jpg" {
		t.Errorf("no art at all: the cover should be filled in, got %q", ps[0].Cover)
	}

	// A release that doesn't fit proposes nothing; one that agrees, nothing.
	if ps := FromRelease(a, Match{Release: rel("Album", "A", []ReleaseTrack{rt("One", 0)})}, ""); ps != nil {
		t.Errorf("didn't fit: %+v", ps)
	}
	same := paths(alb("/m/S", tr(1, "A", "One", func(i *probe.Info) { i.Tags.AlbumArtist = "A"; i.Tags.Genre = "Pop"; i.Tags.Year = 1999 })))
	same.Tracks[0].Info.Tags.Album = "Album"
	if ps := FromRelease(same, Match{Release: rel("Album", "A", []ReleaseTrack{rt("One", 0)})}, ""); len(ps) != 0 {
		t.Errorf("nothing to do: %+v", ps)
	}
}

func TestSaveCover(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "covers")
	jpg := []byte("\xff\xd8\xff\xe0 a picture")
	s := &fakeService{cover: jpg}
	r := Release{Source: FromMusicBrainz, ID: "ab/../c d", HasCover: true}
	p, err := SaveCover(ctx, s, r, dir)
	if err != nil || filepath.Dir(p) != dir || filepath.Base(p) != "musicbrainz-ab____c_d.jpg" {
		t.Fatalf("saved %q, %v", p, err)
	}
	if b, _ := os.ReadFile(p); !bytes.Equal(b, jpg) {
		t.Errorf("saved %q", b)
	}
	if again, err := SaveCover(ctx, s, r, dir); again != p || err != nil || s.covers != 1 {
		t.Errorf("not reused: %q %v, fetched %d", again, err, s.covers)
	}
	// One cut short (empty) is fetched again.
	if err := os.WriteFile(p, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if again, err := SaveCover(ctx, s, r, dir); again != p || err != nil || s.covers != 2 {
		t.Errorf("not fetched again: %q %v, fetched %d", again, err, s.covers)
	}
	if p, err := SaveCover(ctx, s, Release{ID: "x"}, dir); p != "" || err != nil {
		t.Errorf("no cover: %q %v", p, err)
	}
	s.coverErr = errors.New("gone")
	if _, err := SaveCover(ctx, s, Release{Source: FromDiscogs, ID: "9", HasCover: true}, dir); err == nil {
		t.Error("a failed fetch passed")
	}
	block := filepath.Join(t.TempDir(), "file")
	touch(t, block)
	if _, err := SaveCover(ctx, s, r, filepath.Join(block, "sub")); err == nil {
		t.Error("an unmakeable folder passed")
	}
}

func TestPruneCovers(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s := &fakeService{cover: []byte("\xff\xd8\xff\xe0 a picture")}
	old := time.Now().Add(-CoverAge - time.Hour)
	write := func(name string) string {
		p := filepath.Join(dir, name)
		touch(t, p)
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
		return p
	}
	stale := write("discogs-1.png")
	mine := write("my-own.jpg") // not one of ours: left alone
	used := write("musicbrainz-2.jpg")
	if err := os.WriteFile(used, s.cover, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(used, old, old); err != nil {
		t.Fatal(err)
	}
	// Used again: kept as long again.
	if p, err := SaveCover(ctx, s, Release{Source: FromMusicBrainz, ID: "2", HasCover: true}, dir); p != used || err != nil || s.covers != 0 {
		t.Fatalf("%q %v %d", p, err, s.covers)
	}
	if err := os.Mkdir(filepath.Join(dir, "discogs-3.jpg"), 0o700); err != nil { // a folder: left alone
		t.Fatal(err)
	}
	if n := PruneCovers(dir, time.Now()); n != 1 {
		t.Errorf("pruned %d", n)
	}
	for p, want := range map[string]bool{stale: false, mine: true, used: true, filepath.Join(dir, "discogs-3.jpg"): true} {
		if _, err := os.Stat(p); (err == nil) != want {
			t.Errorf("%s there: %v", filepath.Base(p), err == nil)
		}
	}
	if n := PruneCovers(filepath.Join(dir, "none"), time.Now()); n != 0 {
		t.Error(n)
	}
}

// The services' adapters, against fake servers with their own test data.
func TestMusicBrainzAdapter(t *testing.T) {
	ctx := context.Background()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := map[bool]string{true: "search.json", false: "release.json"}[r.URL.Path == "/ws/2/release/"]
		if strings.HasSuffix(r.URL.Path, "/front-500") {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("\x89PNG\r\n\x1a\n"))
			return
		}
		b, err := os.ReadFile(filepath.Join("..", "musicbrainz", "testdata", name))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(b)
	}))
	defer ts.Close()
	c := musicbrainz.New()
	c.Base, c.CoverBase, c.Gap = ts.URL+"/ws/2", ts.URL, 0
	m := MusicBrainz{Client: c}
	if m.Source() != FromMusicBrainz {
		t.Error(m.Source())
	}
	cs, err := m.Search(ctx, "Dido", "No Angel")
	if err != nil || len(cs) == 0 || cs[0].ID == "" || cs[0].Label == "" {
		t.Fatalf("%+v %v", cs, err)
	}
	r, err := m.Release(ctx, cs[0].ID)
	if err != nil || r.Source != FromMusicBrainz || len(r.Discs) == 0 || r.Discs[0][0].Title == "" {
		t.Fatalf("%+v %v", r, err)
	}
	if b, ext, err := m.CoverArt(ctx, r); err != nil || ext != ".png" || len(b) == 0 {
		t.Errorf("cover %v %q %v", len(b), ext, err)
	}
	c.Base = "http://127.0.0.1:1/ws/2"
	if _, err := m.Search(ctx, "a", "b"); err == nil {
		t.Error("an unreachable search passed")
	}
	if _, err := m.Release(ctx, "x"); err == nil {
		t.Error("an unreachable release passed")
	}
}

func TestDiscogsAdapter(t *testing.T) {
	ctx := context.Background()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/database/search":
			_, _ = w.Write([]byte(`{"results":[{"id":123,"title":"Various - Hits","year":"1999","format":["CD"]}]}`))
		case "/releases/123":
			_, _ = w.Write([]byte(`{"id":123,"title":"Hits","year":1999,"artists":[{"name":"Various","join":""}],"genres":["Pop"],
				"images":[{"type":"primary","uri":"` + "http://" + r.Host + `/a.jpg"}],
				"tracklist":[{"position":"1","type_":"track","title":"a","duration":"1:00","artists":[{"name":"X","join":""}]}]}`))
		case "/a.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte("\xff\xd8\xff\xe0"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	c := discogs.New("token")
	c.Base, c.Gap = ts.URL, 0
	d := Discogs{Client: c}
	if d.Source() != FromDiscogs {
		t.Error(d.Source())
	}
	cs, err := d.Search(ctx, "", "Hits")
	if err != nil || len(cs) != 1 || cs[0].ID != "123" || !cs[0].Various {
		t.Fatalf("%+v %v", cs, err)
	}
	r, err := d.Release(ctx, "123")
	if err != nil || !r.Compilation || !r.HasCover || r.Discs[0][0].Artist != "X" || r.Discs[0][0].Length != time.Minute {
		t.Fatalf("%+v %v", r, err)
	}
	if b, ext, err := d.CoverArt(ctx, r); err != nil || ext != ".jpg" || len(b) == 0 {
		t.Errorf("cover %v %q %v", len(b), ext, err)
	}
	if _, _, err := d.CoverArt(ctx, Release{}); err == nil {
		t.Error("no picture passed")
	}
	if _, err := d.Release(ctx, "abc"); err == nil || !strings.Contains(err.Error(), "isn't a Discogs release number") {
		t.Errorf("err %v", err)
	}
	if _, err := d.Release(ctx, "9"); err == nil {
		t.Error("a missing release passed")
	}
	c.Base = "http://127.0.0.1:1"
	if _, err := d.Search(ctx, "a", "b"); err == nil {
		t.Error("an unreachable search passed")
	}
}

// Two tracks holding each other's songs (another pressing's running order):
// not a sure match, and those two get no title or number from it.
func TestSwappedTracks(t *testing.T) {
	var tracks []*library.Track
	var want []ReleaseTrack
	for i := range 10 {
		d := time.Duration(100+20*i) * time.Second
		name := fmt.Sprintf("Song %d", i+1)
		want = append(want, rt(name, d))
		if i == 2 || i == 3 {
			d = time.Duration(100+20*(5-i)) * time.Second // 3 holds 4's song and 4 holds 3's
		}
		tracks = append(tracks, tr(i+1, "A", name, long(d)))
	}
	a := paths(alb("/m/Album", tracks...))
	m := Fit(a, rel("Album", "A", want))
	if m.Sure || !strings.Contains(m.Why, "only 8 of 10") {
		t.Errorf("%+v", m)
	}
	m.Release.Discs[0][2].Title, m.Release.Discs[0][3].Title = "Other 3", "Other 4" // what the release calls them
	m.Release.Discs[0][5].Title = "Other 6"
	got := ""
	for _, p := range FromRelease(a, m, "") {
		got += changes(p) + ";"
	}
	if strings.Contains(got, "Other 3") || strings.Contains(got, "Other 4") || !strings.Contains(got, "Other 6") {
		t.Errorf("changes %s", got)
	}
}

// WhenBusy reaches the MusicBrainz client.
func TestMusicBrainzWhenBusy(t *testing.T) {
	m := MusicBrainz{Client: musicbrainz.New()}
	called := false
	m.WhenBusy(func() { called = true })
	m.Client.OnBusy()
	if !called {
		t.Error("not passed on")
	}
}
