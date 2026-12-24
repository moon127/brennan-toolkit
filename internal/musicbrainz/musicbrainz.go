// Package musicbrainz looks albums up in MusicBrainz (ID-4, ID-5, ID-7, D34),
// for a player's album details: the artist, title, year, genre and track
// titles. It keeps to MusicBrainz's rules for clients: one request a second at
// most, a User-Agent naming the app, its version and where to find it, and a
// wait and retry when the server says it's busy.
package musicbrainz

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/moon127/brennan-toolkit/internal/version"
)

// VariousArtists is MusicBrainz's own artist for compilations.
const VariousArtists = "89ad4ac3-39f7-470e-963a-56509c546377"

// Client asks MusicBrainz. The zero value isn't usable: use New.
type Client struct {
	HTTP      *http.Client
	Base      string // the web service's address, ending /ws/2
	CoverBase string // the Cover Art Archive's address; "" is coverartarchive.org
	UserAgent string
	// Gap is the least time between requests (MusicBrainz asks for 1 s).
	Gap time.Duration
	// Retries is how many times a busy answer (503) is retried.
	Retries int
	// OnBusy, if set, is called once a request has been refused as busy
	// three times, so a person can be told it's still trying.
	OnBusy func()

	mu     sync.Mutex
	last   time.Time
	now    func() time.Time
	sleep  func(context.Context, time.Duration) error
	jitter func() time.Duration // nil: up to half a second, at random
}

// New is a client for musicbrainz.org.
func New() *Client {
	return &Client{
		HTTP:      &http.Client{Timeout: 30 * time.Second},
		Base:      "https://musicbrainz.org/ws/2",
		UserAgent: "BrennanToolkit/" + version.Version + " ( https://github.com/moon127/brennan-toolkit )",
		// A little over the second MusicBrainz asks for, as requests sent a
		// second apart can arrive closer than that.
		Gap:     1100 * time.Millisecond,
		Retries: 10,
	}
}

// ErrBusy is MusicBrainz still busy after the retries.
var ErrBusy = errors.New("MusicBrainz is busy: try again in a few minutes")

// ErrUnreachable is MusicBrainz not answering at all: no internet connection,
// or something in the way.
var ErrUnreachable = errors.New("MusicBrainz can't be reached (is the computer online?)")

// maxWait is the longest a busy MusicBrainz is waited for, at a time.
const maxWait = time.Minute

// maxBackoff is the longest wait between tries, unless MusicBrainz asks for
// longer. When it's busy as a whole it turns requests away at random (it says
// "Retry-After: 1"), so trying again soon does as well as waiting long.
const maxBackoff = 5 * time.Second

// ErrNotFound is an ID MusicBrainz doesn't know.
var ErrNotFound = errors.New("not found on MusicBrainz")

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// wait keeps requests at least Gap apart, across goroutines.
func (c *Client) wait(ctx context.Context) error {
	now, sleep := c.now, c.sleep
	if now == nil {
		now = time.Now
	}
	if sleep == nil {
		sleep = sleepCtx
	}
	c.mu.Lock()
	next := c.last.Add(c.Gap)
	t := now()
	if next.After(t) {
		c.last = next
	} else {
		c.last = t
	}
	c.mu.Unlock()
	return sleep(ctx, next.Sub(t))
}

// spread is a short random wait added to each back-off.
func (c *Client) spread() time.Duration {
	if c.jitter != nil {
		return c.jitter()
	}
	return rand.N(500 * time.Millisecond)
}

