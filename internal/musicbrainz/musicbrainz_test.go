package musicbrainz

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// server answers from testdata by path, recording each request.
type server struct {
	mu     sync.Mutex
	reqs   []*http.Request
	status []int // answered first, one per request, before the file
	files  map[string]string
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.reqs = append(s.reqs, r)
	var status int
	if len(s.status) > 0 {
		status, s.status = s.status[0], s.status[1:]
	}
	s.mu.Unlock()
	if status != 0 {
		if status == http.StatusServiceUnavailable {
			w.Header().Set("Retry-After", "3") // longer than the first back-off (2 s)
		}
		w.WriteHeader(status)
		return
	}
	name, ok := s.files[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(b)
}

// fakeClock: sleeping moves it on, and is recorded.
type fakeClock struct {
	mu    sync.Mutex
	t     time.Time
	slept []time.Duration
}

func (f *fakeClock) now() time.Time { f.mu.Lock(); defer f.mu.Unlock(); return f.t }

func (f *fakeClock) sleep(ctx context.Context, d time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if d > 0 {
		f.slept = append(f.slept, d)
		f.t = f.t.Add(d)
	}
	return ctx.Err()
}

func client(t *testing.T, s *server) (*Client, *fakeClock) {
	t.Helper()
	ts := httptest.NewServer(s)
	t.Cleanup(ts.Close)
	c := New()
	c.Base = ts.URL + "/ws/2"
	clock := &fakeClock{t: time.Unix(1000, 0)}
	c.now, c.sleep = clock.now, clock.sleep
	c.jitter = func() time.Duration { return 0 }
	return c, clock
}

func TestSearch(t *testing.T) {
	s := &server{files: map[string]string{"/ws/2/release/": "search.json"}}
	c, _ := client(t, s)
	cs, err := c.Search(context.Background(), "Dido", `No "Angel"`)
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 5 || cs[3].Title != "No Angel" || cs[3].Artist != "Dido" || cs[3].Year != "2000" ||
		cs[3].Format != "CD" || cs[3].Tracks != 13 || cs[3].Score != 100 || cs[1].Year != "" {
		t.Errorf("%+v", cs)
	}
	if got := cs[3].String(); got != "No Angel, Dido, 2000, CD, 13 tracks" {
		t.Errorf("String: %s", got)
	}
	q := s.reqs[0].URL.Query()
	if q.Get("query") != `release:"No \"Angel\"" AND artist:"Dido"` || q.Get("fmt") != "json" {
		t.Errorf("query %v", q)
	}
	if ua := s.reqs[0].Header.Get("User-Agent"); !strings.HasPrefix(ua, "BrennanToolkit/") ||
		!strings.Contains(ua, "https://github.com/moon127/brennan-toolkit") {
		t.Errorf("User-Agent %q", ua)
	}
	// Without an artist, only the title is searched.
	if _, err := c.Search(context.Background(), "", "X"); err != nil || s.reqs[1].URL.Query().Get("query") != `release:"X"` {
		t.Errorf("%v %v", err, s.reqs[1].URL.Query())
	}
}

func TestCandidateString(t *testing.T) {
	for c, want := range map[*Candidate]string{
		{Title: "A", Tracks: 1}: "A, 1 track",
		{Title: "A", Artist: "B", Year: "1999", Format: "CD/DVD", Tracks: 30, Discs: []int{20, 10}}: "A, B, 1999, CD/DVD, 30 tracks on 2 discs",
	} {
		if got := c.String(); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

func TestRelease(t *testing.T) {
	s := &server{files: map[string]string{
		"/ws/2/release/f1422fec": "release.json", "/ws/2/release/va": "various.json"}}
	c, _ := client(t, s)
	r, err := c.Release(context.Background(), "f1422fec")
	if err != nil {
		t.Fatal(err)
	}
	if r.Title != "No Angel" || r.Artist != "Dido" || r.Year != "1999" || r.Genre != "Downtempo" || r.Compilation ||
		len(r.Discs) != 1 || len(r.Discs[0]) != 13 || r.Discs[0][0] != (Track{Number: 1, Artist: "Dido", Title: "Here With Me", Length: 4 * time.Minute}) ||
		r.Discs[0][12].Length != 0 || !r.FrontCover {
		t.Errorf("%+v", r)
	}
	if inc := s.reqs[0].URL.Query().Get("inc"); inc != "recordings artist-credits tags genres release-groups" {
		t.Errorf("inc %q", inc)
	}
	va, err := c.Release(context.Background(), "va")
	if err != nil {
		t.Fatal(err)
	}
	if !va.Compilation || va.FrontCover || len(va.Discs) != 2 || va.Discs[0][0].Artist != "Britney Spears" || va.Artist != "Various Artists" {
		t.Errorf("%+v", va)
	}
	if _, err := c.Release(context.Background(), "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
}

func TestArtistsAndAlbums(t *testing.T) {
	s := &server{files: map[string]string{"/ws/2/artist/": "artists.json", "/ws/2/release": "browse.json"}}
	c, _ := client(t, s)
	as, err := c.Artists(context.Background(), "Dido")
	if err != nil {
		t.Fatal(err)
	}
	if len(as) != 4 || as[0].String() != "Dido (English singer‐songwriter, GB)" || as[3].String() != "Dido (DraMatiQue)" {
		t.Errorf("%+v", as)
	}
	if (Artist{Name: "X"}).String() != "X" {
		t.Error("plain artist")
	}
	cs, err := c.Albums(context.Background(), as[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) == 0 || cs[0].Year > cs[len(cs)-1].Year {
		t.Errorf("not oldest first: %+v", cs)
	}
	q := s.reqs[1].URL.Query()
	if q.Get("artist") != as[0].ID || q.Get("type") != "album|ep" || q.Get("inc") != "media" || q.Get("offset") != "0" {
		t.Errorf("browse %v", q)
	}
}

// Requests are kept a second apart, and a busy server is waited for.
func TestPacingAndBackoff(t *testing.T) {
	s := &server{files: map[string]string{"/ws/2/artist/": "artists.json"}, status: []int{503, 502, 0}}
	c, clock := client(t, s)
	if _, err := c.Artists(context.Background(), "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Artists(context.Background(), "b"); err != nil {
		t.Fatal(err)
	}
	// 503 with Retry-After 3; 502 backs off 2 s; each request 1.1 s after the last.
	want := []time.Duration{3 * time.Second, 2 * time.Second, 1100 * time.Millisecond}
	if len(clock.slept) != len(want) {
		t.Fatalf("slept %v", clock.slept)
	}
	for i := range want {
		if clock.slept[i] != want[i] {
			t.Errorf("slept %v, want %v", clock.slept, want)
		}
	}
	// Still busy after the retries.
	s.status = []int{503, 503, 503, 503, 503}
	c.Retries = 2
	if _, err := c.Artists(context.Background(), "c"); !errors.Is(err, ErrBusy) {
		t.Errorf("busy: %v", err)
	}
	// The waits grow to 5 s and no further, with a little at random; after
	// the third refusal, OnBusy says it's still trying, once.
	s.status = []int{502, 502, 502, 502, 502, 502, 502}
	c.Retries = 6
	clock.slept = nil
	busyCalls := 0
	c.OnBusy = func() { busyCalls++ }
	if _, err := c.Artists(context.Background(), "d"); !errors.Is(err, ErrBusy) {
		t.Errorf("busy: %v", err)
	}
	var backoff []time.Duration
	for _, d := range clock.slept {
		if d%time.Second == 0 && d > 0 { // not the pacing
			backoff = append(backoff, d)
		}
	}
	if fmt.Sprint(backoff) != "[1s 2s 4s 5s 5s 5s]" || busyCalls != 1 {
		t.Errorf("waits %v, %d OnBusy", clock.slept, busyCalls)
	}
	if d := New().spread(); d < 0 || d >= 500*time.Millisecond {
		t.Errorf("spread %v", d)
	}
}

func TestErrors(t *testing.T) {
	s := &server{files: map[string]string{"/ws/2/artist/": "artists.json", "/ws/2/release/": "../../../go.mod"},
		status: []int{500}}
	c, _ := client(t, s)
	if _, err := c.Artists(context.Background(), "a"); err == nil || !strings.Contains(err.Error(), "500") {
		t.Errorf("500: %v", err)
	}
	if _, err := c.Search(context.Background(), "a", "b"); err == nil || !strings.Contains(err.Error(), "couldn't be read") {
		t.Errorf("not JSON: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Artists(ctx, "a"); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
	c.Base = "http://127.0.0.1:1/ws/2"
	if _, err := c.Artists(context.Background(), "a"); !errors.Is(err, ErrUnreachable) || strings.Contains(err.Error(), "ws/2") {
		t.Errorf("unreachable, without the URL: %v", err)
	}
	c.Base = "http://bad host/ws/2"
	if _, err := c.Artists(context.Background(), "a"); err == nil {
		t.Error("bad URL accepted")
	}
}

// The real clock and sleep keep requests apart too.
func TestRealPacing(t *testing.T) {
	s := &server{files: map[string]string{"/ws/2/artist/": "artists.json"}}
	ts := httptest.NewServer(s)
	defer ts.Close()
	c := New()
	c.Base, c.Gap = ts.URL+"/ws/2", 50*time.Millisecond
	start := time.Now()
	for range 3 {
		if _, err := c.Artists(context.Background(), "a"); err != nil {
			t.Fatal(err)
		}
	}
	if d := time.Since(start); d < 100*time.Millisecond {
		t.Errorf("3 requests in %v", d)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := sleepCtx(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
}

func TestGenre(t *testing.T) {
	for _, c := range []struct {
		lists [][]count
		want  string
	}{
		{[][]count{{{"pop", 6}, {"downtempo", 6}, {"dream pop", 3}}}, "Downtempo"},
		{[][]count{nil, {{"dream pop", 2}}}, "Dream pop"},
		{[][]count{{{"compilation", 9}, {"Électro", 8}, {"user defined", 7}}, {{"rock", 1}}}, "Rock"},
		{[][]count{{{"1–4 wochen", 3}, {"  ", 9}}}, ""},
		{nil, ""},
	} {
		if got := genre(c.lists...); got != c.want {
			t.Errorf("%v: %q, want %q", c.lists, got, c.want)
		}
	}
	if year("19x9") != "" || year("99") != "" || year("1999-06-01") != "1999" {
		t.Error("year")
	}
}

// An artist with more releases than one page: the next pages are fetched, up
// to maxAlbums; releases with no year go last.
func TestAlbumsPages(t *testing.T) {
	var offsets []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		off := r.URL.Query().Get("offset")
		offsets = append(offsets, off)
		date := `"2001"`
		if off == "0" {
			date = `""`
		}
		var rs []string
		for i := range 100 {
			rs = append(rs, fmt.Sprintf(`{"id":"%s-%d","title":"T","date":%s}`, off, i, date))
		}
		_, _ = fmt.Fprintf(w, `{"release-count":150,"releases":[%s]}`, strings.Join(rs[:min(100, 150-atoi(off))], ","))
	}))
	defer ts.Close()
	c := New()
	c.Base, c.Gap = ts.URL+"/ws/2", 0
	cs, err := c.Albums(context.Background(), "x")
	if err != nil || len(cs) != 150 || strings.Join(offsets, ",") != "0,100" || cs[0].Year != "2001" || cs[149].Year != "" {
		t.Errorf("%d albums, offsets %v, %v", len(cs), offsets, err)
	}
}

func atoi(s string) int {
	n := 0
	_, _ = fmt.Sscan(s, &n)
	return n
}

// A server asking for a long wait isn't asked again sooner: busy at once.
func TestLongRetryAfter(t *testing.T) {
	for _, ra := range []string{"300", time.Now().Add(10 * time.Minute).UTC().Format(http.TimeFormat)} {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Retry-After", ra)
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		c, clock := New(), &fakeClock{t: time.Unix(1000, 0)}
		c.Base, c.now, c.sleep = ts.URL+"/ws/2", clock.now, clock.sleep
		if _, err := c.Artists(context.Background(), "a"); !errors.Is(err, ErrBusy) || len(clock.slept) != 0 {
			t.Errorf("Retry-After %s: %v, slept %v", ra, err, clock.slept)
		}
		ts.Close()
	}
}

// MusicBrainz busy as a whole says "Retry-After: 1": the back-off still grows.
func TestShortRetryAfter(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer ts.Close()
	c, clock := New(), &fakeClock{t: time.Unix(1000, 0)}
	c.Base, c.now, c.sleep = ts.URL+"/ws/2", clock.now, clock.sleep
	if _, err := c.Artists(context.Background(), "a"); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	var total time.Duration
	for _, d := range clock.slept {
		total += d
	}
	if total < 30*time.Second {
		t.Errorf("waited %v in all (%v)", total, clock.slept)
	}
}

func TestCoverArt(t *testing.T) {
	jpeg := append([]byte{0xff, 0xd8, 0xff, 0xe0}, make([]byte, 100)...)
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 100)...)
	var agent string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		agent = r.Header.Get("User-Agent")
		switch r.URL.Path {
		case "/release/jpg/front-500":
			http.Redirect(w, r, "/files/a.jpg", http.StatusTemporaryRedirect) // as archive.org does
		case "/files/a.jpg":
			_, _ = w.Write(jpeg)
		case "/release/png/front-500":
			_, _ = w.Write(png)
		case "/release/text/front-500":
			_, _ = w.Write([]byte("<html>"))
		case "/release/big/front-500":
			_, _ = w.Write(append(jpeg, make([]byte, MaxCover)...))
		case "/release/err/front-500":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	c, _ := client(t, &server{})
	c.CoverBase = ts.URL
	ctx := context.Background()
	if b, ext, err := c.CoverArt(ctx, "jpg"); err != nil || ext != ".jpg" || len(b) != len(jpeg) {
		t.Errorf("jpg: %d %q %v", len(b), ext, err)
	}
	if !strings.HasPrefix(agent, "BrennanToolkit/") {
		t.Errorf("User-Agent %q", agent)
	}
	if _, ext, err := c.CoverArt(ctx, "png"); err != nil || ext != ".png" {
		t.Errorf("png: %q %v", ext, err)
	}
	for id, want := range map[string]string{"none": "no front cover", "text": "isn't a JPEG", "big": "too big", "err": "answered 500"} {
		if _, _, err := c.CoverArt(ctx, id); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", id, err)
		}
	}
	c.CoverBase = "http://127.0.0.1:1"
	if _, _, err := c.CoverArt(ctx, "x"); err == nil || !strings.Contains(err.Error(), "can't be reached") {
		t.Errorf("unreachable: %v", err)
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, _, err := c.CoverArt(cctx, "x"); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}
