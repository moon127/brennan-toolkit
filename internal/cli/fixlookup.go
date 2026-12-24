package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/moon127/brennan-toolkit/internal/discogs"
	"github.com/moon127/brennan-toolkit/internal/fix"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/musicbrainz"
	"github.com/moon127/brennan-toolkit/internal/settings"
)

// The lookup sources, for --lookup.
const (
	lookupMusicBrainz = "musicbrainz"
	lookupDiscogs     = "discogs"
)

// discogsTokenVar is the environment variable a Discogs token can come from,
// ahead of the settings.
const discogsTokenVar = "BRENNAN_DISCOGS_TOKEN"

// lookupEnv is what lookups touch outside the process, replaceable in tests.
var lookupEnv = struct {
	// service is the lookup service for a source.
	service func(source string) (fix.Service, error)
	// coverDir is where looked-up covers are kept.
	coverDir func() (string, error)
}{
	service: func(source string) (fix.Service, error) {
		if source == lookupMusicBrainz {
			return fix.MusicBrainz{Client: musicbrainz.New()}, nil
		}
		token, from := discogsToken()
		switch {
		case token == "":
			return nil, errors.New("looking up on Discogs needs your Discogs personal access token " +
				"(make one at discogs.com/settings/developers), in the " + discogsTokenVar + " environment variable")
		case !settings.ValidToken(token):
			return nil, fmt.Errorf("the Discogs token in %s isn't one: a token is only letters and digits (no quotes or spaces)", from)
		}
		return tokenSource{fix.Discogs{Client: discogs.New(token)}, from}, nil
	},
	coverDir: func() (string, error) {
		st, err := settings.Default()
		if err != nil {
			return "", err
		}
		return filepath.Join(st.Dir, "Fix covers"), nil
	},
}

// discogsToken is the Discogs token, from the environment or else the
// settings, and where it came from, in words.
func discogsToken() (token, from string) {
	if t := strings.TrimSpace(os.Getenv(discogsTokenVar)); t != "" {
		return t, discogsTokenVar
	}
	if st, err := settings.Default(); err == nil {
		if s, err := st.Load(); err == nil && s.Fix.DiscogsToken != "" {
			return s.Fix.DiscogsToken, "the settings"
		}
	}
	return "", ""
}

// tokenSource is Discogs, knowing where its token came from, for errors.
type tokenSource struct {
	fix.Discogs
	from string
}

func (t tokenSource) tokenFrom() string { return t.from }

// lookupLimit is how many of a search's releases are fetched, per album.
const lookupLimit = 5

// A lookup's result for an album, for the report and JSON.
const (
	lookupFound       = "found"
	lookupNotSure     = "not-sure"
	lookupNotFound    = "not-found"
	lookupNotLookedUp = "not-looked-up"
	lookupFailed      = "failed"
)

// lookupNote is how an album's lookup went, unless it gave proposals with
// nothing to add.
type lookupNote struct {
	Result string
	Why    string // in words, for the report
}

// lookupResult is what lookUp found.
type lookupResult struct {
	props   []fix.Proposal
	notes   map[*library.Album]lookupNote
	stopped string // why the lookups stopped part way, if they did
}

