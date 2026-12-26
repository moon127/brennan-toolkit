package fix

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/moon127/brennan-toolkit/internal/discogs"
	"github.com/moon127/brennan-toolkit/internal/idfile"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/musicbrainz"
	"github.com/moon127/brennan-toolkit/internal/tagwrite"
)

// Release is a release as a lookup uses it, from either service.
type Release struct {
	Source        Source
	ID            string
	Title, Artist string
	Year, Genre   string
	Compilation   bool
	Discs         [][]ReleaseTrack
	HasCover      bool
	Picture       string // where the service keeps its picture, if it says (Discogs)
}

// ReleaseTrack is one track of a release.
type ReleaseTrack struct {
	Artist, Title string
	Length        time.Duration // 0 if unknown
}

// Candidate is a release a search found, to choose from.
type Candidate struct {
	ID            string
	Title, Artist string
	Label         string // the release in words, to choose by
	Discs         []int  // tracks per disc, when the search says (MusicBrainz)
	Various       bool
}

// Service is a place to look albums up: MusicBrainz or Discogs.
type Service interface {
	Source() Source
	Search(ctx context.Context, artist, title string) ([]Candidate, error)
	Release(ctx context.Context, id string) (Release, error)
	// CoverArt fetches the release's front cover: its bytes and ".jpg" or ".png".
	CoverArt(ctx context.Context, r Release) ([]byte, string, error)
}

// MusicBrainz is the MusicBrainz service.
type MusicBrainz struct{ Client *musicbrainz.Client }

// Source is FromMusicBrainz.
func (MusicBrainz) Source() Source { return FromMusicBrainz }

// WhenBusy has f called when a request has been turned away as busy a few
// times and is still being tried.
func (m MusicBrainz) WhenBusy(f func()) { m.Client.OnBusy = f }

// Search finds releases.
func (m MusicBrainz) Search(ctx context.Context, artist, title string) ([]Candidate, error) {
	cs, err := m.Client.Search(ctx, artist, title)
	if err != nil {
		return nil, err
	}
	out := make([]Candidate, len(cs))
	for i, c := range cs {
		out[i] = Candidate{ID: c.ID, Title: c.Title, Artist: c.Artist, Label: c.String(), Discs: c.Discs, Various: c.Various}
	}
	return out, nil
}

// Release fetches one.
func (m MusicBrainz) Release(ctx context.Context, id string) (Release, error) {
	r, err := m.Client.Release(ctx, id)
	if err != nil {
		return Release{}, err
	}
	out := Release{Source: FromMusicBrainz, ID: r.ID, Title: r.Title, Artist: r.Artist, Year: r.Year, Genre: r.Genre,
		Compilation: r.Compilation, HasCover: r.FrontCover}
	for _, d := range r.Discs {
		var disc []ReleaseTrack
		for _, t := range d {
			disc = append(disc, ReleaseTrack{Artist: t.Artist, Title: t.Title, Length: t.Length})
		}
		out.Discs = append(out.Discs, disc)
	}
	return out, nil
}

// CoverArt fetches the front cover from the Cover Art Archive.
func (m MusicBrainz) CoverArt(ctx context.Context, r Release) ([]byte, string, error) {
	return m.Client.CoverArt(ctx, r.ID)
}

// Discogs is the Discogs service.
type Discogs struct{ Client *discogs.Client }

// Source is FromDiscogs.
func (Discogs) Source() Source { return FromDiscogs }

// Search finds releases.
func (d Discogs) Search(ctx context.Context, artist, title string) ([]Candidate, error) {
	cs, err := d.Client.Search(ctx, artist, title)
	if err != nil {
		return nil, err
	}
	out := make([]Candidate, len(cs))
	for i, c := range cs {
		out[i] = Candidate{ID: strconv.Itoa(c.ID), Title: c.Title, Artist: c.Artist, Label: c.String(),
			Various: strings.EqualFold(c.Artist, "Various")}
	}
	return out, nil
}

