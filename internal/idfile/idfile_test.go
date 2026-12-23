package idfile

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/musicbrainz"
	"github.com/moon127/brennan-toolkit/internal/probe"
)

func tr(name, title, artist string, disc, year int, genre string) *library.Track {
	return &library.Track{Name: name, Disc: disc,
		Info: probe.Info{Tags: probe.Tags{Title: title, Artist: artist, Year: year, Genre: genre}}}
}

// album: n tracks per disc ("" titles fall back to the file name).
func album(discs ...int) *library.Album {
	a := &library.Album{Artist: "Dido", Title: "No Angel"}
	for d, n := range discs {
		disc := 0
		if len(discs) > 1 {
			disc = d + 1
		}
		for i := range n {
			t := tr(fmt.Sprintf("%02d Song %d.mp3", i+1, i+1), "", "", disc, 0, "")
			t.Number = i + 1
			a.Tracks = append(a.Tracks, t)
		}
	}
	return a
}

func TestTagsAndFallback(t *testing.T) {
	a := &library.Album{Artist: "Dido", Title: "No Angel", Tracks: []*library.Track{
		tr("01 x.mp3", "Here With Me", "Dido", 0, 0, ""),
		tr("02 Hunter.mp3", "", "", 0, 2000, "Pop"),
	}}
	in := Tags(a, a.Parts()[0])
	want := device.Info{Artist: "Dido", Title: "No Angel", Year: "2000", Genre: "Pop", Tracks: []device.InfoTrack{
		{Artist: "Dido", Title: "Here With Me"}, {Title: "Hunter"}}}
	if !reflect.DeepEqual(in, want) {
		t.Errorf("%+v", in)
	}
	a.Tracks[1].Info.Tags = probe.Tags{}
	if f := Fallback(a, a.Parts()[0]); f.Year != "1970" || f.Genre != "Unknown" {
		t.Errorf("%+v", f)
	}
	a.Tracks[0].Info.Tags.Year, a.Tracks[0].Info.Tags.Genre = 1999, "Rock"
	if f := Fallback(a, a.Parts()[0]); f.Year != "1999" || f.Genre != "Rock" {
		t.Errorf("tags win: %+v", f)
	}
	a.Disc = 2
	if in := Tags(a, a.Parts()[0]); in.Title != "No Angel CD2" {
		t.Errorf("disc: %q", in.Title)
	}
}

func rel(discs ...int) musicbrainz.Release {
	r := musicbrainz.Release{ID: "r", Title: "No Angel", Artist: "Dido", Year: "1999", Genre: "Downtempo"}
	for d, n := range discs {
		var disc []musicbrainz.Track
		for i := range n {
			disc = append(disc, musicbrainz.Track{Artist: "Dido", Title: fmt.Sprintf("MB %d-%d", d+1, i+1)})
		}
		r.Discs = append(r.Discs, disc)
	}
	return r
}

func titles(in device.Info) string {
	var s []string
	for _, t := range in.Tracks {
		s = append(s, t.Title)
	}
	return strings.Join(s, ",")
}