// stops: an error that will come back for every album (the service can't be
// reached, is busy, or refuses the token), so the lookups stop.
func stops(err error) bool {
	for _, e := range []error{musicbrainz.ErrUnreachable, musicbrainz.ErrBusy, discogs.ErrUnreachable, discogs.ErrBusy, discogs.ErrBadToken, discogs.ErrNoToken} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

// plainLookupError is the client's own sentence for err, without the system's
// details (addresses, Go's wording).
func plainLookupError(err error) string {
	for _, e := range []error{musicbrainz.ErrUnreachable, musicbrainz.ErrBusy, musicbrainz.ErrNotFound,
		discogs.ErrUnreachable, discogs.ErrBusy, discogs.ErrNotFound} {
		if errors.Is(err, e) {
			return e.Error()
		}
	}
	return err.Error()
}

// lookUp looks up each album that has problems. Releases sure to be the
// album give proposals; the rest get a note. A service that stops answering
// ends the lookups (the run goes on); a token it refuses is an error. Covers
// are fetched only if covers is set (when they'll be used: --apply).
func lookUp(ctx context.Context, lk lookupService, albums []*library.Album, covers bool, stderr io.Writer) (lookupResult, error) {
	res := lookupResult{notes: map[*library.Album]lookupNote{}}
	if len(albums) == 0 {
		return res, nil
	}
	s, dir := lk.s, lk.covers
	say := func(format string, a ...any) { _, _ = fmt.Fprintf(stderr, format, a...) }
	name := s.Source().Label()
	minutes := (len(albums)*(lookupLimit+2) + 59) / 60
	say("Looking up %s on %s: up to about %s, as it's asked a question a second.\n", plural(len(albums), "album"), name, plural(minutes, "minute"))
	for i, a := range albums {
		if i > 0 && i%10 == 0 {
			say("  %d of %d looked up…\n", i, len(albums))
		}
		if a.Title == library.UnknownAlbum {
			res.notes[a] = lookupNote{lookupNotLookedUp, "Not looked up: it has no album title to look up"}
			continue
		}
		ms, err := fix.Lookup(ctx, s, a, lookupLimit)
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		switch {
		case errors.Is(err, discogs.ErrBadToken), errors.Is(err, discogs.ErrNoToken):
			from := "the settings"
			if ts, ok := s.(interface{ tokenFrom() string }); ok {
				from = ts.tokenFrom()
			}
			return res, fmt.Errorf("Discogs didn't accept the token in %s: check it's your personal access token, "+ //nolint:staticcheck // a name starts it
				"with no quotes or spaces (discogs.com/settings/developers)", from)
		case stops(err):
			n := len(albums) - i
			res.stopped = fmt.Sprintf("%s, so %s %s looked up", plainLookupError(err), plural(n, "album"),
				map[bool]string{true: "wasn't", false: "weren't"}[n == 1])
			for _, rest := range albums[i:] {
				res.notes[rest] = lookupNote{lookupNotLookedUp, "Not looked up"}
			}
			say("%s.\n", res.stopped)
			return res, nil
		case err != nil:
			res.notes[a] = lookupNote{lookupFailed, fmt.Sprintf("Couldn't be looked up on %s: %s", name, plainLookupError(err))}
			continue
		case len(ms) == 0:
			res.notes[a] = lookupNote{lookupNotFound, "Not found on " + name}
			continue
		}
		m := ms[0]
		if !m.Sure {
			res.notes[a] = lookupNote{lookupNotSure, fmt.Sprintf("Found on %s, but not sure it's this one, so nothing is proposed: %s (%s)", name, m.Release.Title, m.Why)}
			continue
		}
		res.notes[a] = lookupNote{lookupFound, ""}
		cover := ""
		if covers {
			if cover, err = fix.SaveCover(ctx, s, m.Release, dir); err != nil {
				if ctx.Err() != nil {
					return res, ctx.Err()
				}
				cover = ""
				res.notes[a] = lookupNote{lookupFound, fmt.Sprintf("%s's cover art couldn't be fetched (%s)", name, plainLookupError(err))}
			}
		}
		res.props = append(res.props, fix.FromRelease(a, m, cover)...)
	}
	return res, nil
}

// lookupService is a lookup service and where its covers go, made before
// anything is read, so a missing token is said at once.
type lookupService struct {
	s      fix.Service
	covers string
}

func newLookupService(source string) (lookupService, error) {
	s, err := lookupEnv.service(source)
	if err != nil {
		return lookupService{}, err
	}
	dir, err := lookupEnv.coverDir()
	if err != nil {
		return lookupService{}, err
	}
	return lookupService{s, dir}, nil
}

// withProblems is the albums with problems, in order.
func withProblems(ps []fix.Problem) []*library.Album {
	var out []*library.Album
	seen := map[*library.Album]bool{}
	for _, p := range ps {
		if !seen[p.Album] {
			seen[p.Album] = true
			out = append(out, p.Album)
		}
	}
	return out
}
