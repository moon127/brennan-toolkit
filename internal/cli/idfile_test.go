package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moon127/brennan-toolkit/internal/drive"
	"github.com/moon127/brennan-toolkit/internal/idfile"
	"github.com/moon127/brennan-toolkit/internal/musicbrainz"
	"github.com/moon127/brennan-toolkit/internal/pipeline"
	"github.com/moon127/brennan-toolkit/internal/probe"
)

// fakeFinder is MusicBrainz with one search result list and its releases.
type fakeFinder struct {
	search   []musicbrainz.Candidate
	releases map[string]musicbrainz.Release
	err      error
}

func (f *fakeFinder) Search(context.Context, string, string) ([]musicbrainz.Candidate, error) {
	return f.search, f.err
}

func (f *fakeFinder) Artists(context.Context, string) ([]musicbrainz.Artist, error) { return nil, nil }

func (f *fakeFinder) Albums(context.Context, string) ([]musicbrainz.Candidate, error) {
	return nil, nil
}

func (f *fakeFinder) Release(_ context.Context, id string) (musicbrainz.Release, error) {
	return f.releases[id], nil
}

func useFinder(t *testing.T, f *fakeFinder) {
	t.Helper()
	orig := idfileEnv
	t.Cleanup(func() { idfileEnv = orig })
	idfileEnv.finder = func() idfile.Finder { return f }
}

var noAngel = musicbrainz.Release{ID: "r", Title: "No Angel", Artist: "Dido", Year: "1999", Genre: "Downtempo",
	Discs: [][]musicbrainz.Track{{{Artist: "Dido", Title: "Here with Me"}, {Artist: "Dido", Title: "Hunter"},
		{Artist: "Dido", Title: "Don’t Think of Me"}}}}

// idLibrary: Dido's album (3 tracks), and a two-disc album in one folder.
func idLibrary(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	makeFiles(t, root, "Dido/No Angel/01 Here With Me.mp3", "Dido/No Angel/02 Hunter.mp3", "Dido/No Angel/03 intro.mp3",
		"Abba/Gold/1-01 SOS.mp3", "Abba/Gold/2-01 Waterloo.mp3")
	fakeEnv(t, fakeProber{infos: map[string]probe.Info{
		"01 Here With Me.mp3": {Codec: "mp3", Tags: probe.Tags{Title: "Here With Me", Artist: "Dido", Album: "No Angel", Track: 1, Year: 1999}},
	}})
	orig, origPipe := addEnv, pipeline.Env
	t.Cleanup(func() { addEnv, pipeline.Env = orig, origPipe })
	addEnv.interactive = func(io.Reader) bool { return false }
	return root
}

func idRun(t *testing.T, dirs []string, f idfileFlags, stdin string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := runIDFile(context.Background(), dirs, f, strings.NewReader(stdin), &out, io.Discard)
	return out.String(), err
}

