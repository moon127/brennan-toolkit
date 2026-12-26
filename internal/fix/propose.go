package fix

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/tagwrite"
)

// Source says where a proposal's values come from.
type Source string

// The sources.
const (
	FromTags        Source = "tags"        // the album's own tags, or the library's
	FromNames       Source = "names"       // folder and file names
	FromMusicBrainz Source = "musicbrainz" // a MusicBrainz release
	FromDiscogs     Source = "discogs"     // a Discogs release
)

// Label is the source in words.
func (s Source) Label() string {
	switch s {
	case FromTags:
		return "your tags"
	case FromNames:
		return "the folder and file names"
	case FromMusicBrainz:
		return "MusicBrainz"
	case FromDiscogs:
		return "Discogs"
	}
	return string(s)
}

// TrackChange is one tag of one track: what it is and what's proposed.
type TrackChange struct {
	Track *library.Track
	Field tagwrite.Field
	Old   string
	New   string
}

// Proposal is a suggested fix for one album's problem (FX-4): changes to its
// tracks' tags, and perhaps new cover art. Nothing is written until it's
// accepted.
type Proposal struct {
	Album   *library.Album
	Kind    Kind
	Source  Source
	What    string // the fix in words
	Changes []TrackChange
	// Cover is a picture file to put in every track, or "".
	Cover string
	// Replaces: it changes tags that are set already (to a looked-up
	// release's), not only filling in empty ones, so a person should see it
	// first.
	Replaces bool
	// Unsure: from a looked-up release that may not be this album (its
	// lengths don't all fit): a person must check it.
	Unsure bool
}

// Fields lists the fields the proposal changes, in tagwrite.Fields order.
func (p Proposal) Fields() []tagwrite.Field {
	var out []tagwrite.Field
	for _, f := range tagwrite.Fields() {
		if slices.ContainsFunc(p.Changes, func(c TrackChange) bool { return c.Field == f }) {
			out = append(out, f)
		}
	}
	return out
}

// Propose suggests fixes, from the library alone, for the problems Check
// found. Problems it can't fix this way (a missing year, gaps in the track
// numbers) get none: a lookup may.
func Propose(lib *library.Library, problems []Problem) []Proposal {
	spell := spellings(lib)
	var out []Proposal
	for _, p := range problems {
		if prop, ok := propose(p, spell); ok {
			out = append(out, prop)
		}
	}
	return out
}