func TestFromRelease(t *testing.T) {
	// One folder, one disc.
	a := album(2)
	ins, mis := FromRelease(a, a.Parts(), rel(2), nil)
	if len(ins) != 1 || mis != nil || titles(ins[0]) != "MB 1-1,MB 1-2" || ins[0].Title != "No Angel" ||
		ins[0].Year != "1999" || ins[0].Genre != "Downtempo" || ins[0].Artist != "Dido" {
		t.Errorf("%+v %v", ins, mis)
	}
	// One folder holding the whole of a two-disc release, as one part.
	ins, mis = FromRelease(a, a.Parts(), rel(1, 1), nil)
	if mis != nil || titles(ins[0]) != "MB 1-1,MB 2-1" {
		t.Errorf("both discs: %+v %v", ins, mis)
	}
	// Two discs in one folder: a part each.
	a = album(2, 1)
	ins, mis = FromRelease(a, a.Parts(), rel(2, 1), nil)
	if len(ins) != 2 || mis != nil || titles(ins[1]) != "MB 2-1" || ins[1].Title != "No Angel CD2" {
		t.Errorf("parts: %+v %v", ins, mis)
	}
	// A disc with the wrong number of tracks keeps the album's own lines.
	ins, mis = FromRelease(a, a.Parts(), rel(2, 3), nil)
	if !reflect.DeepEqual(mis, []int{1}) || titles(ins[1]) != "Song 1" || titles(ins[0]) != "MB 1-1,MB 1-2" {
		t.Errorf("mismatch: %+v %v", ins, mis)
	}
	// A folder that is disc 2 of several, and a release with one disc.
	a = album(1)
	a.Disc = 2
	a.Tracks[0].Disc = 2
	if ins, mis = FromRelease(a, a.Parts(), rel(3, 1), nil); mis != nil || titles(ins[0]) != "MB 2-1" {
		t.Errorf("disc 2: %+v %v", ins, mis)
	}
	if _, mis = FromRelease(a, a.Parts(), rel(1), nil); mis == nil {
		t.Error("missing disc 2 not reported")
	}
}

func TestWanted(t *testing.T) {
	one, two := album(3), album(2, 1)
	d2 := album(4)
	d2.Disc = 2
	big := album(10, 12)
	for _, c := range []struct {
		c    musicbrainz.Candidate
		a    *library.Album
		want bool
	}{
		{musicbrainz.Candidate{Tracks: 3, Discs: []int{3}}, one, true},
		{musicbrainz.Candidate{Tracks: 3, Discs: []int{2, 1}}, one, true},
		{musicbrainz.Candidate{Tracks: 4, Discs: []int{4}}, one, false},
		{musicbrainz.Candidate{Tracks: 3, Discs: []int{2, 1}}, two, true},
		{musicbrainz.Candidate{Tracks: 3, Discs: []int{1, 2}}, two, false},
		{musicbrainz.Candidate{Tracks: 3, Discs: []int{3}}, two, false},
		{musicbrainz.Candidate{Tracks: 22, Discs: []int{12, 10}}, big, false},
		{musicbrainz.Candidate{Tracks: 22, Discs: []int{10, 12}}, big, true},
		{musicbrainz.Candidate{Tracks: 9, Discs: []int{5, 4}}, d2, true},
		{musicbrainz.Candidate{Tracks: 4, Discs: []int{4}}, d2, false},
	} {
		if got := wanted(c.c, c.a); got != c.want {
			t.Errorf("%+v: %v", c.c, got)
		}
	}
}

// Tracks left out keep their neighbours' titles in line; names the player
// can't show stay the album's own; an order across discs that's a guess isn't
// used.
func TestFromReleaseLinesUp(t *testing.T) {
	a := album(3)
	part := library.Part{Tracks: []*library.Track{a.Tracks[0], a.Tracks[2]}} // track 2 is copy-protected
	ins, mis := FromRelease(a, []library.Part{part}, rel(3), nil)
	if mis != nil || titles(ins[0]) != "MB 1-1,MB 1-3" {
		t.Errorf("%+v %v", ins, mis)
	}
	if _, mis = FromRelease(a, []library.Part{part}, rel(2), nil); mis == nil {
		t.Error("a release with 2 tracks for a 3-track album")
	}
	r := rel(3)
	r.Artist, r.Discs[0][1].Title = "宇多田ヒカル", "光"
	ascii := func(s string) bool { return strings.IndexFunc(s, func(r rune) bool { return r > 0x7f }) < 0 }
	ins, _ = FromRelease(a, a.Parts(), r, ascii)
	if ins[0].Artist != "Dido" || titles(ins[0]) != "MB 1-1,Song 2,MB 1-3" {
		t.Errorf("%+v", ins[0])
	}
	// Two discs' worth in one folder, numbered 1, 2, 1, 2: not lined up.
	b := album(2, 2)
	for _, t := range b.Tracks {
		t.Disc = 0
	}
	if _, mis = FromRelease(b, b.Parts(), rel(2, 2), nil); mis == nil {
		t.Error("numbers starting again, no discs: lined up anyway")
	}
}

