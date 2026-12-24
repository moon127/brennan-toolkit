// Package discogs looks releases up on Discogs (FX-3), which is strong on
// vinyl pressings. It needs the user's personal access token (made in their
// Discogs account's developer settings), sent only to Discogs and never shown
// or logged. It keeps to Discogs's rules: a User-Agent naming the app, and at
// most one request a second (Discogs allows 60 a minute with a token), with a
// wait and retry when it says too many.
package discogs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/moon127/brennan-toolkit/internal/version"
)

// Client asks Discogs. Use New.
type Client struct {
	HTTP      *http.Client
	Base      string // the API's address
	Token     string // the user's personal access token
	UserAgent string
	Gap       time.Duration // the least time between requests
	Retries   int           // how many times "too many requests" is retried

	mu    sync.Mutex
	last  time.Time
	now   func() time.Time
	sleep func(context.Context, time.Duration) error
}

// New is a client for api.discogs.com with the user's token.
func New(token string) *Client {
	return &Client{
		HTTP:      &http.Client{Timeout: 30 * time.Second, CheckRedirect: noDowngrade},
		Base:      "https://api.discogs.com",
		Token:     token,
		UserAgent: "BrennanToolkit/" + version.Version + " +https://github.com/moon127/brennan-toolkit",
		Gap:       time.Second,
		Retries:   3,
	}
}

// Errors.
var (
	ErrNoToken     = errors.New("Discogs needs your personal access token: add it in the settings")  //nolint:staticcheck // a name starts it
	ErrBadToken    = errors.New("Discogs didn't accept your access token: check it in the settings") //nolint:staticcheck // a name starts it
	ErrBusy        = errors.New("Discogs is busy: try again in a few minutes")                       //nolint:staticcheck // a name starts it
	ErrUnreachable = errors.New("Discogs can't be reached (is the computer online?)")                //nolint:staticcheck // a name starts it
	ErrNotFound    = errors.New("not found on Discogs")
)

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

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

// fetch gets a URL with the token, retrying when Discogs says too many.
func (c *Client) fetch(ctx context.Context, u string, limit int64) ([]byte, error) {
	if c.Token == "" {
		return nil, ErrNoToken
	}
	sleep := c.sleep
	if sleep == nil {
		sleep = sleepCtx
	}
	for attempt := 0; ; attempt++ {
		if err := c.wait(ctx); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", c.UserAgent)
		if strings.HasPrefix(u, c.Base+"/") { // the token goes to the API alone
			req.Header.Set("Authorization", "Discogs token="+c.Token)
		}
		resp, err := c.HTTP.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			// The cause alone: the URL could carry nothing secret, but keep
			// messages short.
			var uerr *url.Error
			if errors.As(err, &uerr) {
				err = uerr.Err
			}
			return nil, fmt.Errorf("%w (%w)", ErrUnreachable, err)
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		_ = resp.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("reading Discogs's answer: %w", err)
		}
		if int64(len(body)) > limit {
			return nil, errors.New("Discogs's answer is too big") //nolint:staticcheck // a name starts it
		}
		switch resp.StatusCode {
		case http.StatusOK:
			return body, nil
		case http.StatusUnauthorized, http.StatusForbidden:
			return nil, ErrBadToken
		case http.StatusNotFound:
			return nil, ErrNotFound
		case http.StatusTooManyRequests, http.StatusServiceUnavailable, http.StatusBadGateway:
			if attempt >= c.Retries {
				return nil, ErrBusy
			}
			if err := sleep(ctx, time.Duration(5<<attempt)*time.Second); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("Discogs answered %s", resp.Status) //nolint:staticcheck // a name starts it
		}
	}
}

func (c *Client) get(ctx context.Context, path string, q url.Values, v any) error {
	u := c.Base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	body, err := c.fetch(ctx, u, 8<<20)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("Discogs's answer couldn't be read: %w", err) //nolint:staticcheck // a name starts it
	}
	return nil
}