// Release fetches one.
func (d Discogs) Release(ctx context.Context, id string) (Release, error) {
	n, err := strconv.Atoi(id)
	if err != nil {
		return Release{}, fmt.Errorf("%q isn't a Discogs release number", id)
	}
	r, err := d.Client.Release(ctx, n)
	if err != nil {
		return Release{}, err
	}
	out := Release{Source: FromDiscogs, ID: id, Title: r.Title, Artist: r.Artist, Year: r.Year, Genre: r.Genre,
		Compilation: r.Compilation, HasCover: r.Cover != "", Picture: r.Cover}
	for _, disc := range r.Discs {
		var tracks []ReleaseTrack
		for _, t := range disc {
			tracks = append(tracks, ReleaseTrack{Artist: t.Artist, Title: t.Title, Length: t.Length})
		}
		out.Discs = append(out.Discs, tracks)
	}
	return out, nil
}

// CoverArt fetches the release's picture.
func (d Discogs) CoverArt(ctx context.Context, r Release) ([]byte, string, error) {
	if r.Picture == "" {
		return nil, "", errors.New("Discogs has no picture for it")
	}
	return d.Client.CoverArt(ctx, r.Picture)
}

// Match is how well a release fits an album.
type Match struct {
	Release Release
	// Sure: the title, artist and tracks per disc agree, and every track
	// length both know (most of them) is within a few seconds. A sure match may be used
	// without asking; others need a person to choose.
	Sure bool
	// Close: not sure, but the title, artist and tracks per disc agree (only
	// the lengths don't, as for a vinyl rip): its fixes are offered for a
	// person to check, never made unseen.
	Close bool
	Why   string // what fits, or doesn't
	near  int    // how many tracks are the same length
}

// lengthSlack is how far apart a track's lengths may be and still match.
const lengthSlack = 3 * time.Second

// Fit judges how well r fits the album.
func Fit(a *library.Album, r Release) Match {
	m := Match{Release: r}
	parts := lookupParts(a, discLengths(r))
	if parts[0].Disc == 0 && len(r.Discs) != 1 {
		m.Why = fmt.Sprintf("it has %s", count(len(r.Discs), "disc"))
		return m
	}
	known, near := 0, 0
	for i, p := range parts {
		d := discIndex(i, p)
		if d >= len(r.Discs) {
			m.Why = fmt.Sprintf("it has %s, and no disc %d", count(len(r.Discs), "disc"), d+1)
			return m
		}
		disc := r.Discs[d]
		if len(disc) != len(p.Tracks) {
			m.Why = fmt.Sprintf("it has %s where the album has %d", count(len(disc), "track"), len(p.Tracks))
			if len(parts) > 1 || p.Disc > 0 {
				m.Why = fmt.Sprintf("its disc %d has %s where the album's has %d", d+1, count(len(disc), "track"), len(p.Tracks))
			}
			return m
		}
		for j, t := range p.Tracks {
			if disc[j].Length > 0 && t.Info.Duration > 0 {
				known++
				if d := disc[j].Length - t.Info.Duration; d <= lengthSlack && d >= -lengthSlack {
					near++
				}
			}
		}
	}
	names := idfile.Same(r.Title, a.Title) && (a.Compilation && r.Compilation || idfile.Same(r.Artist, a.Artist) || key(r.Artist) == key(a.Artist))
	switch {
	case known == 0:
		m.Why = "the same number of tracks, with no lengths to compare"
	case near == known:
		m.Why = fmt.Sprintf("the same tracks, %d of %d the same length", near, known)
		m.Sure = names && 2*known >= len(a.Tracks)
	case 5*near >= 4*known:
		// Most fit, but a track that doesn't may be another song (a pressing
		// with another running order): a person must look.
		m.Why = fmt.Sprintf("the same tracks, but only %d of %d the same length", near, known)
	default:
		m.Why = fmt.Sprintf("the same number of tracks, but only %d of %d the same length", near, known)
	}
	if !names {
		m.Why += fmt.Sprintf(", but it's %s by %s", quote(r.Title), quote(r.Artist))
	}
	m.Close = names && !m.Sure
	m.near = near
	return m
}

// tracksFit: the release has a disc for each part of the album, with as many
// tracks.
func tracksFit(a *library.Album, r Release) bool {
	for i, p := range lookupParts(a, discLengths(r)) {
		d := discIndex(i, p)
		if d >= len(r.Discs) || len(r.Discs[d]) != len(p.Tracks) {
			return false
		}
	}
	return true
}