func TestSame(t *testing.T) {
	for _, p := range [][2]string{
		{"Now That’s What I Call Music!", "now that's  what i call music!"},
		{"Live – 1999", "Live - 1999"}, {"Café", "Cafe\u0301"}, {"Odds…", "Odds..."},
	} {
		if !Same(p[0], p[1]) {
			t.Errorf("%q vs %q", p[0], p[1])
		}
	}
	if Same("No Angel", "No Angels") {
		t.Error("different titles matched")
	}
}

// fakeMB answers from fixed lists and records what was asked.
type fakeMB struct {
	search   []musicbrainz.Candidate
	artists  []musicbrainz.Artist
	albums   []musicbrainz.Candidate
	releases map[string]musicbrainz.Release
	err      error
	asked    []string
}

func (f *fakeMB) Search(_ context.Context, artist, title string) ([]musicbrainz.Candidate, error) {
	f.asked = append(f.asked, "search "+artist+"|"+title)
	return f.search, f.err
}

func (f *fakeMB) Artists(_ context.Context, name string) ([]musicbrainz.Artist, error) {
	f.asked = append(f.asked, "artists "+name)
	return f.artists, nil
}

func (f *fakeMB) Albums(_ context.Context, id string) ([]musicbrainz.Candidate, error) {
	f.asked = append(f.asked, "albums "+id)
	return f.albums, nil
}

func (f *fakeMB) Release(_ context.Context, id string) (musicbrainz.Release, error) {
	f.asked = append(f.asked, "release "+id)
	r, ok := f.releases[id]
	if !ok {
		return r, musicbrainz.ErrNotFound
	}
	return r, nil
}

// script answers questions in turn and records them.
type script struct {
	picks     []int
	names     []string
	questions []string
	choices   [][]string
	defs      []int
	err       error
}

func (s *script) Pick(q string, cs []string, def int) (int, error) {
	s.questions, s.choices, s.defs = append(s.questions, q), append(s.choices, cs), append(s.defs, def)
	if s.err != nil {
		return 0, s.err
	}
	i := s.picks[0]
	s.picks = s.picks[1:]
	return i, nil
}

// Confirm takes the next pick: 0 is yes.
func (s *script) Confirm(q string) (bool, error) {
	i, err := s.Pick(q, nil, 0)
	return i == 0, err
}

func (s *script) Name(q, def string) (string, error) {
	s.questions = append(s.questions, q+" ["+def+"]")
	n := s.names[0]
	s.names = s.names[1:]
	return n, nil
}

func cand(id, title, group, year string, discs ...int) musicbrainz.Candidate {
	n := 0
	for _, d := range discs {
		n += d
	}
	return musicbrainz.Candidate{ID: id, Title: title, Artist: "Dido", Group: group, Year: year, Tracks: n, Discs: discs}
}

