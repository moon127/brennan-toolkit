// Package fix finds likely mistakes in a music library's tags (FX-1, FX-2),
// to be corrected once in the master library rather than worked around by
// every device. Checking only reads: it never changes a file.
package fix

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/probe"
)

// Kind names a kind of problem, so a whole kind can be listed or, later,
// fixed at once (FX-4). The values are stable: scripts may read them.
type Kind string

const (
	NoTags             Kind = "no-tags"                // no tags at all: names come only from folders and files
	OneArtistCompiled  Kind = "one-artist-compilation" // marked a compilation, but one artist's
	NoAlbumArtist      Kind = "no-album-artist"        // tracks by several artists, and no album artist
	AlbumTitleDiffers  Kind = "album-title-differs"    // the album's tracks don't agree on its title
	AlbumArtistDiffers Kind = "album-artist-differs"   // ...or on its album artist
	ArtistSpelling     Kind = "artist-spelling"        // an artist spelt more than one way, in the album or the library
	TrackNumbers       Kind = "track-numbers"          // missing, repeated or with gaps
	DiscNumbers        Kind = "disc-numbers"           // missing on some tracks, or not agreeing
	NoYear             Kind = "no-year"
	NoCoverArt         Kind = "no-cover-art"
	NoTitles           Kind = "no-titles" // track titles only in the file names
)

// Kinds lists every kind, in the order problems are reported.
func Kinds() []Kind {
	return []Kind{NoTags, OneArtistCompiled, NoAlbumArtist, AlbumTitleDiffers, AlbumArtistDiffers,
		ArtistSpelling, TrackNumbers, DiscNumbers, NoYear, NoCoverArt, NoTitles}
}

// Label is a kind in words, for headings.
func (k Kind) Label() string {
	switch k {
	case NoTags:
		return "No tags at all"
	case OneArtistCompiled:
		return "Marked as a compilation, but one artist's"
	case NoAlbumArtist:
		return "Several artists, no album artist"
	case AlbumTitleDiffers:
		return "Tracks disagree on the album's title"
	case AlbumArtistDiffers:
		return "Tracks disagree on the album artist"
	case ArtistSpelling:
		return "Artist spelt more than one way"
	case TrackNumbers:
		return "Track numbers missing, repeated or with gaps"
	case DiscNumbers:
		return "Disc numbers missing or disagreeing"
	case NoYear:
		return "No year"
	case NoCoverArt:
		return "No cover art"
	case NoTitles:
		return "Track titles only in the file names"
	case LookedUp:
		return "Looked up online"
	}
	return string(k)
}

// Problem is one likely mistake in one album, and why it's suspect.
type Problem struct {
	Album *library.Album
	Kind  Kind
	Why   string
}

// Check lists the likely problems in lib's albums: by album, in the
// library's order, and within an album in Kinds' order. Tracks ffprobe
// couldn't read are left out of every check.
func Check(lib *library.Library) []Problem {
	spell := spellings(lib)
	var out []Problem
	for _, a := range lib.Albums {
		out = append(out, checkAlbum(a, spell)...)
	}
	return out
}

