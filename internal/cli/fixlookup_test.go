package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/moon127/brennan-toolkit/internal/discogs"
	"github.com/moon127/brennan-toolkit/internal/fix"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/musicbrainz"
	"github.com/moon127/brennan-toolkit/internal/pipeline"
	"github.com/moon127/brennan-toolkit/internal/probe"
)

// fakeLookup is a lookup service with one release.
type fakeLookup struct {
	release fix.Release
	err     error
	cover   []byte
	none    bool    // the search finds nothing
	errs    []error // one per search, first; nil there means nothing found
	onBusy  func()

	searches, coverCalls int
}

func (f *fakeLookup) Source() fix.Source { return fix.FromMusicBrainz }
func (f *fakeLookup) WhenBusy(g func())  { f.onBusy = g }
func (f *fakeLookup) Search(context.Context, string, string) ([]fix.Candidate, error) {
	f.searches++
	if len(f.errs) > 0 {
		err := f.errs[0]
		f.errs = f.errs[1:]
		if err != nil && f.onBusy != nil {
			f.onBusy() // as the client does, once a request has been refused a few times
			f.onBusy() // and again for the next request: said once an album
		}
		return nil, err
	}
	if f.err != nil || f.none {
		return nil, f.err
	}
	return []fix.Candidate{{ID: "r1", Title: f.release.Title}}, nil
}
func (f *fakeLookup) Release(context.Context, string) (fix.Release, error) { return f.release, nil }
func (f *fakeLookup) CoverArt(context.Context, fix.Release) ([]byte, string, error) {
	f.coverCalls++
	if f.cover == nil {
		return nil, "", errors.New("no picture")
	}
	return f.cover, ".jpg", nil
}

func fakeLookups(t *testing.T, s *fakeLookup) string {
	t.Helper()
	orig := lookupEnv
	t.Cleanup(func() { lookupEnv = orig })
	covers := t.TempDir()
	lookupEnv.service = func(string) (fix.Service, error) { return s, nil }
	lookupEnv.coverDir = func() (string, error) { return covers, nil }
	return covers
}

func lifeForRent(length time.Duration) fix.Release {
	return fix.Release{Source: fix.FromMusicBrainz, ID: "r1", Title: "Life for Rent", Artist: "Various Artists", Compilation: true,
		Year: "2003", HasCover: true, Discs: [][]fix.ReleaseTrack{{{Title: "White Flag", Artist: "Dido", Length: length}, {Title: "Stoned", Artist: "Dido", Length: length}}}}
}