func TestLookupClearMatch(t *testing.T) {
	a := album(2)
	mb := &fakeMB{
		search: []musicbrainz.Candidate{
			cand("vinyl", "No Angel", "g", "2001", 3),
			cand("cd2000", "No Angel", "g", "2000", 2),
			cand("cd", "No Angel", "g", "", 2),
			cand("cd1999", "no angel", "g", "1999", 2),
			cand("other", "No Angel (Remixes)", "h", "1999", 2),
		},
		releases: map[string]musicbrainz.Release{"cd1999": rel(2)},
	}
	r, err := Lookup(context.Background(), mb, nil, a, a.Parts(), Options{Fallback: true})
	if err != nil || r.Source != FromMusicBrainz || r.Release.ID != "r" || titles(r.Infos[0]) != "MB 1-1,MB 1-2" {
		t.Fatalf("%+v %v", r, err)
	}
	if mb.asked[0] != "search Dido|No Angel" || mb.asked[1] != "release cd1999" {
		t.Errorf("asked %v", mb.asked)
	}
	// Two albums with the same title and tracks need asking; without an asker,
	// the album is skipped.
	mb.search = append(mb.search, cand("x", "No Angel", "other", "1990", 2))
	r, err = Lookup(context.Background(), mb, nil, a, a.Parts(), Options{Fallback: true})
	if err != nil || r.Source != Skipped || r.Infos != nil || !strings.Contains(r.Note, "no single match") {
		t.Errorf("%+v %v", r, err)
	}
	// A matching release with a track count off reports the mismatch.
	mb.search = []musicbrainz.Candidate{cand("cd", "No Angel", "", "", 2)}
	mb.releases["cd"] = rel(3)
	r, err = Lookup(context.Background(), mb, nil, a, a.Parts(), Options{Fallback: true})
	if err != nil || len(r.Mismatched) != 1 || !strings.Contains(r.Note, "don't line up") {
		t.Errorf("%+v %v", r, err)
	}
	// MusicBrainz errors stop the lookup.
	mb.err = musicbrainz.ErrBusy
	if _, err = Lookup(context.Background(), mb, nil, a, a.Parts(), Options{Fallback: true}); !errors.Is(err, musicbrainz.ErrBusy) {
		t.Errorf("busy: %v", err)
	}
	mb.err = nil
	delete(mb.releases, "cd")
	if _, err = Lookup(context.Background(), mb, nil, a, a.Parts(), Options{Fallback: true}); !errors.Is(err, musicbrainz.ErrNotFound) {
		t.Errorf("release missing: %v", err)
	}
}

func TestLookupPicks(t *testing.T) {
	a := album(2)
	mb := &fakeMB{
		search: []musicbrainz.Candidate{
			cand("other", "No Angel (Remixes)", "h", "1999", 2),
			cand("a", "No Angel", "g1", "2000", 2),
			cand("b", "No Angel", "g2", "2001", 2),
		},
		releases: map[string]musicbrainz.Release{"b": rel(2)},
	}
	ask := &script{picks: []int{1}}
	r, err := Lookup(context.Background(), mb, ask, a, a.Parts(), Options{Fallback: true})
	if err != nil || r.Source != FromMusicBrainz {
		t.Fatalf("%+v %v", r, err)
	}
	// Matching releases come first.
	if got := ask.choices[0]; len(got) != 3 || !strings.HasPrefix(got[0], "No Angel, Dido, 2000") ||
		!strings.HasPrefix(got[2], "No Angel (Remixes)") {
		t.Errorf("choices %q", got)
	}
	if !strings.Contains(ask.questions[0], `"No Angel" by Dido (2 tracks)`) {
		t.Errorf("question %q", ask.questions[0])
	}
}