func checkAlbum(a *library.Album, spell map[string]spelling) []Problem {
	tracks := readable(a)
	if len(tracks) == 0 {
		return nil
	}
	var out []Problem
	add := func(k Kind, format string, args ...any) {
		out = append(out, Problem{Album: a, Kind: k, Why: fmt.Sprintf(format, args...)})
	}
	if !slices.ContainsFunc(tracks, tagged) {
		add(NoTags, "none of its %s has tags: players and devices can only guess the names from the folder and file names", count(len(tracks), "track"))
		return out
	}
	// Artists are told apart by key, so "Dido" and "DIDO" are one artist
	// (spelt two ways, below), not two.
	artists := distinct(tracks, func(t *library.Track) string { return t.Info.Tags.Artist })
	people := distinctBy(artists, key)
	// Filed as a compilation: by its tags, or by a "Various" folder or album
	// artist name, as the scan decided.
	filed := a.Compilation
	// Tracks all by "Various" are a compilation that lost its track artists,
	// not one artist's.
	if filed && len(tracks) > 1 && len(people) == 1 && !slices.Contains(variousKeys, key(people[0])) {
		if compilationTagged(tracks) {
			add(OneArtistCompiled, "it's marked \"part of a compilation\", but every track is by %s, so it's filed under %s instead of the artist", people[0], library.CompilationArtist)
		} else {
			add(OneArtistCompiled, "its folder or album artist says \"Various\", but every track is by %s, so it's filed under %s instead of the artist", people[0], library.CompilationArtist)
		}
	}
	if !filed && len(people) > 1 && slices.ContainsFunc(tracks, func(t *library.Track) bool { return t.Info.Tags.AlbumArtist == "" }) {
		add(NoAlbumArtist, "its tracks are by %s, with no album artist, so it may be split into one album per artist", list(people))
	}
	title := func(t *library.Track) string { return t.Info.Tags.Album }
	if titles := distinct(tracks, title); len(titles) > 1 {
		add(AlbumTitleDiffers, "its tracks give the album as %s", list(titles))
	} else if why := someBlank(tracks, title, "album title"); why != "" {
		add(AlbumTitleDiffers, "%s", why)
	}
	aa := func(t *library.Track) string { return t.Info.Tags.AlbumArtist }
	if aas := distinct(tracks, aa); len(aas) > 1 {
		add(AlbumArtistDiffers, "its tracks give the album artist as %s", list(aas))
	} else if why := someBlank(tracks, aa, "album artist"); why != "" && (filed || len(people) < 2) {
		// (With several artists and no compilation, no-album-artist says it.)
		add(AlbumArtistDiffers, "%s", why)
	}
	// Spellings within the album: its artists and album artists together.
	names := slices.Concat(artists, distinct(tracks, aa))
	names = distinct(tracksOf(names), func(t *library.Track) string { return t.Info.Tags.Artist })
	if s := spelt(names); len(s) > 0 {
		add(ArtistSpelling, "its tracks spell an artist as %s", list(s))
	}
	// ...and against the library. A compilation's track artists count too.
	named := albumArtists(tracks)
	if filed {
		named = slices.Concat(named, artists)
	}
	for _, name := range distinctBy(named, key) {
		// An album using the usual spelling itself was reported above, if at all.
		if s, ok := spell[key(name)]; ok && !slices.ContainsFunc(names, func(n string) bool { return n == s.best }) {
			add(ArtistSpelling, "%q here; %q on %s elsewhere", name, s.best, count(s.uses[s.best], "track"))
		}
	}
	if why := trackNumbers(tracks); why != "" {
		add(TrackNumbers, "%s", why)
	}
	if why := discNumbers(tracks); why != "" {
		add(DiscNumbers, "%s", why)
	}
	if !slices.ContainsFunc(tracks, func(t *library.Track) bool { return t.Info.Tags.Year != 0 }) {
		add(NoYear, "none of its tracks has a year")
	}
	if !slices.ContainsFunc(tracks, func(t *library.Track) bool { return t.Info.HasCover }) {
		why := "none of its tracks has a picture in it"
		if img := folderImage(a.Dir); img != "" {
			why += fmt.Sprintf(" (the folder has %s, which many players and devices don't use)", img)
		}
		add(NoCoverArt, "%s", why)
	}
	if n := countFunc(tracks, func(t *library.Track) bool { return t.Info.Tags.Title == "" }); n == len(tracks) {
		add(NoTitles, "none of its tracks has a title tag, so titles come from the file names")
	} else if n > 0 {
		if n == 1 {
			add(NoTitles, "1 track of %d has no title tag, so its title comes from its file name", len(tracks))
		} else {
			add(NoTitles, "%d tracks of %d have no title tag, so their titles come from the file names", n, len(tracks))
		}
	}
	return out
}

// readable is the album's tracks that ffprobe read.
func readable(a *library.Album) []*library.Track {
	var out []*library.Track
	for _, t := range a.Tracks {
		if t.Err == nil {
			out = append(out, t)
		}
	}
	return out
}