func TestFixLookup(t *testing.T) {
	root, p, _ := fakeFix(t)
	s := &fakeLookup{release: lifeForRent(time.Minute), cover: []byte("\xff\xd8\xff\xe0jpeg")}
	covers := fakeLookups(t, s)
	code, out, errOut := run(t, []string{"fix", "--lookup", "--only", "no-year", root}, nil)
	if code != 0 || !strings.Contains(errOut, "Looking up 1 album on MusicBrainz: up to about 1 minute") ||
		!strings.Contains(out, "Proposed: Fill in what's missing from MusicBrainz's “Life for Rent” (the same tracks, 2 of 2 the same length)") ||
		strings.Contains(out, "Proposed: Change what differs") { // --only no-year: the year alone
		t.Fatalf("code %d\n%s\n%s", code, out, errOut)
	}
	code, out, _ = run(t, []string{"fix", "--lookup", "--only", "no-year", "--json", root}, nil)
	if code != 0 || strings.Contains(out, `"field": "title"`) || !strings.Contains(out, `"field": "year"`) {
		t.Errorf("--only no-year changes more than the year:\n%s", out)
	}
	// Covers are fetched only when they'll be used.
	if s.coverCalls != 0 {
		t.Errorf("%d covers fetched without --apply", s.coverCalls)
	}
	// Applied with --yes: only what fills in empty tags; changing set tags
	// (the titles) is left out, and said.
	out, err := fixRun(t, root, fixFlags{apply: true, yes: true, lookup: lookupMusicBrainz}, "")
	if err != nil || !strings.Contains(out, "Changed 2 files") || !strings.Contains(out, "1 fix changing tags that are set already, to a looked-up release's, was left out with --yes") {
		t.Fatalf("%v\n%s", err, out)
	}
	if i := p.infos["01 White Flag.flac"]; i.Tags.Title != "t" {
		t.Errorf("title changed unseen: %+v", i.Tags)
	}
	if _, err := os.Stat(filepath.Join(covers, "musicbrainz-r1.jpg")); err != nil {
		t.Errorf("cover not fetched for --apply: %v", err)
	}

	// Not sure, as the lengths differ (a vinyl rip): noted, and its fixes
	// proposed for a person to check, never made with --yes.
	s.release = lifeForRent(3 * time.Minute)
	if code, out, _ := run(t, []string{"fix", "--lookup", root}, nil); code != 0 ||
		!strings.Contains(out, "Found on MusicBrainz, but not sure it's this one, so check its fixes before making them (a track whose length") ||
		!strings.Contains(out, "Proposed: Fill in what's missing from MusicBrainz's “Life for Rent” (the same number of tracks, but only 0 of 2 the same length: it may not be this album, so check each change)") {
		t.Errorf("code %d\n%s", code, out)
	}
	out, err = fixRun(t, root, fixFlags{apply: true, yes: true, lookup: lookupMusicBrainz}, "")
	if err != nil || !strings.Contains(out, "from a looked-up release that may not be the album were left out with --yes") ||
		!strings.Contains(out, "2 fixes from") || p.infos["01 White Flag.flac"].Tags.Year != 0 {
		t.Errorf("%v\n%s", err, out)
	}
	// Not sure, and another album's name: noted, nothing proposed.
	other := lifeForRent(3 * time.Minute)
	other.Title = "No Angel"
	s.release = other
	if code, out, _ := run(t, []string{"fix", "--lookup", root}, nil); code != 0 || !strings.Contains(out, "Found on MusicBrainz, but not sure it's this one, so nothing is proposed: No Angel") ||
		strings.Contains(out, "MusicBrainz's") {
		t.Errorf("code %d\n%s", code, out)
	}
	s.release = lifeForRent(3 * time.Minute)
	if code, out, _ := run(t, []string{"fix", "--lookup", "--json", root}, nil); code != 0 || !strings.Contains(out, `"lookups": [`) || !strings.Contains(out, `"result": "not-sure"`) {
		t.Errorf("code %d\n%s", code, out)
	}
	// Unreachable: said once, in plain words; the rest aren't looked up, and the run carries on.
	s.err = fmt.Errorf("%w (dial tcp 127.0.0.1:1: connection refused)", musicbrainz.ErrUnreachable)
	code, out, errOut = run(t, []string{"fix", "--lookup", root}, nil)
	if code != 0 || !strings.Contains(out, "    Not looked up\n") || strings.Contains(out+errOut, "dial tcp") ||
		!strings.Contains(out, "Lookups stopped: MusicBrainz can't be reached (is the computer online?), so 1 album wasn't looked up.") ||
		!strings.Contains(errOut, "1 album wasn't looked up") {
		t.Errorf("code %d\n%s\n%s", code, out, errOut)
	}
	if code, out, _ := run(t, []string{"fix", "--lookup", "--json", root}, nil); code != 0 || !strings.Contains(out, `"lookup_stopped": "MusicBrainz can't be reached`) {
		t.Errorf("code %d\n%s", code, out)
	}
	// Another error is that album's alone.
	s.err = errors.New("MusicBrainz answered 500")
	if code, out, _ := run(t, []string{"fix", "--lookup", root}, nil); code != 0 || !strings.Contains(out, "Couldn't be looked up on MusicBrainz: MusicBrainz answered 500") ||
		strings.Contains(out, "Lookups stopped") {
		t.Errorf("code %d\n%s", code, out)
	}
	// A refused Discogs token stops with an error naming where it came from.
	s.err = discogs.ErrBadToken
	t.Setenv(discogsTokenVar, "abc123")
	if code, _, errOut := run(t, []string{"fix", "--lookup=discogs", root}, nil); code != 1 || !strings.Contains(errOut, "Discogs didn't accept the token in "+discogsTokenVar) {
		t.Errorf("code %d %q", code, errOut)
	}
}