// Candidate is a release found by a search.
type Candidate struct {
	ID            int
	Title, Artist string
	Year          string // "" if unknown
	Format        string // "Vinyl, LP, Album"
	Country       string
}

// String: "No Angel, Dido, 1999, CD, Album, UK".
func (c Candidate) String() string {
	parts := []string{c.Title}
	for _, s := range []string{c.Artist, c.Year, c.Format, c.Country} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, ", ")
}

// Search finds releases by an artist with a title, best first.
func (c *Client) Search(ctx context.Context, artist, title string) ([]Candidate, error) {
	q := url.Values{"type": {"release"}, "release_title": {title}, "per_page": {"15"}}
	if artist != "" {
		q.Set("artist", artist)
	}
	var out struct {
		Results []struct {
			ID      int      `json:"id"`
			Title   string   `json:"title"` // "Artist - Title"
			Year    string   `json:"year"`
			Format  []string `json:"format"`
			Country string   `json:"country"`
		} `json:"results"`
	}
	if err := c.get(ctx, "/database/search", q, &out); err != nil {
		return nil, err
	}
	cs := make([]Candidate, 0, len(out.Results))
	for _, r := range out.Results {
		a, t, ok := strings.Cut(r.Title, " - ")
		if !ok {
			a, t = "", r.Title
		}
		cs = append(cs, Candidate{ID: r.ID, Title: t, Artist: Name(a), Year: r.Year,
			Format: strings.Join(r.Format, ", "), Country: r.Country})
	}
	return cs, nil
}

// Track is one track of a release.
type Track struct {
	Position string // as Discogs gives it: "3", "A1", "2-5"
	Disc     int    // from the position, else 1
	Number   int    // its place on its disc, counting from 1 (vinyl sides run on)
	Artist   string // the track's own artist, else the release's
	Title    string
	Length   time.Duration // 0 if unknown
}

// Release is a release's details.
type Release struct {
	ID            int
	Title, Artist string
	Year          string
	Genre         string // the first style, else the first genre; "" if none
	Compilation   bool   // credited to Various
	Discs         [][]Track
	Cover         string // the primary image's address, "" if none
}

type artist struct {
	Name string `json:"name"`
	ANV  string `json:"anv"` // the name as credited on this release
	Join string `json:"join"`
}

// credit joins artists as credited: "Simon & Garfunkel".
func credit(as []artist) string {
	var b strings.Builder
	for i, a := range as {
		name := Name(a.Name)
		if a.ANV != "" {
			name = a.ANV
		}
		b.WriteString(name)
		if i < len(as)-1 {
			j := strings.TrimSpace(a.Join)
			switch j {
			case "", ",":
				b.WriteString(j + " ")
			default:
				b.WriteString(" " + j + " ")
			}
		}
	}
	return strings.TrimSpace(b.String())
}

var number = regexp.MustCompile(` \(\d+\)$`)

// Name is an artist's name without Discogs's " (2)" telling namesakes apart,
// and with a trailing "*" (a credited variant) removed.
func Name(s string) string {
	return strings.TrimSuffix(number.ReplaceAllString(strings.TrimSpace(s), ""), "*")
}