// tagged: the track has any tag the checks read.
func tagged(t *library.Track) bool {
	g := t.Info.Tags
	return g.Title != "" || g.Artist != "" || g.AlbumArtist != "" || g.Album != "" || g.Genre != "" ||
		g.Year != 0 || g.Track != 0 || g.Disc != 0 || g.Compilation
}

// compilationTagged: most of the (readable) tracks are tagged "part of a
// compilation", as the scan decides it from all of them.
func compilationTagged(tracks []*library.Track) bool {
	return 2*countFunc(tracks, func(t *library.Track) bool { return t.Info.Tags.Compilation }) > len(tracks)
}

// distinct is the different non-empty values of a tag, in track order.
func distinct(tracks []*library.Track, get func(*library.Track) string) []string {
	var out []string
	for _, t := range tracks {
		if v := get(t); v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// variousKeys are the keys of the names the scan files as a compilation.
var variousKeys = []string{"various", "variousartists", "va", "compilations"}

// someBlank says how many tracks leave a tag blank when others have it, or "".
func someBlank(tracks []*library.Track, get func(*library.Track) string, what string) string {
	n := countFunc(tracks, func(t *library.Track) bool { return get(t) == "" })
	if n == 0 || n == len(tracks) {
		return ""
	}
	return fmt.Sprintf("%s of %d %s no %s", count(n, "track"), len(tracks), map[bool]string{true: "has", false: "have"}[n == 1], what)
}

// tracksOf wraps names as artist tags, so distinct can drop repeats.
func tracksOf(names []string) []*library.Track {
	out := make([]*library.Track, len(names))
	for i, n := range names {
		out[i] = &library.Track{Info: probe.Info{Tags: probe.Tags{Artist: n}}}
	}
	return out
}

// distinctBy is names with only the first of each key.
func distinctBy(names []string, k func(string) string) []string {
	var out, seen []string
	for _, n := range names {
		if !slices.Contains(seen, k(n)) {
			seen = append(seen, k(n))
			out = append(out, n)
		}
	}
	return out
}

// spelt is the names that share a key with another name.
func spelt(names []string) []string {
	var out []string
	for _, n := range names {
		if slices.ContainsFunc(names, func(m string) bool { return m != n && key(m) == key(n) }) {
			out = append(out, n)
		}
	}
	return out
}

// albumArtists is who the album is by, as its tags name it: the album
// artist, or else the tracks' artists.
func albumArtists(tracks []*library.Track) []string {
	if aas := distinct(tracks, func(t *library.Track) string { return t.Info.Tags.AlbumArtist }); len(aas) > 0 {
		return aas
	}
	return distinct(tracks, func(t *library.Track) string { return t.Info.Tags.Artist })
}

// trackNumbers says what's wrong with the track number tags, disc by disc,
// or "" if nothing is.
func trackNumbers(tracks []*library.Track) string {
	missing := countFunc(tracks, func(t *library.Track) bool { return t.Info.Tags.Track == 0 })
	if missing == len(tracks) {
		if len(tracks) == 1 {
			return ""
		}
		if !slices.ContainsFunc(tracks, func(t *library.Track) bool { return t.Number == 0 }) {
			return "none of its tracks has a track number tag: the play order comes from the numbers in the file names, which other programs may not use"
		}
		return "none of its tracks has a track number, so the play order is a guess"
	}
	var why []string
	if missing > 0 {
		why = append(why, fmt.Sprintf("%s of %d %s no track number", count(missing, "track"), len(tracks), map[bool]string{true: "has", false: "have"}[missing == 1]))
	}
	byDisc := map[int][]int{}
	for _, t := range tracks {
		if n := t.Info.Tags.Track; n != 0 {
			byDisc[discOf(t)] = append(byDisc[discOf(t)], n)
		}
	}
	discs := make([]int, 0, len(byDisc))
	for d := range byDisc {
		discs = append(discs, d)
	}
	slices.Sort(discs)
	for _, d := range discs {
		ns := byDisc[d]
		slices.Sort(ns)
		where := ""
		if d != 0 && len(discs) > 1 {
			where = fmt.Sprintf(" on disc %d", d)
		}
		var rep []string
		for i := 1; i < len(ns); i++ {
			if ns[i] == ns[i-1] && !slices.Contains(rep, fmt.Sprint(ns[i])) {
				rep = append(rep, fmt.Sprint(ns[i]))
			}
		}
		if len(rep) > 0 {
			if len(rep) == 1 {
				why = append(why, fmt.Sprintf("track %s is used more than once%s", rep[0], where))
			} else {
				why = append(why, fmt.Sprintf("tracks %s are each used more than once%s", list(rep), where))
			}
			if len(discs) == 1 && d == 0 {
				why[len(why)-1] += " (disc numbers may be missing)"
			}
		}
		// More missing than there are tracks is a partial album (some songs
		// bought, or ripped), not a tagging slip.
		if gaps := missingNumbers(slices.Compact(ns)); len(gaps) > 0 && len(gaps) < len(ns) {
			why = append(why, fmt.Sprintf("no %s %s%s", map[bool]string{true: "track", false: "tracks"}[len(gaps) == 1], listWith(gaps, "or"), where))
		}
	}
	return strings.Join(why, "; ")
}

// missingNumbers is the numbers from 1 to the highest that ns (sorted,
// without repeats) leaves out.
func missingNumbers(ns []int) []string {
	// A wild number (track 2000000) would make millions: count them first,
	// as more missing than there are tracks isn't reported.
	if len(ns) > 0 && ns[len(ns)-1]-len(ns) >= len(ns) {
		return nil
	}
	var out []string
	next := 1
	for _, n := range ns {
		for ; next < n; next++ {
			out = append(out, fmt.Sprint(next))
		}
		next = n + 1
	}
	return out
}

// discOf is the track's disc: from its tag, or else from a disc folder or a
// "1-01" file name, as the scan read it.
func discOf(t *library.Track) int {
	if t.Info.Tags.Disc != 0 {
		return t.Info.Tags.Disc
	}
	return t.Disc
}

// discNumbers says what's wrong with the disc number tags, or "".
func discNumbers(tracks []*library.Track) string {
	with := countFunc(tracks, func(t *library.Track) bool { return t.Info.Tags.Disc != 0 })
	if with == 0 && slices.ContainsFunc(tracks, func(t *library.Track) bool { return t.Disc != 0 }) {
		return "its tracks are in disc folders (or named like \"1-01\") but have no disc number tags"
	}
	if with > 0 && with < len(tracks) {
		return fmt.Sprintf("%s of %d %s a disc number and the rest don't", count(with, "track"), len(tracks), map[bool]string{true: "has", false: "have"}[with == 1])
	}
	var totals []string
	for _, t := range tracks {
		if n := t.Info.Tags.DiscTotal; n != 0 && !slices.Contains(totals, fmt.Sprint(n)) {
			totals = append(totals, fmt.Sprint(n))
		}
	}
	if len(totals) > 1 {
		return fmt.Sprintf("its tracks give the number of discs as %s", list(totals))
	}
	return ""
}

// folderImage is the name of a picture file in dir, or "": cover, folder
// or front if there is one.
func folderImage(dir string) string {
	entries, _ := os.ReadDir(dir)
	var found []string
	for _, e := range entries {
		switch strings.ToLower(filepath.Ext(e.Name())) {
		case ".jpg", ".jpeg", ".png":
			info, err := e.Info()
			if e.IsDir() || strings.HasPrefix(e.Name(), ".") || err != nil || info.Size() > maxFolderImage || notFront(e.Name()) {
				continue
			}
			found = append(found, e.Name())
		}
	}
	// The usual names for an album's cover first, then any picture.
	for _, name := range []string{"cover", "folder", "front"} {
		for _, f := range found {
			if strings.EqualFold(strings.TrimSuffix(f, filepath.Ext(f)), name) {
				return f
			}
		}
	}
	if len(found) > 0 {
		return found[0]
	}
	return ""
}

// maxFolderImage is the biggest folder picture put into every track: a
// bigger one is a scan, too big to copy into each.
const maxFolderImage = 4 << 20

// notFront: a picture's name says it's another part of the album's art.
func notFront(name string) bool {
	n := strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
	for _, w := range []string{"back", "cd", "disc", "disk", "booklet", "inside", "inlay", "tray", "rear", "label", "spine", "insert"} {
		if strings.Contains(n, w) {
			return true
		}
	}
	return false
}

// spelling is how one artist is spelt across the library.
type spelling struct {
	uses map[string]int // tracks per spelling
	best string         // the most used spelling
}

// spellings finds artists spelt more than one way in lib (case, accents,
// "The", "&" or "and", spaces and punctuation), keyed by key(name).
// Artists spelt only one way are left out.
func spellings(lib *library.Library) map[string]spelling {
	all := map[string]spelling{}
	for _, a := range lib.Albums {
		for _, t := range readable(a) {
			names := []string{t.Info.Tags.Artist}
			if aa := t.Info.Tags.AlbumArtist; aa != "" && aa != t.Info.Tags.Artist {
				names = append(names, aa)
			}
			for _, n := range names {
				if n == "" {
					continue
				}
				k := key(n)
				s := all[k]
				if s.uses == nil {
					s.uses = map[string]int{}
				}
				s.uses[n]++
				all[k] = s
			}
		}
	}
	out := map[string]spelling{}
	for k, s := range all {
		if len(s.uses) < 2 {
			continue
		}
		names := make([]string, 0, len(s.uses))
		for n := range s.uses {
			names = append(names, n)
		}
		// The most used; on a tie, the one with more capitals and accents
		// (more likely typed with care), then the first alphabetically.
		slices.SortFunc(names, func(x, y string) int {
			return cmp.Or(cmp.Compare(s.uses[y], s.uses[x]), cmp.Compare(care(y), care(x)), strings.Compare(x, y))
		})
		s.best = names[0]
		out[k] = s
	}
	return out
}

// care counts a name's capitals and accented letters.
func care(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsUpper(r) || r > unicode.MaxASCII {
			n++
		}
	}
	return n
}

// key is an artist's name reduced to what tells artists apart: lower case,
// no accents, no leading "The", "&" read as "and", and only letters and
// digits.
func key(name string) string {
	s := strings.ToLower(norm.NFKD.String(name))
	if rest := strings.TrimPrefix(s, "the "); strings.TrimSpace(rest) != "the" {
		s = rest // but "The The" keeps both
	}
	var b strings.Builder
	for _, w := range strings.Fields(s) {
		if w == "&" || w == "+" {
			w = "and"
		}
		for _, r := range w {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(r)
			}
		}
	}
	if b.Len() == 0 {
		// A name with no letters or digits ("!!!") is only itself.
		return strings.ToLower(name)
	}
	return b.String()
}

func countFunc(tracks []*library.Track, f func(*library.Track) bool) int {
	n := 0
	for _, t := range tracks {
		if f(t) {
			n++
		}
	}
	return n
}

// count is "1 track" or "3 tracks".
func count(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}

// list is "a", "a and b", or "a, b and c": names quoted, numbers not; up to
// 5 are named, and of more, the first 4, then "N more".
func list(items []string) string { return listWith(items, "and") }

// listWith is list joined with conj ("and" or "or"); a list cut short ends
// "and N more".
func listWith(items []string, conj string) string {
	q := make([]string, len(items))
	for i, s := range items {
		q[i] = s
		if !isNumberish(s) {
			q[i] = fmt.Sprintf("%q", s)
		}
	}
	if len(q) > 5 {
		q = append(q[:4], fmt.Sprintf("%d more", len(items)-4))
		conj = "and"
	}
	if len(q) == 1 {
		return q[0]
	}
	return strings.Join(q[:len(q)-1], ", ") + " " + conj + " " + q[len(q)-1]
}

// isNumberish: a track or disc number, which isn't quoted.
func isNumberish(s string) bool {
	return s != "" && strings.IndexFunc(s, func(r rune) bool { return !unicode.IsDigit(r) }) < 0
}
