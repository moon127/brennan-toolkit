package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/moon127/brennan-toolkit/internal/discogs"
	"github.com/moon127/brennan-toolkit/internal/fix"
	"github.com/moon127/brennan-toolkit/internal/musicbrainz"
	"github.com/moon127/brennan-toolkit/internal/pipeline"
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
				"(make one at discogs.com/settings/developers), in the " + discogsTokenVar + " environment variable, " +
				"or saved in the app (Fix my music, Look albums up online)")
		case !settings.ValidToken(token):
			return nil, fmt.Errorf("the Discogs token in %s isn't one: a token is only letters and digits (no quotes or spaces)", from)
		}
		return fix.Discogs{Client: discogs.New(token)}, nil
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

// newLookupService is the service for source, where its covers go, and
// where a Discogs token came from.
func newLookupService(source string) (pipeline.LookupService, error) {
	s, err := lookupEnv.service(source)
	if err != nil {
		return pipeline.LookupService{}, err
	}
	dir, err := lookupEnv.coverDir()
	if err != nil {
		return pipeline.LookupService{}, err
	}
	lk := pipeline.LookupService{Service: s, Covers: dir}
	if source == lookupDiscogs {
		_, lk.TokenFrom = discogsToken()
	}
	return lk, nil
}