// lookupParts is the album's parts, to match against a release with discs
// of these lengths: a record's album in side order is one part (D78), but a
// double LP is often listed as two discs, so it's split to fit them when its
// tracks add up.
func lookupParts(a *library.Album, discs []int) []library.Part {
	parts := a.Parts()
	if len(parts) != 1 || parts[0].Disc != 0 || len(discs) < 2 || slices.ContainsFunc(parts[0].Tracks, func(t *library.Track) bool { return !t.Sided() }) {
		return parts
	}
	tracks, sum := parts[0].Tracks, 0
	for _, n := range discs {
		sum += n
	}
	if sum != len(tracks) {
		return parts
	}
	split := make([]library.Part, len(discs))
	for i, n := range discs {
		split[i] = library.Part{Disc: i + 1, Tracks: tracks[:n]}
		tracks = tracks[n:]
	}
	return split
}

// discLengths is how many tracks each of the release's discs has.
func discLengths(r Release) []int {
	n := make([]int, len(r.Discs))
	for i, d := range r.Discs {
		n[i] = len(d)
	}
	return n
}

// discIndex is which of the release's discs part i is: its disc number's, if
// it has one.
func discIndex(i int, p library.Part) int {
	if p.Disc > 0 {
		return p.Disc - 1
	}
	return i
}