func TestFixLookupEdges(t *testing.T) {
	root, _, _ := fakeFix(t)
	// No cover to fetch: the rest still proposed, and said.
	s := &fakeLookup{release: lifeForRent(time.Minute)}
	fakeLookups(t, s)
	if out, err := fixRun(t, root, fixFlags{apply: true, yes: true, lookup: lookupMusicBrainz}, ""); err != nil ||
		!strings.Contains(out, "cover art couldn't be fetched (no picture)") || !strings.Contains(out, "MusicBrainz's") {
		t.Errorf("%v\n%s", err, out)
	}
	// Not sure, and no cover: still "not sure", with the cover's failure.
	// (On a fresh copy: the run above changed this one.)
	fresh, _, _ := fakeFix(t)
	s.release = lifeForRent(3 * time.Minute)
	if code, out, _ := run(t, []string{"fix", "--lookup", "--json", fresh}, nil); code != 0 || !strings.Contains(out, `"unsure": true`) {
		t.Errorf("code %d\n%s", code, out)
	}
	if out, err := fixRun(t, fresh, fixFlags{apply: true, yes: true, lookup: lookupMusicBrainz}, ""); err != nil ||
		!strings.Contains(out, "not sure it's this one, so check its fixes") || !strings.Contains(out, "cover art couldn't be fetched") {
		t.Errorf("%v\n%s", err, out)
	}
	s.release = lifeForRent(time.Minute)
	// Nothing found.
	s.none = true
	if code, out, _ := run(t, []string{"fix", "--lookup", root}, nil); code != 0 || !strings.Contains(out, "    Not found on MusicBrainz\n") {
		t.Errorf("code %d\n%s", code, out)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"fix", "--lookup=allmusic", root}, `--lookup "allmusic": use musicbrainz or discogs`},
		{[]string{"fix", "--lookup", "discogs", root}, "write --lookup=discogs, with an = (without it, discogs is taken as the folder)"},
		{[]string{"fix", "--lookup", "Discogs"}, "write --lookup=discogs, with an ="},
		{[]string{"fix", "--lookup=", root}, "--lookup= needs a source after the ="},
		{[]string{"fix", "--undo", "1", "--lookup"}, "--undo doesn't go with --only, --lookup"},
	} {
		if code, _, errOut := run(t, c.args, nil); code != 1 || !strings.Contains(errOut, c.want) {
			t.Errorf("%v: code %d %q", c.args, code, errOut)
		}
	}
	// --lookup=MusicBrainz is musicbrainz.
	s.none = false
	if code, _, errOut := run(t, []string{"fix", "--lookup=MusicBrainz", root}, nil); code != 0 {
		t.Errorf("code %d %q", code, errOut)
	}
	// The service can't be made (Discogs with no token): an error before any lookup.
	lookupEnv.service = func(string) (fix.Service, error) { return nil, errors.New("needs your Discogs personal access token") }
	if code, _, errOut := run(t, []string{"fix", "--lookup=discogs", root}, nil); code != 1 || !strings.Contains(errOut, "personal access token") {
		t.Errorf("code %d %q", code, errOut)
	}
	lookupEnv.coverDir = func() (string, error) { return "", errors.New("no settings folder") }
	lookupEnv.service = func(string) (fix.Service, error) { return s, nil }
	if code, _, errOut := run(t, []string{"fix", "--lookup", root}, nil); code != 1 || !strings.Contains(errOut, "no settings folder") {
		t.Errorf("code %d %q", code, errOut)
	}
}

// Untitled albums aren't searched; a count shows every ten albums; a release
// the service can't find is passed over; the first sure match ends the fetching.
func TestLookUpMany(t *testing.T) {
	s := &fakeLookup{release: lifeForRent(time.Minute)}
	fakeLookups(t, s)
	var albums []*library.Album
	for range 12 {
		albums = append(albums, &library.Album{Title: library.UnknownAlbum})
	}
	var errOut strings.Builder
	say := func(format string, a ...any) { fmt.Fprintf(&errOut, format, a...) }
	res, err := pipeline.LookUp(context.Background(), pipeline.LookupService{Service: s, Covers: t.TempDir()}, albums, false, say)
	if err != nil || s.searches != 0 || res.Notes[albums[0]].Why != "Not looked up: it has no album title to look up" ||
		!strings.Contains(errOut.String(), "  10 of 12 looked up…\n") {
		t.Errorf("%v %d %+v\n%s", err, s.searches, res.Notes[albums[0]], errOut.String())
	}
	if res, err := pipeline.LookUp(context.Background(), pipeline.LookupService{Service: s}, nil, false, say); err != nil || len(res.Notes) != 0 {
		t.Error(res, err)
	}
}