// get fetches path (with query) as JSON into v.
func (c *Client) get(ctx context.Context, path string, q url.Values, v any) error {
	q.Set("fmt", "json")
	u := c.Base + path + "?" + q.Encode()
	sleep := c.sleep
	if sleep == nil {
		sleep = sleepCtx
	}
	for attempt := 0; ; attempt++ {
		if err := c.wait(ctx); err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", c.UserAgent)
		req.Header.Set("Accept", "application/json")
		resp, err := c.HTTP.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			// The cause, without the request's URL.
			var uerr *url.Error
			if errors.As(err, &uerr) {
				err = uerr.Err
			}
			return fmt.Errorf("%w (%w)", ErrUnreachable, err)
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		_ = resp.Body.Close()
		if err != nil {
			return fmt.Errorf("reading MusicBrainz's answer: %w", err)
		}
		switch resp.StatusCode {
		case http.StatusOK:
			if err := json.Unmarshal(body, v); err != nil {
				return fmt.Errorf("MusicBrainz's answer couldn't be read: %w", err)
			}
			return nil
		case http.StatusNotFound:
			return ErrNotFound
		case http.StatusServiceUnavailable, http.StatusBadGateway, http.StatusTooManyRequests:
			if attempt >= c.Retries {
				return ErrBusy
			}
			// Back off 1, 2, 4, then 5 seconds (about 45 in all), with up to
			// half a second more at random so many clients don't come back
			// together, or longer if Retry-After asks (giving up if that's
			// over a minute).
			if attempt == 2 && c.OnBusy != nil {
				c.OnBusy()
			}
			d := min(time.Duration(1<<attempt)*time.Second, maxBackoff) + c.spread()
			if ra := resp.Header.Get("Retry-After"); ra != "" {
				var want time.Duration
				if s, err := strconv.Atoi(ra); err == nil && s >= 0 {
					want = time.Duration(s) * time.Second
				} else if t, err := http.ParseTime(ra); err == nil {
					want = time.Until(t)
				}
				if want > maxWait {
					return ErrBusy
				}
				d = max(d, want)
			}
			if err := sleep(ctx, d); err != nil {
				return err
			}
		default:
			return fmt.Errorf("MusicBrainz answered %s", resp.Status)
		}
	}
}

// Candidate is a release offered for an album: enough to choose by.
type Candidate struct {
	ID, Title, Artist string
	Year              string // "" if unknown
	Format            string // "CD", "12\" Vinyl", "CD/DVD"…
	Tracks            int    // all discs together
	Discs             []int  // track count of each disc
	Score             int    // search relevance, 0–100; 0 when browsed
	Group             string // its release group (the album all its editions share); "" when browsed
	Various           bool   // credited to Various Artists
}

// String: "No Angel, Dido, 2000, CD, 13 tracks".
func (c Candidate) String() string {
	parts := []string{c.Title}
	if c.Artist != "" {
		parts = append(parts, c.Artist)
	}
	for _, s := range []string{c.Year, c.Format} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	tracks := fmt.Sprintf("%d tracks", c.Tracks)
	if c.Tracks == 1 {
		tracks = "1 track"
	}
	if len(c.Discs) > 1 {
		tracks += fmt.Sprintf(" on %d discs", len(c.Discs))
	}
	return strings.Join(append(parts, tracks), ", ")
}

type credit []struct {
	Name       string `json:"name"`
	JoinPhrase string `json:"joinphrase"`
	Artist     struct {
		ID string `json:"id"`
	} `json:"artist"`
}

// name is the credit as written: "Simon & Garfunkel", "Dido feat. X".
func (c credit) name() string {
	var b strings.Builder
	for _, a := range c {
		b.WriteString(a.Name + a.JoinPhrase)
	}
	return strings.TrimSpace(b.String())
}

func (c credit) various() bool {
	return len(c) > 0 && c[0].Artist.ID == VariousArtists
}

type medium struct {
	Position   int    `json:"position"`
	Format     string `json:"format"`
	TrackCount int    `json:"track-count"`
	Tracks     []struct {
		Position int    `json:"position"`
		Title    string `json:"title"`
		Length   int64  `json:"length"` // milliseconds; 0 if unknown
		Credit   credit `json:"artist-credit"`
	} `json:"tracks"`
}

type release struct {
	ID     string   `json:"id"`
	Title  string   `json:"title"`
	Date   string   `json:"date"`
	Score  int      `json:"score"`
	Credit credit   `json:"artist-credit"`
	Media  []medium `json:"media"`
	Tags   []count  `json:"tags"`
	Genres []count  `json:"genres"`
	Art    struct {
		Front bool `json:"front"`
	} `json:"cover-art-archive"`
	Group struct {
		ID           string  `json:"id"`
		FirstRelease string  `json:"first-release-date"`
		Tags         []count `json:"tags"`
		Genres       []count `json:"genres"`
	} `json:"release-group"`
}

type count struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func year(date string) string {
	if len(date) >= 4 {
		if _, err := strconv.Atoi(date[:4]); err == nil {
			return date[:4]
		}
	}
	return ""
}