// Lookup finds the album with s: the releases its search offers, each judged
// by Fit, best first. Releases whose tracks per disc can't fit (MusicBrainz
// says in its search) aren't fetched; of the rest, at most limit are, and
// none after the first sure match. A release the search offers but the
// service then can't find (its index lags) is passed over.
func Lookup(ctx context.Context, s Service, a *library.Album, limit int) ([]Match, error) {
	artist := a.Artist
	if a.Compilation {
		artist = ""
	}
	cs, err := s.Search(ctx, artist, a.Title)
	if err != nil {
		return nil, err
	}
	var out []Match
	for _, c := range cs {
		if len(out) >= limit {
			break
		}
		if c.Discs != nil && !discsFit(a, c.Discs) {
			continue
		}
		r, err := s.Release(ctx, c.ID)
		if errors.Is(err, musicbrainz.ErrNotFound) || errors.Is(err, discogs.ErrNotFound) {
			continue
		}
		if err != nil {
			return out, err
		}
		m := Fit(a, r)
		out = append(out, m)
		if m.Sure {
			break
		}
	}
	// Sure first, then close (only the lengths off), then by lengths that fit.
	slices.SortStableFunc(out, func(x, y Match) int {
		if c := boolInt(y.Sure) - boolInt(x.Sure); c != 0 {
			return c
		}
		if c := boolInt(y.Close) - boolInt(x.Close); c != 0 {
			return c
		}
		return y.near - x.near
	})
	return out, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// discsFit: the tracks per disc could be the album's.
func discsFit(a *library.Album, discs []int) bool {
	parts := lookupParts(a, discs)
	if parts[0].Disc == 0 && len(discs) != 1 {
		return false
	}
	for i, p := range parts {
		if d := discIndex(i, p); d >= len(discs) || discs[d] != len(p.Tracks) {
			return false
		}
	}
	return true
}

// FromRelease proposes the album's tags from a release that fits it: one
// proposal filling in what's missing (empty tags, the year, cover art), and
// one changing what differs. Either may be left out when there's nothing to
// do; both are, for a release whose tracks don't fit. cover, if set, is the
// release's picture, saved as a file.
func FromRelease(a *library.Album, m Match, cover string) []Proposal {
	r := m.Release
	if !tracksFit(a, r) {
		return nil
	}
	unsure, why := !m.Sure, m.Why
	if unsure {
		why += ": it may not be this album, so check each change"
	}
	fill := Proposal{Album: a, Kind: LookedUp, Source: r.Source, Cover: cover, Unsure: unsure,
		What: fmt.Sprintf("Fill in what's missing from %s's %s (%s)", r.Source.Label(), quote(r.Title), why)}
	differ := Proposal{Album: a, Kind: LookedUp, Source: r.Source, Replaces: true, Unsure: unsure,
		What: fmt.Sprintf("Change what differs to %s's %s (%s)", r.Source.Label(), quote(r.Title), why)}
	if cover != "" && slices.ContainsFunc(readable(a), func(t *library.Track) bool { return t.Info.HasCover }) {
		fill.Cover = "" // it has art already: don't replace it unasked
		differ.Cover = cover
	}
	albumArtist := r.Artist
	if r.Compilation {
		albumArtist = library.CompilationArtist
	}
	parts := lookupParts(a, discLengths(r))
	for i, p := range parts {
		disc := r.Discs[discIndex(i, p)]
		for j, t := range p.Tracks {
			if t.Err != nil {
				continue
			}
			rt := disc[j]
			want := map[tagwrite.Field]string{
				tagwrite.AlbumArtist: albumArtist, tagwrite.Album: r.Title, tagwrite.Year: r.Year,
				tagwrite.Compilation: map[bool]string{true: "1"}[r.Compilation],
			}
			// A track whose length is clearly another's may be another song:
			// it gets the album's tags, but not this place's title or number.
			if d := rt.Length - t.Info.Duration; rt.Length == 0 || t.Info.Duration == 0 || d <= lengthSlack && d >= -lengthSlack {
				want[tagwrite.Title], want[tagwrite.Artist], want[tagwrite.Track] = rt.Title, rt.Artist, strconv.Itoa(j+1)
			}
			if len(r.Discs) > 1 {
				want[tagwrite.Disc] = strconv.Itoa(discIndex(i, p) + 1)
			}
			if t.Info.Tags.Genre == "" {
				want[tagwrite.Genre] = r.Genre
			}
			if t.Sided() { // its order is the record's sides, and its tags are left as they are (D78)
				delete(want, tagwrite.Track)
				delete(want, tagwrite.Disc)
			}
			for _, f := range tagwrite.Fields() {
				v, ok := want[f]
				if !ok || tagwrite.Valid(f, v) != nil {
					continue
				}
				old := tagwrite.Of(t.Info.Tags, f)
				switch {
				case old == v:
				case old == "" && v != "":
					fill.Changes = append(fill.Changes, TrackChange{Track: t, Field: f, Old: old, New: v})
				case v != "" || f == tagwrite.Compilation:
					differ.Changes = append(differ.Changes, TrackChange{Track: t, Field: f, Old: old, New: v})
				}
			}
		}
	}
	var out []Proposal
	if len(fill.Changes) > 0 || fill.Cover != "" {
		out = append(out, fill)
	}
	if len(differ.Changes) > 0 || differ.Cover != "" {
		out = append(out, differ)
	}
	return out
}

// LookedUp is the kind of a proposal from a lookup: it may fix several
// problems at once (titles, numbers, the year, cover art).
const LookedUp Kind = "looked-up"

// SaveCover fetches the release's cover into dir (made if need be), named by
// its source and ID, and returns the file. One already there is used again.
func SaveCover(ctx context.Context, s Service, r Release, dir string) (string, error) {
	if !r.HasCover {
		return "", nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	base := filepath.Join(dir, string(r.Source)+"-"+safeName(r.ID))
	for _, ext := range []string{".jpg", ".png"} {
		if b, err := os.ReadFile(base + ext); err == nil {
			if t := http.DetectContentType(b); t == "image/jpeg" || t == "image/png" {
				now := time.Now()
				_ = os.Chtimes(base+ext, now, now) // used again: kept as long again (PruneCovers)
				return base + ext, nil
			}
			_ = os.Remove(base + ext) // cut short (a crash as it was saved): fetch it again
		}
	}
	data, ext, err := s.CoverArt(ctx, r)
	if err != nil {
		return "", err
	}
	path := base + ext
	if err := writeSynced(path, data); err != nil {
		return "", err
	}
	return path, nil
}

// CoverAge is how long a looked-up cover is kept after it was last fetched or
// used: long enough for a review left open, then it's only taking space (the
// files it went into have their own copy).
const CoverAge = 30 * 24 * time.Hour

// PruneCovers removes from dir the looked-up covers (as SaveCover names them)
// not fetched or used for CoverAge before now, and says how many. Anything
// else in dir is left alone.
func PruneCovers(dir string, now time.Time) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		name, ext := e.Name(), strings.ToLower(filepath.Ext(e.Name()))
		ours := strings.HasPrefix(name, string(FromMusicBrainz)+"-") || strings.HasPrefix(name, string(FromDiscogs)+"-")
		if !ours || ext != ".jpg" && ext != ".png" || !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil || now.Sub(info.ModTime()) < CoverAge {
			continue
		}
		if os.Remove(filepath.Join(dir, name)) == nil {
			n++
		}
	}
	return n
}

// safeName keeps letters, digits and dashes: an ID made safe as a file name.
func safeName(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '-' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return '_'
	}, s)
}