func TestLookupBrowse(t *testing.T) {
	a := album(1)
	a.Compilation = true
	mb := &fakeMB{
		artists:  []musicbrainz.Artist{{ID: "d", Name: "Dido"}, {ID: "e", Name: "Dido", Disambiguation: "Japanese unit"}},
		albums:   []musicbrainz.Candidate{cand("big", "Life for Rent", "", "2003", 11), cand("one", "Single", "", "2004", 1)},
		releases: map[string]musicbrainz.Release{"one": rel(1)},
	}
	// Nothing found: search for an artist, pick them, pick an album.
	ask := &script{names: []string{" Dido "}, picks: []int{0, 0}}
	r, err := Lookup(context.Background(), mb, ask, a, a.Parts(), Options{Fallback: true})
	if err != nil || r.Source != FromMusicBrainz || titles(r.Infos[0]) != "MB 1-1" {
		t.Fatalf("%+v %v", r, err)
	}
	if !strings.HasSuffix(ask.questions[0], "[]") || !strings.Contains(ask.questions[0], "Various Artists") {
		t.Errorf("compilation offers no artist: %q", ask.questions[0])
	}
	// The album with the right number of tracks comes first.
	if !strings.HasPrefix(ask.choices[1][0], "Single") || mb.asked[len(mb.asked)-3] != "artists Dido" {
		t.Errorf("%q %v", ask.choices, mb.asked)
	}

	// Declining everything, then accepting the fallback.
	a.Compilation = false
	ask = &script{names: []string{"Dido"}, picks: []int{-1, 0}}
	r, err = Lookup(context.Background(), mb, ask, a, a.Parts(), Options{Fallback: true})
	if err != nil || r.Source != FromFallback || !strings.HasSuffix(ask.questions[0], "[Dido]") {
		t.Errorf("%+v %v %q", r, err, ask.questions)
	}
	// ...or declining that too.
	for _, s := range []*script{
		{names: []string{""}, picks: []int{-1}},
		{names: []string{"Dido"}, picks: []int{0, -1, -1}},
	} {
		r, err = Lookup(context.Background(), mb, s, a, a.Parts(), Options{Fallback: true})
		if err != nil || r.Source != Skipped || r.Infos != nil {
			t.Errorf("%+v %v", r, err)
		}
	}
	// No artists found, or none of their albums.
	for m, picks := range map[*fakeMB][]int{{}: {-1}, {artists: mb.artists}: {0, -1}} {
		r, err = Lookup(context.Background(), m, &script{names: []string{"x"}, picks: picks}, a, a.Parts(), Options{Fallback: true})
		if err != nil || r.Source != Skipped {
			t.Errorf("%+v %v", r, err)
		}
	}
	// A failing asker stops.
	stop := errors.New("stop")
	if _, err = Lookup(context.Background(), &fakeMB{search: mb.albums}, &script{err: stop}, a, a.Parts(), Options{Fallback: true}); !errors.Is(err, stop) {
		t.Errorf("%v", err)
	}
	if _, err = Lookup(context.Background(), mb, &script{names: []string{""}, err: stop}, a, a.Parts(), Options{Fallback: true}); !errors.Is(err, stop) {
		t.Errorf("%v", err)
	}
}

func TestLabels(t *testing.T) {
	a := album(1)
	if got := albumLabel(a, a.Parts()); got != `"No Angel" by Dido (1 track)` {
		t.Error(got)
	}
}

func TestExists(t *testing.T) {
	dir := t.TempDir()
	p := device.JB7()
	if Exists(dir, p) {
		t.Error("none yet")
	}
	if err := os.Mkdir(filepath.Join(dir, "id"), 0o755); err != nil {
		t.Fatal(err)
	}
	if Exists(dir, p) {
		t.Error("a folder named id isn't one")
	}
	dir = t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "id"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !Exists(dir, p) {
		t.Error("not found")
	}
	p.IDFile = ""
	if Exists(dir, p) {
		t.Error("profile without info files")
	}
}