func (r release) candidate() Candidate {
	c := Candidate{ID: r.ID, Title: r.Title, Artist: r.Credit.name(), Year: year(r.Date), Score: r.Score,
		Group: r.Group.ID, Various: r.Credit.various()}
	var formats []string
	for _, m := range r.Media {
		if m.Format != "" && !slices.Contains(formats, m.Format) {
			formats = append(formats, m.Format)
		}
		c.Tracks += m.TrackCount
		c.Discs = append(c.Discs, m.TrackCount)
	}
	c.Format = strings.Join(formats, "/")
	return c
}

// quote makes s safe inside a Lucene phrase: MusicBrainz's search syntax.
func quote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return `"` + r.Replace(s) + `"`
}

// Search finds releases by an artist with a title, best first.
func (c *Client) Search(ctx context.Context, artist, title string) ([]Candidate, error) {
	q := "release:" + quote(title)
	if artist != "" {
		q += " AND artist:" + quote(artist)
	}
	var out struct {
		Releases []release `json:"releases"`
	}
	if err := c.get(ctx, "/release/", url.Values{"query": {q}, "limit": {"25"}}, &out); err != nil {
		return nil, err
	}
	cs := make([]Candidate, 0, len(out.Releases))
	for _, r := range out.Releases {
		cs = append(cs, r.candidate())
	}
	return cs, nil
}

// Artist is an artist found by name.
type Artist struct {
	ID, Name       string
	Disambiguation string // "English singer‐songwriter"
	Country        string
}

// String: "Dido (English singer‐songwriter, GB)".
func (a Artist) String() string {
	var more []string
	for _, s := range []string{a.Disambiguation, a.Country} {
		if s != "" {
			more = append(more, s)
		}
	}
	if len(more) == 0 {
		return a.Name
	}
	return a.Name + " (" + strings.Join(more, ", ") + ")"
}

// Artists finds artists by name, best first.
func (c *Client) Artists(ctx context.Context, name string) ([]Artist, error) {
	var out struct {
		Artists []struct {
			ID             string `json:"id"`
			Name           string `json:"name"`
			Disambiguation string `json:"disambiguation"`
			Country        string `json:"country"`
		} `json:"artists"`
	}
	if err := c.get(ctx, "/artist/", url.Values{"query": {"artist:" + quote(name)}, "limit": {"15"}}, &out); err != nil {
		return nil, err
	}
	as := make([]Artist, 0, len(out.Artists))
	for _, a := range out.Artists {
		as = append(as, Artist{ID: a.ID, Name: a.Name, Disambiguation: a.Disambiguation, Country: a.Country})
	}
	return as, nil
}

// maxAlbums is the most of an artist's releases Albums lists.
const maxAlbums = 300

// Albums lists an artist's album and EP releases (up to maxAlbums), oldest
// first, those with no year last.
func (c *Client) Albums(ctx context.Context, artistID string) ([]Candidate, error) {
	var cs []Candidate
	for len(cs) < maxAlbums {
		var out struct {
			Count    int       `json:"release-count"`
			Releases []release `json:"releases"`
		}
		q := url.Values{"artist": {artistID}, "type": {"album|ep"}, "inc": {"media"}, "limit": {"100"},
			"offset": {strconv.Itoa(len(cs))}}
		if err := c.get(ctx, "/release", q, &out); err != nil {
			return nil, err
		}
		for _, r := range out.Releases {
			cs = append(cs, r.candidate())
		}
		if len(out.Releases) == 0 || len(cs) >= out.Count {
			break
		}
	}
	slices.SortStableFunc(cs, func(a, b Candidate) int {
		switch {
		case a.Year == b.Year:
			return 0
		case a.Year == "":
			return 1
		case b.Year == "":
			return -1
		}
		return strings.Compare(a.Year, b.Year)
	})
	return cs, nil
}

// Track is one track of a release.
type Track struct {
	Number int    // its position on its disc, from 1
	Artist string // the track's own artist credit
	Title  string
	Length time.Duration // 0 if unknown
}