func propose(p Problem, spell map[string]spelling) (Proposal, bool) {
	a := p.Album
	tracks := readable(a)
	prop := Proposal{Album: a, Kind: p.Kind, Source: FromTags}
	change := func(t *library.Track, f tagwrite.Field, v string) {
		if old := tagwrite.Of(t.Info.Tags, f); old != v {
			prop.Changes = append(prop.Changes, TrackChange{Track: t, Field: f, Old: old, New: v})
		}
	}
	switch p.Kind {
	case NoTags:
		prop.Source = FromNames
		prop.What = fmt.Sprintf("Tag it as %s by %s, with titles and numbers from the file names", quote(a.Title), quote(a.Artist))
		for _, t := range tracks {
			if a.Compilation {
				change(t, tagwrite.AlbumArtist, library.CompilationArtist)
				change(t, tagwrite.Compilation, "1")
				change(t, tagwrite.Artist, t.Artist())
			} else {
				change(t, tagwrite.Artist, a.Artist)
				change(t, tagwrite.AlbumArtist, a.Artist)
			}
			change(t, tagwrite.Album, a.Title)
			change(t, tagwrite.Title, t.Title())
			if t.Number > 0 && !t.Sided() { // a record's side order isn't in its names as numbers (D78)
				change(t, tagwrite.Track, strconv.Itoa(t.Number))
			}
			if t.Disc > 0 {
				change(t, tagwrite.Disc, strconv.Itoa(t.Disc))
			}
		}
	case OneArtistCompiled:
		artist := usual(spell, mostCommon(tracks, func(t *library.Track) string { return t.Info.Tags.Artist }))
		prop.What = fmt.Sprintf("Make it an album by %s, not a compilation", quote(artist))
		for _, t := range tracks {
			change(t, tagwrite.Compilation, "")
			change(t, tagwrite.AlbumArtist, artist)
		}
	case NoAlbumArtist:
		main := mostCommon(tracks, func(t *library.Track) string { return t.Info.Tags.Artist })
		n := countFunc(tracks, func(t *library.Track) bool { return key(t.Info.Tags.Artist) == key(main) })
		if 2*n > len(tracks) {
			main = usual(spell, main)
			prop.What = fmt.Sprintf("Set the album artist to %s, who's on most of its tracks", quote(main))
			for _, t := range tracks {
				change(t, tagwrite.AlbumArtist, main)
			}
		} else {
			prop.What = fmt.Sprintf("Mark it as a compilation, with the album artist %s", quote(library.CompilationArtist))
			for _, t := range tracks {
				change(t, tagwrite.Compilation, "1")
				change(t, tagwrite.AlbumArtist, library.CompilationArtist)
			}
		}
	case AlbumTitleDiffers:
		title := mostCommon(tracks, func(t *library.Track) string { return t.Info.Tags.Album })
		prop.What = fmt.Sprintf("Use %s, the title most of its tracks give, on every track", quote(title))
		for _, t := range tracks {
			change(t, tagwrite.Album, title)
		}
	case AlbumArtistDiffers:
		aa := usual(spell, mostCommon(tracks, func(t *library.Track) string { return t.Info.Tags.AlbumArtist }))
		prop.What = fmt.Sprintf("Use %s, the album artist most of its tracks give, on every track", quote(aa))
		for _, t := range tracks {
			change(t, tagwrite.AlbumArtist, aa)
		}
	case ArtistSpelling:
		var pairs []string
		for _, t := range tracks {
			for _, f := range []tagwrite.Field{tagwrite.Artist, tagwrite.AlbumArtist} {
				if v := tagwrite.Of(t.Info.Tags, f); v != "" {
					change(t, f, usual(spell, v))
					if u := usual(spell, v); u != v && !slices.Contains(pairs, v+" → "+u) {
						pairs = append(pairs, v+" → "+u)
					}
				}
			}
		}
		prop.What = "Use each artist's usual spelling: " + strings.Join(pairs, ", ")
	case TrackNumbers:
		// Only numbers the file names give, and only where they don't repeat on
		// a disc: gaps need a lookup.
		prop.Source = FromNames
		prop.What = "Number the tracks from their file names"
		if !uniqueNumbers(tracks) {
			return prop, false
		}
		for _, t := range tracks {
			if t.Info.Tags.Track == 0 && t.Number > 0 {
				change(t, tagwrite.Track, strconv.Itoa(t.Number))
			}
		}
	case DiscNumbers:
		prop.Source = FromNames
		prop.What = "Set the disc numbers from the disc folders or file names"
		for _, t := range tracks {
			if t.Info.Tags.Disc == 0 && t.Disc > 0 {
				change(t, tagwrite.Disc, strconv.Itoa(t.Disc))
			}
		}
	case NoTitles:
		prop.Source = FromNames
		prop.What = "Set the missing titles from the file names"
		for _, t := range tracks {
			if t.Info.Tags.Title == "" {
				change(t, tagwrite.Title, t.Title())
			}
		}
	case NoCoverArt:
		img := folderImage(a.Dir)
		if img == "" {
			return prop, false
		}
		prop.Source = FromNames
		prop.What = fmt.Sprintf("Put %s, the picture in its folder, into every track", quote(img))
		prop.Cover = filepath.Join(a.Dir, img)
		return prop, true
	}
	return prop, len(prop.Changes) > 0
}

// quote puts a name in quotation marks, as it's shown.
func quote(s string) string { return "“" + s + "”" }

// usual is the library's usual spelling of name, or name itself.
func usual(spell map[string]spelling, name string) string {
	if s, ok := spell[key(name)]; ok {
		return s.best
	}
	return name
}

// mostCommon is the non-empty value most tracks give, the first on a tie.
func mostCommon(tracks []*library.Track, get func(*library.Track) string) string {
	values := distinct(tracks, get)
	if len(values) == 0 {
		return ""
	}
	uses := func(v string) int { return countFunc(tracks, func(t *library.Track) bool { return get(t) == v }) }
	return slices.MaxFunc(values, func(a, b string) int { return cmp.Compare(uses(a), uses(b)) })
}

// uniqueNumbers: no two tracks on one disc have the same number, counting
// file-name numbers where a track has no tag.
func uniqueNumbers(tracks []*library.Track) bool {
	seen := map[[2]int]bool{}
	for _, t := range tracks {
		n := cmp.Or(t.Info.Tags.Track, t.Number)
		if n == 0 {
			continue
		}
		k := [2]int{discOf(t), n}
		if seen[k] {
			return false
		}
		seen[k] = true
	}
	return true
}