// A release by another artist, or a placeholder name, is never used without
// asking; Enter suggests nothing when nothing fits; without Fallback, nothing
// chosen is Skipped without asking about tags.
func TestLookupCareful(t *testing.T) {
	a := album(2)
	latifah := cand("q", "No Angel", "g", "2000", 2)
	latifah.Artist = "Queen Latifah"
	mb := &fakeMB{search: []musicbrainz.Candidate{latifah}, releases: map[string]musicbrainz.Release{"q": rel(2)}}
	if r, err := Lookup(context.Background(), mb, nil, a, a.Parts(), Options{}); err != nil || r.Source != Skipped {
		t.Errorf("another artist used: %+v %v", r, err)
	}
	// A compilation matches a Various Artists credit.
	va := cand("v", "No Angel", "g", "2000", 2)
	va.Artist, va.Various = "Various Artists", true
	a.Compilation, a.Artist = true, library.CompilationArtist
	mb.search, mb.releases["v"] = []musicbrainz.Candidate{va}, rel(2)
	if r, err := Lookup(context.Background(), mb, nil, a, a.Parts(), Options{}); err != nil || r.Source != FromMusicBrainz {
		t.Errorf("compilation: %+v %v", r, err)
	}
	// Unknown Artist: searched by title alone, and never used without asking.
	a.Compilation, a.Artist = false, device.UnknownArtist
	mb.asked = nil
	ask := &script{picks: []int{-1}, names: []string{""}}
	if r, err := Lookup(context.Background(), mb, ask, a, a.Parts(), Options{}); err != nil || r.Source != Skipped ||
		r.Note != "nothing chosen" {
		t.Errorf("%+v %v", r, err)
	}
	if mb.asked[0] != "search |No Angel" || !strings.HasSuffix(ask.questions[1], "[]") || len(ask.questions) != 2 {
		t.Errorf("%v %q", mb.asked, ask.questions)
	}
	// Unknown Album: not searched for at all.
	a.Title = device.UnknownAlbum
	mb.asked = nil
	if r, _ := Lookup(context.Background(), mb, &script{names: []string{""}}, a, a.Parts(), Options{}); r.Source != Skipped || len(mb.asked) != 0 {
		t.Errorf("%+v %v", r, mb.asked)
	}
	// Nothing that fits: Enter suggests none.
	a = album(5)
	ask = &script{picks: []int{-1}, names: []string{""}}
	_, _ = Lookup(context.Background(), &fakeMB{search: []musicbrainz.Candidate{latifah}}, ask, a, a.Parts(), Options{})
	if ask.defs[0] != -1 {
		t.Errorf("defs %v", ask.defs)
	}
}

// With Ask, a clear match is still offered as a choice, first and suggested;
// a year or genre MusicBrainz lacks comes from the tags.
func TestLookupAskAndTagsFill(t *testing.T) {
	a := album(2)
	a.Tracks[1].Info.Tags.Year, a.Tracks[1].Info.Tags.Genre = 2000, "Pop"
	r := rel(2)
	r.Year, r.Genre = "", ""
	mb := &fakeMB{search: []musicbrainz.Candidate{cand("cd", "No Angel", "g", "2000", 2)}, releases: map[string]musicbrainz.Release{"cd": r}}
	ask := &script{picks: []int{0}}
	res, err := Lookup(context.Background(), mb, ask, a, a.Parts(), Options{Ask: true})
	if err != nil || res.Source != FromMusicBrainz || len(ask.questions) != 1 || ask.defs[0] != 0 {
		t.Fatalf("%+v %v %q", res, err, ask.questions)
	}
	if in := res.Infos[0]; in.Year != "2000" || in.Genre != "Pop" {
		t.Errorf("not filled from the tags: %+v", in)
	}
	// Ask with no one to ask: the clear match, as before.
	if res, err = Lookup(context.Background(), mb, nil, a, a.Parts(), Options{Ask: true}); err != nil || res.Source != FromMusicBrainz {
		t.Errorf("%+v %v", res, err)
	}
}

// With Ask, the release that would have been used is first and suggested,
// even when MusicBrainz ranks another edition higher.
func TestLookupAskSuggestsTheAutomaticChoice(t *testing.T) {
	a := album(2)
	mb := &fakeMB{search: []musicbrainz.Candidate{cand("late", "No Angel", "g", "2005", 2), cand("early", "No Angel", "g", "1999", 2)},
		releases: map[string]musicbrainz.Release{"early": rel(2)}}
	ask := &script{picks: []int{0}}
	if _, err := Lookup(context.Background(), mb, ask, a, a.Parts(), Options{Ask: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(ask.choices[0][0], "No Angel, Dido, 1999") || mb.asked[1] != "release early" {
		t.Errorf("%q %v", ask.choices[0], mb.asked)
	}
}