// Release is a release's details, for an album's info file.
type Release struct {
	ID, Title, Artist string
	Year              string // the album's first release, else this release's; "" if unknown
	Genre             string // "" if none
	Compilation       bool   // credited to Various Artists, or with tracks by several artists
	Discs             [][]Track
	FrontCover        bool // the Cover Art Archive has its front cover (CoverArt)
}

// Release fetches a release's details by its MusicBrainz ID.
func (c *Client) Release(ctx context.Context, id string) (Release, error) {
	var r release
	q := url.Values{"inc": {"recordings artist-credits tags genres release-groups"}}
	if err := c.get(ctx, "/release/"+url.PathEscape(id), q, &r); err != nil {
		return Release{}, err
	}
	out := Release{ID: r.ID, Title: r.Title, Artist: r.Credit.name(), Year: cmpOr(year(r.Group.FirstRelease), year(r.Date)),
		Genre: genre(r.Group.Genres, r.Genres, r.Group.Tags, r.Tags), FrontCover: r.Art.Front}
	artists := map[string]bool{}
	for _, m := range r.Media {
		var disc []Track
		for _, t := range m.Tracks {
			a := t.Credit.name()
			if a == "" {
				a = out.Artist
			}
			artists[a] = true
			disc = append(disc, Track{Number: t.Position, Artist: a, Title: t.Title, Length: time.Duration(t.Length) * time.Millisecond})
		}
		out.Discs = append(out.Discs, disc)
	}
	out.Compilation = r.Credit.various() || len(artists) > 1 && !artists[out.Artist]
	return out, nil
}

// MaxCover is the largest cover art picture fetched: it goes into every
// track, so a bigger one (a scan) is too big.
const MaxCover = 4 << 20

// ErrNoCover is a release the Cover Art Archive has no front cover for.
var ErrNoCover = errors.New("the Cover Art Archive has no front cover for it")

// CoverArt fetches a release's front cover from the Cover Art Archive (the
// 500-pixel version) as a JPEG or PNG, at most MaxCover bytes. It's paced
// with the client's other requests.
func (c *Client) CoverArt(ctx context.Context, id string) (data []byte, ext string, err error) {
	base := c.CoverBase
	if base == "" {
		base = "https://coverartarchive.org"
	}
	if err := c.wait(ctx); err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/release/"+url.PathEscape(id)+"/front-500", nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, "", ctx.Err()
		}
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return nil, "", fmt.Errorf("the Cover Art Archive can't be reached (%w)", err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, "", ErrNoCover
	case resp.StatusCode != http.StatusOK:
		return nil, "", fmt.Errorf("the Cover Art Archive answered %s", resp.Status)
	}
	data, err = io.ReadAll(io.LimitReader(resp.Body, MaxCover+1))
	if err != nil {
		return nil, "", fmt.Errorf("reading the cover art: %w", err)
	}
	if len(data) > MaxCover {
		return nil, "", errors.New("the cover art is too big")
	}
	switch http.DetectContentType(data) {
	case "image/jpeg":
		return data, ".jpg", nil
	case "image/png":
		return data, ".png", nil
	}
	return nil, "", errors.New("the cover art isn't a JPEG or PNG picture")
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// notGenres are tags that say something other than the genre (ID-5).
var notGenres = map[string]bool{
	"various": true, "misc": true, "various artists": true, "album": true, "compilation": true,
	"soundtrack": true, "live": true, "remix": true, "bootleg": true, "user defined": true,
}

// genre picks the album's genre (ID-5): from the first list that has one, the
// name with the most votes (ties broken alphabetically), leaving out tags that
// aren't genres and names that aren't plain ASCII, with its first letter
// capitalised: "Downtempo", "Dream pop". MusicBrainz's genres are curated, so
// they come before its free-form tags.
func genre(lists ...[]count) string {
	for _, l := range lists {
		var best count
		for _, c := range l {
			name := strings.TrimSpace(c.Name)
			if name == "" || notGenres[strings.ToLower(name)] || strings.IndexFunc(name, func(r rune) bool {
				return r > unicode.MaxASCII || !unicode.IsPrint(r)
			}) >= 0 {
				continue
			}
			if c.Count > best.Count || c.Count == best.Count && (best.Name == "" || name < best.Name) {
				best = count{name, c.Count}
			}
		}
		if best.Name != "" {
			return strings.ToUpper(best.Name[:1]) + best.Name[1:]
		}
	}
	return ""
}