// Release fetches a release by its Discogs ID.
func (c *Client) Release(ctx context.Context, id int) (Release, error) {
	var r struct {
		ID        int      `json:"id"`
		Title     string   `json:"title"`
		Year      int      `json:"year"`
		Artists   []artist `json:"artists"`
		Genres    []string `json:"genres"`
		Styles    []string `json:"styles"`
		Tracklist []struct {
			Position string   `json:"position"`
			Type     string   `json:"type_"`
			Title    string   `json:"title"`
			Duration string   `json:"duration"`
			Artists  []artist `json:"artists"`
		} `json:"tracklist"`
		Images []struct {
			Type string `json:"type"`
			URI  string `json:"uri"`
		} `json:"images"`
	}
	if err := c.get(ctx, "/releases/"+strconv.Itoa(id), nil, &r); err != nil {
		return Release{}, err
	}
	out := Release{ID: r.ID, Title: r.Title, Artist: credit(r.Artists)}
	if r.Year > 0 {
		out.Year = strconv.Itoa(r.Year)
	}
	if len(r.Styles) > 0 {
		out.Genre = r.Styles[0]
	} else if len(r.Genres) > 0 {
		out.Genre = r.Genres[0]
	}
	out.Compilation = len(r.Artists) > 0 && strings.EqualFold(Name(r.Artists[0].Name), "Various")
	for _, img := range r.Images {
		if img.Type == "primary" || out.Cover == "" {
			out.Cover = img.URI
		}
		if img.Type == "primary" {
			break
		}
	}
	for _, t := range r.Tracklist {
		if t.Type != "" && t.Type != "track" && t.Type != "index" {
			continue // headings
		}
		d := disc(t.Position)
		for len(out.Discs) < d {
			out.Discs = append(out.Discs, nil)
		}
		a := credit(t.Artists)
		if a == "" {
			a = out.Artist
		}
		out.Discs[d-1] = append(out.Discs[d-1], Track{Position: t.Position, Disc: d, Number: len(out.Discs[d-1]) + 1,
			Artist: a, Title: t.Title, Length: duration(t.Duration)})
	}
	// Drop discs no track named (a position like "3-1" with no disc 1, 2).
	var discs [][]Track
	for _, d := range out.Discs {
		if len(d) > 0 {
			discs = append(discs, d)
		}
	}
	out.Discs = discs
	for i := range out.Discs {
		for j := range out.Discs[i] {
			out.Discs[i][j].Disc = i + 1
		}
	}
	return out, nil
}

var discPosition = regexp.MustCompile(`^(?:CD|DVD|Disc)?\s*(\d+)[-.]\d+`)

// disc reads the disc from a position such as "2-5", "CD2-5" or "2.5"; 1
// otherwise (vinyl sides A to D are one release, numbered on).
func disc(pos string) int {
	if m := discPosition.FindStringSubmatch(strings.TrimSpace(pos)); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil && n >= 1 && n <= 99 {
			return n
		}
	}
	return 1
}

// duration reads "3:45" or "1:02:03".
func duration(s string) time.Duration {
	var total time.Duration
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0
	}
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return 0
		}
		total = total*60 + time.Duration(n)
	}
	return total * time.Second
}

// MaxCover is the largest picture fetched: it goes into every track, so a
// bigger one (a scan) is too big.
const MaxCover = 4 << 20

// noDowngrade refuses a redirect from https to plain http, which would send
// the request (and its token) unencrypted.
func noDowngrade(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("too many redirects")
	}
	if via[0].URL.Scheme == "https" && req.URL.Scheme != "https" {
		return errors.New("the answer redirected to an unencrypted address, which isn't followed")
	}
	return nil
}

// CoverArt fetches a release's picture (Release.Cover), as a JPEG or PNG.
func (c *Client) CoverArt(ctx context.Context, uri string) (data []byte, ext string, err error) {
	// The token goes only to Discogs's own servers.
	u, err := url.Parse(uri)
	discogs := err == nil && u.Scheme == "https" && (u.Host == "discogs.com" || strings.HasSuffix(u.Host, ".discogs.com"))
	if !discogs && !strings.HasPrefix(uri, c.Base+"/") {
		return nil, "", fmt.Errorf("the picture's address %q isn't Discogs's", uri)
	}
	data, err = c.fetch(ctx, uri, MaxCover)
	if err != nil {
		return nil, "", err
	}
	switch http.DetectContentType(data) {
	case "image/jpeg":
		return data, ".jpg", nil
	case "image/png":
		return data, ".png", nil
	}
	return nil, "", errors.New("the picture isn't a JPEG or PNG")
}