// Accepted is the file changes for the proposals, keeping only the fields
// keep allows (nil keeps all). A track changed by several proposals gets all
// their changes, the later proposal winning a field both change.
func Accepted(props []Proposal, keep func(p Proposal, f tagwrite.Field) bool) []FileChange {
	var out []FileChange
	at := map[string]int{}
	get := func(t *library.Track, album string) *FileChange {
		i, ok := at[t.Path]
		if !ok {
			i = len(out)
			at[t.Path] = i
			out = append(out, FileChange{Path: t.Path, Album: album})
		}
		return &out[i]
	}
	for _, p := range props {
		for _, c := range p.Changes {
			if keep != nil && !keep(p, c.Field) {
				continue
			}
			fc := get(c.Track, p.Album.Dir)
			fc.Edit.Changes = slices.DeleteFunc(fc.Edit.Changes, func(x tagwrite.Change) bool { return x.Field == c.Field })
			fc.Edit.Changes = append(fc.Edit.Changes, tagwrite.Change{Field: c.Field, Value: c.New})
			if fc.Was == nil {
				fc.Was = map[tagwrite.Field]string{}
			}
			fc.Was[c.Field] = c.Old
		}
		if p.Cover != "" && (keep == nil || keep(p, CoverField)) {
			for _, t := range readable(p.Album) {
				get(t, p.Album.Dir).Edit.Cover = p.Cover
			}
		}
	}
	return out
}

// Overridden counts the tags (a track's field) that two of the proposals
// set to different values: Accepted keeps the later one's.
func Overridden(props []Proposal) int {
	type at struct {
		path  string
		field tagwrite.Field
	}
	set := map[at]string{}
	clash := map[at]bool{}
	for _, p := range props {
		if p.Cover != "" {
			for _, t := range readable(p.Album) {
				k := at{t.Path, CoverField}
				if v, ok := set[k]; ok && v != p.Cover {
					clash[k] = true
				}
				set[k] = p.Cover
			}
		}
		for _, c := range p.Changes {
			k := at{c.Track.Path, c.Field}
			if v, ok := set[k]; ok && v != c.New {
				clash[k] = true
			}
			set[k] = c.New
		}
	}
	return len(clash)
}

// kindFields are the fields fixing each kind of problem may change; nil is
// any. A lookup limited to some kinds (--only) changes only their fields.
var kindFields = map[Kind][]tagwrite.Field{
	OneArtistCompiled:  {tagwrite.Compilation, tagwrite.AlbumArtist},
	NoAlbumArtist:      {tagwrite.AlbumArtist, tagwrite.Compilation},
	AlbumTitleDiffers:  {tagwrite.Album},
	AlbumArtistDiffers: {tagwrite.AlbumArtist},
	ArtistSpelling:     {tagwrite.Artist, tagwrite.AlbumArtist},
	TrackNumbers:       {tagwrite.Track, tagwrite.Disc},
	DiscNumbers:        {tagwrite.Disc},
	NoYear:             {tagwrite.Year},
	NoCoverArt:         {CoverField},
	NoTitles:           {tagwrite.Title},
}

// Limit keeps, of the looked-up proposals, only the changes fixing the
// given kinds of problem (all, if kinds is empty or has no-tags); proposals
// left with nothing are dropped. Others are kept as they are: they come
// from those kinds already.
func Limit(props []Proposal, kinds []Kind) []Proposal {
	if len(kinds) == 0 || slices.Contains(kinds, NoTags) {
		return props
	}
	allowed := map[tagwrite.Field]bool{}
	for _, k := range kinds {
		for _, f := range kindFields[k] {
			allowed[f] = true
		}
	}
	var out []Proposal
	for _, p := range props {
		if p.Kind == LookedUp {
			p.Changes = slices.DeleteFunc(slices.Clone(p.Changes), func(c TrackChange) bool { return !allowed[c.Field] })
			if !allowed[CoverField] {
				p.Cover = ""
			}
			if len(p.Changes) == 0 && p.Cover == "" {
				continue
			}
		}
		out = append(out, p)
	}
	return out
}

// PreferOwnCovers takes the cover out of looked-up proposals for an album
// that has a proposal of its own folder's picture, which is likely the
// better (and the person's own) scan.
func PreferOwnCovers(props []Proposal) []Proposal {
	own := map[*library.Album]bool{}
	for _, p := range props {
		if p.Kind != LookedUp && p.Cover != "" {
			own[p.Album] = true
		}
	}
	var out []Proposal
	for _, p := range props {
		if p.Kind == LookedUp && own[p.Album] && p.Cover != "" {
			p.Cover = ""
			if len(p.Changes) == 0 {
				continue
			}
		}
		out = append(out, p)
	}
	return out
}

// CoverField stands for a proposal's cover art when choosing fields.
const CoverField tagwrite.Field = "cover"