// A busy service passes over that album and tries the next; three busy in a
// row end the lookups.
func TestLookUpBusy(t *testing.T) {
	busy := musicbrainz.ErrBusy
	s := &fakeLookup{release: lifeForRent(time.Minute), errs: []error{busy, nil, busy, busy, busy}}
	var albums []*library.Album
	for i := range 6 {
		albums = append(albums, &library.Album{Title: fmt.Sprint("Album ", i), Artist: "A"})
	}
	var said strings.Builder
	res, err := pipeline.LookUp(context.Background(), pipeline.LookupService{Service: s}, albums, false,
		func(format string, a ...any) { fmt.Fprintf(&said, format, a...) })
	if err != nil || s.searches != 5 || strings.Count(said.String(), "  MusicBrainz is busy: still trying…\n") != 4 ||
		!strings.Contains(said.String(), "up to about 1 minute, as it's asked about a question a second") {
		t.Errorf("said:\n%s", said.String())
	}
	if err != nil || s.searches != 5 {
		t.Fatalf("%v, %d searches", err, s.searches)
	}
	for i, want := range []string{"Passed over: MusicBrainz was busy, so look it up again later", "Not found", "Passed over",
		"Passed over", "Not looked up", "Not looked up"} {
		if got := res.Notes[albums[i]].Why; !strings.HasPrefix(got, want) {
			t.Errorf("album %d: %q", i, got)
		}
	}
	if !strings.Contains(res.Stopped, "MusicBrainz is busy") || !strings.Contains(res.Stopped, "2 albums weren't") {
		t.Errorf("stopped %q", res.Stopped)
	}
}

// A release it isn't sure of, with nothing to add: said, not "check its fixes".
func TestLookUpNothingToAdd(t *testing.T) {
	s := &fakeLookup{release: lifeForRent(3 * time.Minute)}
	a := &library.Album{Title: "Life for Rent", Artist: "Various Artists", Compilation: true}
	for i, title := range []string{"White Flag", "Stoned"} {
		a.Tracks = append(a.Tracks, &library.Track{Path: title + ".flac", Info: probe.Info{Duration: time.Minute, Tags: probe.Tags{
			Title: title, Artist: "Dido", AlbumArtist: "Various Artists", Album: "Life for Rent", Year: 2003, Compilation: true, Track: i + 1}}})
	}
	// With a cover, which --apply would offer: not "nothing to add".
	res, err := pipeline.LookUp(context.Background(), pipeline.LookupService{Service: s}, []*library.Album{a}, false, func(string, ...any) {})
	if n := res.Notes[a]; err != nil || !strings.Contains(n.Why, "so check its fixes") {
		t.Errorf("%v %+v", err, n)
	}
	// Fetching covers, and the fetch fails: nothing to add, and why not the cover.
	res, err = pipeline.LookUp(context.Background(), pipeline.LookupService{Service: s, Covers: t.TempDir()}, []*library.Album{a}, true, func(string, ...any) {})
	if n := res.Notes[a]; err != nil || !strings.HasPrefix(n.Why, "Found on MusicBrainz, but not sure it's this one, and it has nothing to add anyway") ||
		!strings.Contains(n.Why, "cover art couldn't be fetched") || n.Result != pipeline.LookupNotSure || len(res.Props) != 0 {
		t.Errorf("%v %+v %d", err, n, len(res.Props))
	}
	s.release.HasCover = false
	res, err = pipeline.LookUp(context.Background(), pipeline.LookupService{Service: s}, []*library.Album{a}, false, func(string, ...any) {})
	if n := res.Notes[a]; err != nil || n.Why != "Found on MusicBrainz, but not sure it's this one, and it has nothing to add anyway" || len(res.Props) != 0 {
		t.Errorf("%v %+v %d", err, n, len(res.Props))
	}
}