func TestIDFileFromTags(t *testing.T) {
	root := idLibrary(t)
	out, err := idRun(t, []string{root}, idfileFlags{source: "tags", dryRun: true}, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		filepath.FromSlash("Dido/No Angel") + ": would write an id file from its tags:\n    | Dido / No Angel\n    | 1999\n    | \n    | Here With Me\n    | Hunter\n    | intro\n",
		filepath.FromSlash("Abba/Gold") + ": holds 2 discs in one folder",
		"Dry run: nothing was written. Run again without --dry-run to write 1 id file.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	id := filepath.Join(root, "Dido", "No Angel", "id")
	if _, err := os.Stat(id); err == nil {
		t.Fatal("dry run wrote")
	}
	out, err = idRun(t, []string{root}, idfileFlags{source: "tags"}, "")
	if err != nil || !strings.Contains(out, "id file written, from its tags") || !strings.Contains(out, "Done: 1 id file written.") {
		t.Fatalf("%v\n%s", err, out)
	}
	b, _ := os.ReadFile(id)
	if string(b) != "Dido / No Angel\r\r\n1999\r\r\n\r\r\nHere With Me\r\r\nHunter\r\r\nintro\r\r\n" {
		t.Errorf("id = %q", b)
	}
	// A folder given by a relative path is still named from it.
	t.Chdir(root)
	out, err = idRun(t, []string{"Dido"}, idfileFlags{source: "tags", dryRun: true}, "")
	if err != nil || !strings.Contains(out, "\nNo Angel: already has an id file") && !strings.HasPrefix(out, "No Angel: already") {
		t.Errorf("%v\n%s", err, out)
	}
	// It's kept from then on (ID-2).
	out, err = idRun(t, []string{root, filepath.Join(root, "Dido")}, idfileFlags{source: "tags"}, "")
	if err != nil || strings.Count(out, "already has an id file, so it's kept") != 1 || !strings.Contains(out, "Done: 0 id files") {
		t.Errorf("%v\n%s", err, out)
	}
}

func TestIDFileFromMusicBrainz(t *testing.T) {
	root := idLibrary(t)
	useFinder(t, &fakeFinder{
		search:   []musicbrainz.Candidate{{ID: "r", Title: "No Angel", Artist: "Dido", Tracks: 3, Discs: []int{3}}},
		releases: map[string]musicbrainz.Release{"r": noAngel},
	})
	out, err := idRun(t, []string{root}, idfileFlags{source: "musicbrainz"}, "")
	if err != nil || !strings.Contains(out, "id file written, from MusicBrainz (No Angel, Dido, 1999, Downtempo)") {
		t.Fatalf("%v\n%s", err, out)
	}
	b, _ := os.ReadFile(filepath.Join(root, "Dido", "No Angel", "id"))
	if string(b) != "Dido / No Angel\r\r\n1999\r\r\nDowntempo\r\r\nHere with Me\r\r\nHunter\r\r\nDon't Think of Me\r\r\n" {
		t.Errorf("id = %q", b)
	}
}

func TestIDFileAsks(t *testing.T) {
	root := idLibrary(t)
	two := []musicbrainz.Candidate{{ID: "a", Title: "No Angel", Artist: "Dido", Group: "1", Tracks: 3, Discs: []int{3}},
		{ID: "r", Title: "No Angel", Artist: "Dido", Group: "2", Year: "1999", Tracks: 3, Discs: []int{3}}}
	useFinder(t, &fakeFinder{search: two, releases: map[string]musicbrainz.Release{"r": noAngel}})
	// No one to ask: skipped.
	out, err := idRun(t, []string{filepath.Join(root, "Dido")}, idfileFlags{source: "musicbrainz"}, "")
	if err != nil || !strings.Contains(out, "no id file written: MusicBrainz has no single match") {
		t.Errorf("%v\n%s", err, out)
	}
	addEnv.interactive = func(io.Reader) bool { return true }
	// A wrong answer, then the second release.
	out, err = idRun(t, []string{filepath.Join(root, "Dido")}, idfileFlags{source: "musicbrainz", dryRun: true}, "x\n9\n2\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`Which release is "No Angel" by Dido (3 tracks)?`, "   1  No Angel, Dido, 3 tracks\n", "   0  None of these",
		"Choose 1 to 2, or 0 for none [1]: Type a number from the list.", "    | Downtempo",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	// None of them, no artist, no fallback: skipped. Then: the fallback.
	for stdin, want := range map[string]string{
		"0\n-\nx\nn\n": "no id file written: nothing chosen",
		"0\n\n\n":      "from its tags, with year 1970 and genre Unknown",
	} {
		out, err = idRun(t, []string{filepath.Join(root, "Dido")}, idfileFlags{source: "musicbrainz", dryRun: true}, stdin)
		if err != nil || !strings.Contains(out, want) {
			t.Errorf("%q: %v\n%s", stdin, err, out)
		}
	}
	// Running out of answers stops.
	if _, err := idRun(t, []string{filepath.Join(root, "Dido")}, idfileFlags{source: "musicbrainz"}, ""); !errors.Is(err, pipeline.ErrNoAnswer) {
		t.Errorf("%v", err)
	}
	if _, err := idRun(t, []string{filepath.Join(root, "Dido")}, idfileFlags{source: "musicbrainz"}, "0\n"); !errors.Is(err, pipeline.ErrNoAnswer) {
		t.Errorf("%v", err)
	}
	if _, err := idRun(t, []string{filepath.Join(root, "Dido")}, idfileFlags{source: "musicbrainz"}, "0\n-\n"); !errors.Is(err, pipeline.ErrNoAnswer) {
		t.Errorf("%v", err)
	}
}

func TestIDFileErrors(t *testing.T) {
	root := idLibrary(t)
	useFinder(t, &fakeFinder{err: musicbrainz.ErrBusy})
	out, err := idRun(t, []string{root}, idfileFlags{source: "musicbrainz"}, "")
	if err == nil || !strings.Contains(err.Error(), "MusicBrainz is busy") || !strings.Contains(err.Error(), "stopped at") {
		t.Errorf("%v\n%s", err, out)
	}
	// Any other error: listed, and the other albums carry on.
	useFinder(t, &fakeFinder{err: errors.New("MusicBrainz answered 500 Internal Server Error")})
	out, err = idRun(t, []string{root}, idfileFlags{source: "musicbrainz"}, "")
	if err == nil || !strings.Contains(err.Error(), "1 album had no id file written") ||
		!strings.Contains(out, "couldn't look it up on MusicBrainz: MusicBrainz answered 500") || !strings.Contains(out, "Done: 0 id files") {
		t.Errorf("%v\n%s", err, out)
	}
	if _, err := idRun(t, []string{root}, idfileFlags{source: "discogs"}, ""); err == nil || !strings.Contains(err.Error(), "use tags or musicbrainz") {
		t.Errorf("%v", err)
	}
	if _, err := idRun(t, []string{filepath.Join(root, "nope")}, idfileFlags{source: "tags"}, ""); err == nil {
		t.Error("missing folder")
	}
	// An id file that can't be written.
	dir := filepath.Join(root, "Dido", "No Angel")
	if err := os.Mkdir(filepath.Join(dir, "id"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeIDFile(filepath.Join(dir, "id"), []byte("x")); err == nil {
		t.Error("wrote over a folder")
	}
	// Ctrl-C during a lookup.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	useFinder(t, &fakeFinder{err: context.Canceled})
	if err := runIDFile(ctx, []string{root}, idfileFlags{source: "musicbrainz"}, strings.NewReader(""), io.Discard, io.Discard); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
}

func TestIDFileRefusesJB7(t *testing.T) {
	drv := fakeDrive(t, 1<<30)
	idLibrary(t)
	code, _, errOut := run(t, []string{"idfile", filepath.Join(drv, "hardfi", "music")}, nil)
	if code == 0 || !strings.Contains(errOut, "is on a JB7 drive") {
		t.Errorf("%d %s", code, errOut)
	}
}

func TestPrompterName(t *testing.T) {
	var out bytes.Buffer
	say := func(f string, a ...any) { _, _ = io.WriteString(&out, strings.TrimSpace(f)) }
	p := prompter{context.Background(), say, newLines(strings.NewReader("\n Abba \n-\n"))}
	for _, want := range []string{"Dido", "Abba", ""} {
		if got, err := p.Name("q", "Dido"); err != nil || got != want {
			t.Errorf("%q %v, want %q", got, err, want)
		}
	}
	if _, err := p.Name("q", ""); !errors.Is(err, pipeline.ErrNoAnswer) {
		t.Errorf("%v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p = prompter{ctx, say, newLines(strings.NewReader(""))}
	p.in.c = make(chan string) // nothing ever arrives
	p.in.once.Do(func() {})
	if _, err := p.Name("q", ""); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
	if _, err := p.Confirm("q"); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
	if _, err := p.Pick("q", []string{"one"}, 0); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
	if !strings.Contains(out.String(), "Choose 1, or 0 for none") {
		t.Errorf("%s", out.String())
	}
}

func TestAddIDFiles(t *testing.T) {
	lib, p := addLibrary(t)
	fakeEnv(t, p)
	drv := fakeDrive(t, 1<<30)
	useFinder(t, &fakeFinder{
		search:   []musicbrainz.Candidate{{ID: "r", Title: "No Angel", Artist: "Dido", Tracks: 3, Discs: []int{3}}},
		releases: map[string]musicbrainz.Release{"r": noAngel},
	})
	album := filepath.Join(drv, "hardfi", "music", "Dido   No Angel")
	out, err := addRun(t, []string{lib}, addFlags{to: drv, dryRun: true, idFiles: "musicbrainz"}, "")
	if err != nil || !strings.Contains(out, "looked up on MusicBrainz when they're added") {
		t.Errorf("%v\n%s", err, out)
	}
	out, err = addRun(t, []string{lib}, addFlags{to: drv, yes: true, idFiles: "musicbrainz"}, "")
	if err != nil || !strings.Contains(out, "No Angel: id file from MusicBrainz (No Angel, Dido, 1999, Downtempo)") {
		t.Fatalf("%v\n%s", err, out)
	}
	b, _ := os.ReadFile(filepath.Join(album, "id"))
	if !strings.HasPrefix(string(b), "Dido / No Angel\r\r\n1999\r\r\nDowntempo\r\r\nHere with Me\r\r\n") {
		t.Errorf("id = %q", b)
	}
	// None: no id file.
	out, err = addRun(t, []string{lib}, addFlags{to: drv, yes: true, existing: "replace", idFiles: "none"}, "")
	if err != nil || strings.Contains(strings.Join(listAlbum(t, album), "|"), "id") {
		t.Errorf("%v %q\n%s", err, listAlbum(t, album), out)
	}
	// MusicBrainz down, or nothing clear: the tags.
	for _, f := range []*fakeFinder{{err: musicbrainz.ErrBusy}, {}} {
		useFinder(t, f)
		out, err = addRun(t, []string{lib}, addFlags{to: drv, yes: true, existing: "replace", idFiles: "musicbrainz"}, "")
		if err != nil || !strings.Contains(out, "id file is from its tags") && !strings.Contains(out, "id files from their tags") {
			t.Errorf("%v\n%s", err, out)
		}
		b, _ = os.ReadFile(filepath.Join(album, "id"))
		if !strings.HasPrefix(string(b), "Dido / No Angel\r\r\n1999\r\r\n\r\r\nHere With Me\r\r\n") {
			t.Errorf("id = %q", b)
		}
	}
	// Asked at the keyboard: yes to writing, then the release.
	useFinder(t, &fakeFinder{
		search:   []musicbrainz.Candidate{{ID: "x", Title: "Other", Tracks: 3, Discs: []int{3}}},
		releases: map[string]musicbrainz.Release{"x": noAngel},
	})
	addEnv.interactive = func(io.Reader) bool { return true }
	out, err = addRun(t, []string{lib}, addFlags{to: drv, existing: "replace", idFiles: "musicbrainz"}, "y\n1\n")
	if err != nil || !strings.Contains(out, "Which release is") || !strings.Contains(out, "id file from MusicBrainz") {
		t.Errorf("%v\n%s", err, out)
	}
	// ...and no answer to the question: nothing is written.
	if _, err = addRun(t, []string{lib}, addFlags{to: drv, existing: "replace", idFiles: "musicbrainz"}, "y\n"); !errors.Is(err, pipeline.ErrNoAnswer) {
		t.Errorf("%v", err)
	}
	if _, err := addRun(t, []string{lib}, addFlags{to: drv, idFiles: "cddb"}, ""); err == nil ||
		!strings.Contains(err.Error(), "use tags, musicbrainz or none") {
		t.Errorf("%v", err)
	}
	// Ctrl-C during the lookups.
	ctx, cancel := context.WithCancel(context.Background())
	useFinder(t, &fakeFinder{err: context.Canceled})
	cancel()
	addEnv.interactive = func(io.Reader) bool { return false }
	err = runAdd(ctx, []string{lib}, addFlags{to: drv, yes: true, existing: "replace", idFiles: "musicbrainz"},
		strings.NewReader(""), io.Discard, io.Discard)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
}

// A two-disc album gets each disc's own tracks.
func TestLookUpIDFilesDiscs(t *testing.T) {
	root := idLibrary(t)
	drv := fakeDrive(t, 1<<30)
	useFinder(t, &fakeFinder{
		search: []musicbrainz.Candidate{{ID: "g", Title: "Gold", Artist: "ABBA", Tracks: 2, Discs: []int{1, 1}}},
		releases: map[string]musicbrainz.Release{"g": {Title: "Gold", Artist: "ABBA", Year: "1992",
			Discs: [][]musicbrainz.Track{{{Artist: "ABBA", Title: "S.O.S."}}, {{Artist: "ABBA", Title: "Waterloo!"}}}}},
	})
	out, err := addRun(t, []string{root}, addFlags{to: drv, yes: true, idFiles: "musicbrainz"}, "")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for disc, want := range map[string]string{"CD1": "S.O.S.", "CD2": "Waterloo!"} {
		b, _ := os.ReadFile(filepath.Join(drv, "hardfi", "music", "Abba   Gold "+disc, "id"))
		if !strings.HasPrefix(string(b), "ABBA / Gold "+disc+"\r\r\n1992\r\r\n\r\r\n"+want+"\r\r\n") {
			t.Errorf("%s: %q\n%s", disc, b, out)
		}
	}
}

func TestPrompterDefaults(t *testing.T) {
	var out strings.Builder
	say := func(f string, a ...any) { fmt.Fprintf(&out, f, a...) }
	p := prompter{context.Background(), say, newLines(strings.NewReader("\n\nmaybe\nn\n"))}
	if i, err := p.Pick("q", []string{"a", "b"}, -1); err != nil || i != -1 {
		t.Errorf("Enter with nothing suggested: %d %v", i, err)
	}
	if i, err := p.Pick("q", []string{"a", "b"}, 1); err != nil || i != 1 {
		t.Errorf("Enter: %d %v", i, err)
	}
	if yes, err := p.Confirm("q"); err != nil || yes {
		t.Errorf("%v %v", yes, err)
	}
	for _, want := range []string{"or 0 for none [0]: ", "or 0 for none [2]: ", "Type y or n."} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in %q", want, out.String())
		}
	}
}

// When MusicBrainz can't be reached, it isn't asked again for every album.
func TestIDFilesOffline(t *testing.T) {
	root := idLibrary(t)
	makeFiles(t, root, "Bjork/Post/01 Army of Me.mp3")
	f := &countingFinder{err: fmt.Errorf("%w (no such host)", musicbrainz.ErrUnreachable)}
	orig := idfileEnv
	t.Cleanup(func() { idfileEnv = orig })
	idfileEnv.finder = func() idfile.Finder { return f }
	out, err := idRun(t, []string{root}, idfileFlags{source: "musicbrainz"}, "")
	if err == nil || !strings.Contains(err.Error(), "can't be reached") || f.n != 1 || !strings.Contains(out, "before stopping") {
		t.Errorf("%d searches, %v\n%s", f.n, err, out)
	}
	drv := fakeDrive(t, 1<<30)
	f.n = 0
	out, err = addRun(t, []string{root}, addFlags{to: drv, yes: true, idFiles: "musicbrainz"}, "")
	if err != nil || f.n != 1 || strings.Count(out, "can't be reached") != 1 || !strings.Contains(out, "and the rest have id files from their tags") {
		t.Errorf("%d searches, %v\n%s", f.n, err, out)
	}
}

// --yes asks nothing, even at a terminal.
func TestAddYesAsksNothing(t *testing.T) {
	lib, p := addLibrary(t)
	fakeEnv(t, p)
	drv := fakeDrive(t, 1<<30)
	useFinder(t, &fakeFinder{search: []musicbrainz.Candidate{{ID: "x", Title: "Other", Artist: "Dido", Tracks: 3, Discs: []int{3}}}})
	addEnv.interactive = func(io.Reader) bool { return true }
	out, err := addRun(t, []string{lib}, addFlags{to: drv, yes: true, idFiles: "musicbrainz"}, "")
	if err != nil || strings.Contains(out, "Which release") || !strings.Contains(out, "its id file is from its tags") {
		t.Errorf("%v\n%s", err, out)
	}
}

func TestIDFileJB7Message(t *testing.T) {
	root := idLibrary(t)
	makeFiles(t, root, "hardfi/music/A   B/x.mp3")
	_, err := idRun(t, []string{root}, idfileFlags{source: "tags"}, "")
	if err == nil || !strings.Contains(err.Error(), "Make id files in your music library") || strings.Contains(err.Error(), "Shrink") {
		t.Errorf("%v", err)
	}
}

type countingFinder struct {
	fakeFinder
	n   int
	err error
}

func (c *countingFinder) Search(context.Context, string, string) ([]musicbrainz.Candidate, error) {
	c.n++
	return nil, c.err
}

func TestIDFileAskFlag(t *testing.T) {
	root := idLibrary(t)
	useFinder(t, &fakeFinder{
		search:   []musicbrainz.Candidate{{ID: "r", Title: "No Angel", Artist: "Dido", Tracks: 3, Discs: []int{3}}},
		releases: map[string]musicbrainz.Release{"r": noAngel},
	})
	dido := filepath.Join(root, "Dido")
	if _, err := idRun(t, []string{dido}, idfileFlags{source: "tags", ask: true}, ""); err == nil || !strings.Contains(err.Error(), "--source musicbrainz") {
		t.Errorf("%v", err)
	}
	if _, err := idRun(t, []string{dido}, idfileFlags{source: "musicbrainz", ask: true}, ""); err == nil || !strings.Contains(err.Error(), "terminal") {
		t.Errorf("%v", err)
	}
	addEnv.interactive = func(io.Reader) bool { return true }
	out, err := idRun(t, []string{dido}, idfileFlags{source: "musicbrainz", ask: true, dryRun: true}, "\n")
	if err != nil || !strings.Contains(out, "Which release is") || !strings.Contains(out, "[1]: ") || !strings.Contains(out, "| Downtempo") {
		t.Errorf("%v\n%s", err, out)
	}
}

// An id file that no longer fits the album is pointed out.
func TestIDFileStale(t *testing.T) {
	root := idLibrary(t)
	if err := os.WriteFile(filepath.Join(root, "Dido", "No Angel", "id"), []byte("Dido / No Angel\r\r\n\r\r\n\r\r\nOne\r\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := idRun(t, []string{filepath.Join(root, "Dido")}, idfileFlags{source: "tags"}, "")
	if err != nil || !strings.Contains(out, "brennan add won't use it: it has 4 lines, and the album needs 6") {
		t.Errorf("%v\n%s", err, out)
	}
}

// A folder of several discs: its id file isn't called kept, as add won't use it.
func TestIDFileDiscsWithIDFile(t *testing.T) {
	root := idLibrary(t)
	if err := os.WriteFile(filepath.Join(root, "Abba", "Gold", "id"), []byte("Abba / Gold\r\r\n\r\r\n\r\r\nSOS\r\r\nWaterloo\r\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := idRun(t, []string{filepath.Join(root, "Abba")}, idfileFlags{source: "tags"}, "")
	if err != nil || strings.Contains(out, "kept") || !strings.Contains(out, "holds 2 discs in one folder, so brennan add won't use it") {
		t.Errorf("%v\n%s", err, out)
	}
}

func TestDescribe(t *testing.T) {
	r := idfile.Result{Source: idfile.FromMusicBrainz, Release: musicbrainz.Release{Title: "T", Artist: "A"}}
	for year, want := range map[string]string{"": "MusicBrainz (T, A), with the year and genre from its tags",
		"1999": "MusicBrainz (T, A, 1999), with the genre from its tags"} {
		r.Release.Year = year
		if got := pipeline.Describe(r); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	r.Release.Year, r.Release.Genre = "", "Pop"
	if got := pipeline.Describe(r); got != "MusicBrainz (T, A, Pop), with the year from its tags" {
		t.Error(got)
	}
}

// From macOS or Windows, idfile says add won't copy its files to the JB7 (D55).
func TestIDFileSaysAddWontCopyIt(t *testing.T) {
	t.Cleanup(func() { drive.ShortNamesGetLongEntries = true })
	for _, long := range []bool{true, false} {
		drive.ShortNamesGetLongEntries = long
		if got := idFilesCopied(); got != long {
			t.Errorf("long names %v: copied %v", long, got)
		}
	}
}
