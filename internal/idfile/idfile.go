// Package idfile works out an album's details for a player's info file (the
// JB7's "id" file, ID-1 to ID-6, D34): from the tracks' own tags, from
// MusicBrainz, or the plain fallback. It gives one device.Info per part of the
// album (one per disc, as each disc is its own folder on the device);
// device.Profile.IDText writes them.
package idfile

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/musicbrainz"
)

// Tags is a part's details from its tracks' tags (ID-3): the album's artist
// and title (with " CDn" for one disc of several), the first year and genre any
// track has, and each track's artist and title (the file name when untagged).
func Tags(a *library.Album, part library.Part) device.Info {
	in := device.Info{Artist: a.Artist, Title: partTitle(a.Title, part.Disc), Compilation: a.Compilation}
	for _, t := range part.Tracks {
		if in.Year == "" && t.Info.Tags.Year > 0 {
			in.Year = strconv.Itoa(t.Info.Tags.Year)
		}
		if in.Genre == "" {
			in.Genre = t.Info.Tags.Genre
		}
		in.Tracks = append(in.Tracks, device.InfoTrack{Artist: t.Artist(), Title: t.Title()})
	}
	return in
}

func partTitle(title string, disc int) string {
	if disc > 0 {
		return title + fmt.Sprintf(" CD%d", disc)
	}
	return title
}

// Fallback is the details to use when MusicBrainz has none the user wants
// (ID-6): the tags, with year 1970 and genre Unknown where the tags have none.
func Fallback(a *library.Album, part library.Part) device.Info {
	in := Tags(a, part)
	if in.Year == "" {
		in.Year = "1970"
	}
	if in.Genre == "" {
		in.Genre = "Unknown"
	}
	return in
}

// FromRelease is each part's details from a MusicBrainz release: its
// artist, title, year and genre (the tags' where MusicBrainz has none), and
// the track titles of the matching disc.
// Tracks are matched by their place in the whole album, so a part with tracks
// left out (copy-protected, say) still gets each track's own title. A part
// whose disc isn't found, or has a different number of tracks from the album,
// or whose order across several discs isn't known, keeps its own track lines
// (so each line still names its file) and is listed in mismatched. Where a
// name from MusicBrainz can't be shown (shows is false: a Japanese name on a
// player that shows plain letters only), the album's own is kept.
func FromRelease(a *library.Album, parts []library.Part, r musicbrainz.Release, shows func(string) bool) (ins []device.Info, mismatched []int) {
	if shows == nil {
		shows = func(string) bool { return true }
	}
	pick := func(mb, own string) string {
		if shows(mb) {
			return mb
		}
		return own
	}
	whole := a.Parts()
	for i, p := range parts {
		tags := Tags(a, p)
		in := device.Info{Artist: pick(r.Artist, a.Artist), Title: partTitle(pick(r.Title, a.Title), p.Disc),
			Year: cmp.Or(r.Year, tags.Year), Genre: cmp.Or(r.Genre, tags.Genre), Compilation: r.Compilation}
		var all []*library.Track // the whole album's tracks for this part, left-out ones too
		for _, w := range whole {
			if w.Disc == p.Disc {
				all = w.Tracks
			}
		}
		tracks, ok := discTracks(p, r.Discs, len(whole), all)
		ok = ok && len(tracks) == len(all)
		var lines []device.InfoTrack
		for _, t := range p.Tracks {
			k := slices.Index(all, t)
			if !ok || k < 0 {
				ok = false
				break
			}
			lines = append(lines, device.InfoTrack{Artist: pick(tracks[k].Artist, t.Artist()), Title: pick(tracks[k].Title, t.Title())})
		}
		if !ok {
			mismatched = append(mismatched, i)
			lines = nil
			for _, t := range p.Tracks {
				lines = append(lines, device.InfoTrack{Artist: t.Artist(), Title: t.Title()})
			}
		}
		in.Tracks = lines
		ins = append(ins, in)
	}
	return ins, mismatched
}

// discTracks: the release's tracks for part p. A folder that is one disc of
// several (Disc > 0) gets that disc; a single-disc folder gets the whole
// release, all discs in turn, but only if its tracks are numbered straight
// through (1, 2, 3…): with numbers starting again on each disc, and no disc
// numbers, the order across discs is a guess.
func discTracks(p library.Part, discs [][]musicbrainz.Track, parts int, all []*library.Track) ([]musicbrainz.Track, bool) {
	if p.Disc > 0 {
		if p.Disc > len(discs) {
			return nil, false
		}
		return discs[p.Disc-1], true
	}
	if parts != 1 {
		return nil, false
	}
	if len(discs) > 1 {
		for i, t := range all {
			if t.Number != i+1 {
				return nil, false
			}
		}
	}
	return slices.Concat(discs...), true
}