func TestLookupServices(t *testing.T) {
	t.Setenv(discogsTokenVar, "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("AppData", t.TempDir())
	if s, err := lookupEnv.service(lookupMusicBrainz); err != nil || s.Source() != fix.FromMusicBrainz {
		t.Errorf("%v %v", s, err)
	}
	if _, err := lookupEnv.service(lookupDiscogs); err == nil || !strings.Contains(err.Error(), discogsTokenVar) {
		t.Errorf("%v", err)
	}
	t.Setenv(discogsTokenVar, `"abc123"`) // Command Prompt keeps quotes
	if _, err := lookupEnv.service(lookupDiscogs); err == nil || !strings.Contains(err.Error(), "the Discogs token in "+discogsTokenVar+" isn't one") {
		t.Errorf("%v", err)
	}
	t.Setenv(discogsTokenVar, " abc123 ")
	if s, err := lookupEnv.service(lookupDiscogs); err != nil || s.Source() != fix.FromDiscogs {
		t.Errorf("%v %v", s, err)
	}
	if d, err := lookupEnv.coverDir(); err != nil || filepath.Base(d) != "Fix covers" {
		t.Errorf("%s %v", d, err)
	}
}

// --apply looks nothing up for a folder it refuses, or for albums it can't
// change; a missing token is said before the folder is read.
func TestFixLookupApplyFirst(t *testing.T) {
	root, p, _ := fakeFix(t)
	s := &fakeLookup{release: lifeForRent(time.Minute)}
	fakeLookups(t, s)
	for name, i := range p.infos {
		i.Codec, i.Format = "alac", "mov,mp4,m4a,3gp,3g2,mj2"
		p.infos[name] = i
	}
	if out, err := fixRun(t, root, fixFlags{apply: true, yes: true, lookup: lookupMusicBrainz}, ""); err != nil || s.searches != 0 ||
		!strings.Contains(out, "can't be changed here") {
		t.Errorf("%v %d\n%s", err, s.searches, out)
	}
	lookupEnv.service = func(string) (fix.Service, error) { return nil, errors.New("no token") }
	if _, err := fixRun(t, filepath.Join(root, "not there"), fixFlags{lookup: lookupDiscogs}, ""); err == nil || err.Error() != "no token" {
		t.Errorf("%v", err)
	}
}

// stopping is a lookup that's stopped (as by Ctrl-C) at search number at.
type stopping struct {
	*fakeLookup
	stop  func()
	n, at int
}

func (s *stopping) Search(ctx context.Context, artist, title string) ([]fix.Candidate, error) {
	if s.n++; s.n == s.at {
		s.stop()
		return nil, ctx.Err()
	}
	return s.fakeLookup.Search(ctx, artist, title)
}

func TestFixLookupStopped(t *testing.T) {
	root, _, _ := fakeFix(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &stopping{fakeLookup: &fakeLookup{release: lifeForRent(time.Minute)}, stop: cancel, at: 1}
	fakeLookups(t, s.fakeLookup)
	lookupEnv.service = func(string) (fix.Service, error) { return s, nil }
	var out, errOut strings.Builder
	err := runFix(ctx, root, fixFlags{kind: string(library.KindAuto), lookup: lookupMusicBrainz}, strings.NewReader(""), &out, &errOut)
	// What was found is reported; the run then stops, changing nothing.
	if !errors.Is(err, context.Canceled) || !strings.Contains(out.String(), "Checked 3 albums") ||
		!strings.Contains(out.String(), "Lookups stopped: you stopped them, so 1 album wasn't looked up.") ||
		!strings.Contains(out.String(), "    Not looked up\n") {
		t.Errorf("%v\n%s", err, out.String())
	}
	// The same as JSON.
	s.n = 0
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	s.stop = cancel
	out.Reset()
	err = runFix(ctx, root, fixFlags{kind: string(library.KindAuto), lookup: lookupMusicBrainz, json: true}, strings.NewReader(""), &out, &errOut)
	if !errors.Is(err, context.Canceled) || !strings.Contains(out.String(), `"lookup_stopped": "you stopped them`) {
		t.Errorf("%v\n%s", err, out.String())
	}
	// With --apply nothing is asked or changed.
	s.n = 0
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	s.stop = cancel
	out.Reset()
	err = runFix(ctx, root, fixFlags{kind: string(library.KindAuto), lookup: lookupMusicBrainz, apply: true}, strings.NewReader("a\ny\n"), &out, &errOut)
	if !errors.Is(err, context.Canceled) || strings.Contains(out.String(), "Make this change") || strings.Contains(out.String(), "Changed") {
		t.Errorf("%v\n%s", err, out.String())
	}
}

// stopCover stops the run (as by Ctrl-C) as a cover is fetched.
type stopCover struct {
	*fakeLookup
	stop func()
}

func (s *stopCover) CoverArt(ctx context.Context, _ fix.Release) ([]byte, string, error) {
	s.stop()
	return nil, "", ctx.Err()
}

func TestFixLookupStoppedAtACover(t *testing.T) {
	root, _, _ := fakeFix(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &stopCover{fakeLookup: &fakeLookup{release: lifeForRent(time.Minute)}, stop: cancel}
	fakeLookups(t, s.fakeLookup)
	lookupEnv.service = func(string) (fix.Service, error) { return s, nil }
	var out, errOut strings.Builder
	err := runFix(ctx, root, fixFlags{kind: string(library.KindAuto), lookup: lookupMusicBrainz, apply: true}, strings.NewReader("a\ny\n"), &out, &errOut)
	// Found, without its cover; then stopped, asking and changing nothing.
	if !errors.Is(err, context.Canceled) || !strings.Contains(out.String(), "cover art wasn't fetched, as the lookups were stopped") ||
		!strings.Contains(out.String(), "Proposed: Fill in what's missing from MusicBrainz") ||
		!strings.Contains(out.String(), "Lookups stopped: you stopped them, so 0 albums weren't looked up.") ||
		strings.Contains(out.String(), "Make this change") {
		t.Errorf("%v\n%s", err, out.String())
	}
}