// wanted: the release has the whole album's number of tracks: in all, disc
// by disc for several discs, or for a folder that is one disc of several,
// that disc's.
func wanted(c musicbrainz.Candidate, a *library.Album) bool {
	whole := a.Parts()
	if len(whole) == 1 && whole[0].Disc > 0 {
		d := whole[0].Disc
		return d <= len(c.Discs) && c.Discs[d-1] == len(whole[0].Tracks)
	}
	if len(whole) > 1 {
		if len(c.Discs) != len(whole) {
			return false
		}
		for _, w := range whole {
			if w.Disc < 1 || w.Disc > len(c.Discs) || c.Discs[w.Disc-1] != len(w.Tracks) {
				return false
			}
		}
		return true
	}
	return c.Tracks == len(a.Tracks)
}

// placeholder: the library's stand-in for a name it doesn't know, which is no
// use to search for.
func placeholder(s string) bool {
	return s == device.UnknownArtist || s == device.UnknownAlbum
}

// Same reports whether two album titles are the same for matching: case,
// spacing, Unicode forms and typographic quotes and dashes aside.
func Same(a, b string) bool { return fold(a) == fold(b) }

func fold(s string) string {
	s = strings.NewReplacer("‘", "'", "’", "'", "“", `"`, "”", `"`, "‐", "-", "‒", "-", "–", "-", "—", "-",
		"…", "...").Replace(norm.NFKC.String(s))
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), unicode.IsSpace), " ")
}

// Asker asks the user to choose: the CLI's prompt, or the GUI's dialog.
type Asker interface {
	// Pick shows the choices and returns the one chosen, or -1 for none of
	// them. def is the one to suggest, or -1 to suggest none.
	Pick(question string, choices []string, def int) (int, error)
	// Name asks for a name, offering def; "" to stop.
	Name(question, def string) (string, error)
	// Confirm asks a yes-or-no question.
	Confirm(question string) (bool, error)
}

// Source is where details came from.
type Source int

// The sources.
const (
	FromTags Source = iota
	FromMusicBrainz
	FromFallback
	Skipped // the user chose none: no info file
)

// Result is an album's details, one per part (nil when Skipped).
type Result struct {
	Source     Source
	Release    musicbrainz.Release // when FromMusicBrainz
	Infos      []device.Info
	Mismatched []int // parts that kept their own track lines
	Note       string
}

// Finder asks MusicBrainz; *musicbrainz.Client is one.
type Finder interface {
	Search(ctx context.Context, artist, title string) ([]musicbrainz.Candidate, error)
	Artists(ctx context.Context, name string) ([]musicbrainz.Artist, error)
	Albums(ctx context.Context, artistID string) ([]musicbrainz.Candidate, error)
	Release(ctx context.Context, id string) (musicbrainz.Release, error)
}

// Options says how Lookup works for its caller.
type Options struct {
	// Shows reports whether the player can show a name (see FromRelease); nil
	// for all of them.
	Shows func(string) bool
	// Fallback: when nothing is chosen, offer the fallback details (ID-6).
	// Without it, the album is Skipped, for the caller to use its tags.
	Fallback bool
	// Ask: show the releases found even when one is a clear match, to choose
	// another (it needs an Asker).
	Ask bool
}

// Lookup finds the album on MusicBrainz (ID-4). One release with the album's
// title, artist and number of tracks is used straight away, as is the earliest
// of several that are all one album (one release group) with the same discs.
// Otherwise ask (when not nil) picks from the releases found, then from an
// artist's albums, then (with o.Fallback) offers the fallback details;
// declining all of them skips the album. Without ask, an album with no clear
// match is skipped. A MusicBrainz error stops the lookup: the caller says
// what to do. parts are the album's parts being written (tracks may be left
// out of them); the album's own tracks are what a release must match.
func Lookup(ctx context.Context, mb Finder, ask Asker, a *library.Album, parts []library.Part, o Options) (Result, error) {
	artist := a.Artist
	if placeholder(artist) {
		artist = ""
	}
	var cs []musicbrainz.Candidate
	if !placeholder(a.Title) {
		var err error
		if cs, err = mb.Search(ctx, artist, a.Title); err != nil {
			return Result{}, err
		}
	}
	var exact []musicbrainz.Candidate
	for _, c := range cs {
		if Same(c.Title, a.Title) && wanted(c, a) && artist != "" && (Same(c.Artist, artist) || a.Compilation && c.Various) {
			exact = append(exact, c)
		}
	}
	auto, ok := clear(exact)
	if ok && (!o.Ask || ask == nil) {
		return use(ctx, mb, a, parts, auto.ID, o)
	}
	if ask == nil {
		return Result{Source: Skipped, Note: "MusicBrainz has no single match, and there's no one at the keyboard to choose"}, nil
	}
	name := artist
	if a.Compilation {
		name = ""
	}
	title := albumLabel(a, parts)
	if len(cs) > 0 {
		// Releases with the album's title and tracks first, then the rest as
		// MusicBrainz ranked them. Enter takes the first only if it fits.
		fits := func(c musicbrainz.Candidate) bool { return Same(c.Title, a.Title) && wanted(c, a) }
		list := slices.Clone(cs)
		slices.SortStableFunc(list, func(x, y musicbrainz.Candidate) int { return boolInt(!fits(x)) - boolInt(!fits(y)) })
		if ok { // --ask: the release that would have been used comes first
			i := slices.IndexFunc(list, func(c musicbrainz.Candidate) bool { return c.ID == auto.ID })
			list = append([]musicbrainz.Candidate{auto}, slices.Delete(list, i, i+1)...)
		}
		i, err := ask.Pick(fmt.Sprintf("Which release is %s?", title), labels(list), suggest(fits(list[0])))
		if err != nil {
			return Result{}, err
		}
		if i >= 0 {
			return use(ctx, mb, a, parts, list[i].ID, o)
		}
	}
	if r, ok, err := browse(ctx, mb, ask, a, parts, title, name, o); err != nil || ok {
		return r, err
	}
	if !o.Fallback {
		return Result{Source: Skipped, Note: "nothing chosen"}, nil
	}
	yes, err := ask.Confirm(fmt.Sprintf("Nothing chosen for %s. Use its own tags instead "+
		"(with year 1970 and genre Unknown where they have none)?", title))
	if err != nil {
		return Result{}, err
	}
	if yes {
		return fallback(a, parts, "chosen instead of MusicBrainz"), nil
	}
	return Result{Source: Skipped, Note: "nothing chosen"}, nil
}

// browse: search for the artist and choose from their albums.
func browse(ctx context.Context, mb Finder, ask Asker, a *library.Album, parts []library.Part, title, name string, o Options) (Result, bool, error) {
	name, err := ask.Name(fmt.Sprintf("Search MusicBrainz for an artist, to find %s", title), name)
	if err != nil || strings.TrimSpace(name) == "" {
		return Result{}, false, err
	}
	as, err := mb.Artists(ctx, strings.TrimSpace(name))
	if err != nil {
		return Result{}, false, err
	}
	if len(as) == 0 {
		return Result{}, false, nil
	}
	var names []string
	for _, x := range as {
		names = append(names, x.String())
	}
	i, err := ask.Pick("Which artist?", names, 0)
	if err != nil || i < 0 {
		return Result{}, false, err
	}
	cs, err := mb.Albums(ctx, as[i].ID)
	if err != nil || len(cs) == 0 {
		return Result{}, false, err
	}
	// Releases with the album's number of tracks first.
	slices.SortStableFunc(cs, func(x, y musicbrainz.Candidate) int {
		return boolInt(!wanted(x, a)) - boolInt(!wanted(y, a))
	})
	i, err = ask.Pick(fmt.Sprintf("Which of %s's albums is %s?", as[i].Name, title), labels(cs), suggest(wanted(cs[0], a)))
	if err != nil || i < 0 {
		return Result{}, false, err
	}
	r, err := use(ctx, mb, a, parts, cs[i].ID, o)
	return r, err == nil, err
}

// suggest: the first choice when it fits, else none.
func suggest(fits bool) int {
	if fits {
		return 0
	}
	return -1
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// clear: the one release to use without asking, if there is one.
func clear(cs []musicbrainz.Candidate) (musicbrainz.Candidate, bool) {
	if len(cs) == 0 {
		return musicbrainz.Candidate{}, false
	}
	first := cs[0]
	for _, c := range cs[1:] {
		if c.Group == "" || c.Group != first.Group || !slices.Equal(c.Discs, first.Discs) {
			return musicbrainz.Candidate{}, false
		}
		if c.Year != "" && (first.Year == "" || c.Year < first.Year) {
			first = c
		}
	}
	return first, true
}

func use(ctx context.Context, mb Finder, a *library.Album, parts []library.Part, id string, o Options) (Result, error) {
	r, err := mb.Release(ctx, id)
	if err != nil {
		return Result{}, err
	}
	ins, mis := FromRelease(a, parts, r, o.Shows)
	res := Result{Source: FromMusicBrainz, Release: r, Infos: ins, Mismatched: mis}
	if len(mis) > 0 {
		res.Note = "its track titles are the album's own, as MusicBrainz's tracks don't line up with them"
	}
	return res, nil
}

func fallback(a *library.Album, parts []library.Part, note string) Result {
	r := Result{Source: FromFallback, Note: note}
	for _, p := range parts {
		r.Infos = append(r.Infos, Fallback(a, p))
	}
	return r
}

func labels(cs []musicbrainz.Candidate) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.String()
	}
	return out
}

// albumLabel: "Dido   No Angel (13 tracks)".
func albumLabel(a *library.Album, parts []library.Part) string {
	n := 0
	for _, p := range parts {
		n += len(p.Tracks)
	}
	artist := a.Artist
	if a.Compilation {
		artist = library.CompilationArtist
	}
	tracks := fmt.Sprintf("%d tracks", n)
	if n == 1 {
		tracks = "1 track"
	}
	return fmt.Sprintf("%q by %s (%s)", a.Title, artist, tracks)
}

// Exists reports whether the album's folder already has an info file (ID-2).
func Exists(dir string, p device.Profile) bool {
	if p.IDFile == "" {
		return false
	}
	fi, err := os.Lstat(filepath.Join(dir, p.IDFile))
	return err == nil && fi.Mode().IsRegular()
}
