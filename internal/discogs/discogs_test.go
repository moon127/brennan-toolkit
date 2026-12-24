package discogs

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const searchJSON = `{"results":[
 {"id":123,"title":"Dido - No Angel","year":"1999","format":["CD","Album"],"country":"UK"},
 {"id":456,"title":"Untitled","year":"","format":[]}]}`

const releaseJSON = `{"id":123,"title":"Bookends","year":1968,
 "artists":[{"name":"Simon (2)","anv":"","join":"&"},{"name":"Garfunkel*","anv":"","join":""}],
 "genres":["Rock"],"styles":["Folk Rock"],
 "images":[{"type":"secondary","uri":"https://i.discogs.com/b.jpg"},{"type":"primary","uri":"https://i.discogs.com/a.jpg"}],
 "tracklist":[
  {"position":"","type_":"heading","title":"Side One","duration":""},
  {"position":"A1","type_":"track","title":"Bookends Theme","duration":"0:32"},
  {"position":"A2","type_":"track","title":"Save the Life of My Child","duration":"2:49","artists":[{"name":"Guest","anv":"G.","join":""}]},
  {"position":"B1","type_":"track","title":"Fakin' It","duration":"bad"}]}`

const doubleJSON = `{"id":9,"title":"Hits","year":0,"artists":[{"name":"Various","join":""}],"genres":["Pop"],
 "tracklist":[{"position":"1-1","title":"a","duration":"1:00:00"},{"position":"CD2-1","title":"b"},{"position":"2.2","title":"c"},
  {"position":"5-1","title":"d"}]}`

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

func newClient(t *testing.T, h http.HandlerFunc) (*Client, *fakeClock) {
	t.Helper()
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	c := New("secret")
	c.Base = ts.URL
	clock := &fakeClock{t: time.Unix(1000, 0)}
	c.now, c.sleep = clock.now, clock.sleep
	return c, clock
}

func TestSearchAndRelease(t *testing.T) {
	var reqs []*http.Request
	c, clock := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		reqs = append(reqs, r)
		switch r.URL.Path {
		case "/database/search":
			_, _ = w.Write([]byte(searchJSON))
		case "/releases/123":
			_, _ = w.Write([]byte(releaseJSON))
		case "/releases/9":
			_, _ = w.Write([]byte(doubleJSON))
		default:
			http.NotFound(w, r)
		}
	})
	ctx := context.Background()
	cs, err := c.Search(ctx, "Dido", "No Angel")
	if err != nil || len(cs) != 2 {
		t.Fatalf("%+v %v", cs, err)
	}
	if cs[0].String() != "No Angel, Dido, 1999, CD, Album, UK" || cs[1].String() != "Untitled" {
		t.Errorf("%q, %q", cs[0], cs[1])
	}
	q := reqs[0].URL.Query()
	if q.Get("artist") != "Dido" || q.Get("release_title") != "No Angel" || q.Get("type") != "release" {
		t.Errorf("query %v", q)
	}
	if reqs[0].Header.Get("Authorization") != "Discogs token=secret" || !strings.HasPrefix(reqs[0].Header.Get("User-Agent"), "BrennanToolkit/") {
		t.Errorf("headers %v", reqs[0].Header)
	}
	if _, err := c.Search(ctx, "", "X"); err != nil || reqs[1].URL.Query().Has("artist") {
		t.Errorf("no artist: %v %v", err, reqs[1].URL)
	}
	r, err := c.Release(ctx, 123)
	if err != nil {
		t.Fatal(err)
	}
	if r.Artist != "Simon & Garfunkel" || r.Year != "1968" || r.Genre != "Folk Rock" || r.Compilation || r.Cover != "https://i.discogs.com/a.jpg" {
		t.Errorf("%+v", r)
	}
	if len(r.Discs) != 1 || len(r.Discs[0]) != 3 {
		t.Fatalf("discs %+v", r.Discs)
	}
	if got := r.Discs[0][1]; got.Number != 2 || got.Artist != "G." || got.Length != 169*time.Second || got.Position != "A2" {
		t.Errorf("track %+v", got)
	}
	if got := r.Discs[0][2]; got.Number != 3 || got.Artist != "Simon & Garfunkel" || got.Length != 0 {
		t.Errorf("side B runs on: %+v", got)
	}
	d, err := c.Release(ctx, 9)
	if err != nil {
		t.Fatal(err)
	}
	if !d.Compilation || d.Year != "" || d.Genre != "Pop" || len(d.Discs) != 3 || len(d.Discs[1]) != 2 || d.Discs[2][0].Disc != 3 ||
		d.Discs[0][0].Length != time.Hour {
		t.Errorf("double %+v", d)
	}
	if _, err := c.Release(ctx, 1); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
	// One request a second.
	for _, s := range clock.slept {
		if s > time.Second {
			t.Errorf("slept %v", s)
		}
	}
	if len(clock.slept) < 4 {
		t.Errorf("not paced: %v", clock.slept)
	}
}

func TestErrors(t *testing.T) {
	ctx := context.Background()
	status := func(code int) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }
	}
	for code, want := range map[int]error{401: ErrBadToken, 403: ErrBadToken, 429: ErrBusy, 503: ErrBusy} {
		c, clock := newClient(t, status(code))
		if _, err := c.Search(ctx, "a", "b"); !errors.Is(err, want) {
			t.Errorf("%d: %v", code, err)
		}
		if errors.Is(want, ErrBusy) && len(clock.slept) < 3 {
			t.Errorf("%d: no back-off %v", code, clock.slept)
		}
	}
	c, _ := newClient(t, status(500))
	if _, err := c.Search(ctx, "a", "b"); err == nil || !strings.Contains(err.Error(), "500") {
		t.Errorf("500: %v", err)
	}
	c, _ = newClient(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{")) })
	if _, err := c.Search(ctx, "a", "b"); err == nil || !strings.Contains(err.Error(), "couldn't be read") {
		t.Errorf("bad JSON: %v", err)
	}
	c, _ = newClient(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(make([]byte, 9<<20)) })
	if _, err := c.Search(ctx, "a", "b"); err == nil || !strings.Contains(err.Error(), "too big") {
		t.Errorf("big: %v", err)
	}
	c.Token = ""
	if _, err := c.Search(ctx, "a", "b"); !errors.Is(err, ErrNoToken) {
		t.Errorf("no token: %v", err)
	}
	c = New("x")
	c.Base = "http://127.0.0.1:1"
	c.Gap = 0
	if _, err := c.Search(ctx, "a", "b"); !errors.Is(err, ErrUnreachable) || strings.Contains(err.Error(), "token") {
		t.Errorf("unreachable: %v", err)
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := c.Search(cctx, "a", "b"); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}

func TestCoverArt(t *testing.T) {
	jpeg := append([]byte{0xff, 0xd8, 0xff, 0xe0}, make([]byte, 50)...)
	c, _ := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/a.jpg":
			_, _ = w.Write(jpeg)
		case "/a.png":
			_, _ = w.Write(append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 50)...))
		default:
			_, _ = w.Write([]byte("<html>"))
		}
	})
	ctx := context.Background()
	if b, ext, err := c.CoverArt(ctx, c.Base+"/a.jpg"); err != nil || ext != ".jpg" || len(b) != len(jpeg) {
		t.Errorf("jpg %q %v", ext, err)
	}
	if _, ext, err := c.CoverArt(ctx, c.Base+"/a.png"); err != nil || ext != ".png" {
		t.Errorf("png %q %v", ext, err)
	}
	if _, _, err := c.CoverArt(ctx, c.Base+"/x"); err == nil {
		t.Error("not a picture")
	}
	// The token never goes elsewhere.
	for _, u := range []string{"https://evil.example/a.jpg", "http://i.discogs.com/a.jpg", "https://discogs.com.evil/a.jpg", "::"} {
		if _, _, err := c.CoverArt(ctx, u); err == nil || !strings.Contains(err.Error(), "isn't Discogs's") {
			t.Errorf("%s: %v", u, err)
		}
	}
}

// The token goes to the API alone: not with its pictures, and never over a
// redirect to plain http.
func TestTokenOnlyToTheAPI(t *testing.T) {
	jpeg := append([]byte{0xff, 0xd8, 0xff, 0xe0}, make([]byte, 50)...)
	var gotAuth []string
	c, _ := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotAuth = append(gotAuth, r.Header.Get("Authorization"))
		_, _ = w.Write(jpeg)
	})
	img := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = append(gotAuth, "image:"+r.Header.Get("Authorization"))
		_, _ = w.Write(jpeg)
	}))
	t.Cleanup(img.Close)
	ctx := context.Background()
	if _, _, err := c.CoverArt(ctx, c.Base+"/a.jpg"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.fetch(ctx, img.URL+"/i.jpg", MaxCover); err != nil {
		t.Fatal(err)
	}
	if strings.Join(gotAuth, ",") != "Discogs token=secret,image:" {
		t.Errorf("%q", gotAuth)
	}
	// https to http is refused.
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("reached over plain http") }))
	t.Cleanup(plain.Close)
	tls := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL+"/x", http.StatusFound)
	}))
	t.Cleanup(tls.Close)
	hc := tls.Client()
	hc.CheckRedirect = noDowngrade
	c.HTTP, c.Base = hc, tls.URL
	if _, err := c.fetch(ctx, tls.URL+"/database/search", 1<<20); err == nil || !strings.Contains(err.Error(), "unencrypted") {
		t.Errorf("%v", err)
	}
	if err := noDowngrade(nil, make([]*http.Request, 10)); err == nil {
		t.Error("ten redirects followed")
	}
}

func TestHelpers(t *testing.T) {
	for in, want := range map[string]string{"Simon (2)": "Simon", "Garfunkel*": "Garfunkel", " Dido ": "Dido", "Area (51) Band": "Area (51) Band"} {
		if got := Name(in); got != want {
			t.Errorf("Name(%q) = %q", in, got)
		}
	}
	for in, want := range map[string]int{"A1": 1, "2-5": 2, "CD3-1": 3, "Disc 2-1": 2, "1.4": 1, "": 1, "100-1": 1} {
		if got := disc(in); got != want {
			t.Errorf("disc(%q) = %d", in, got)
		}
	}
	for in, want := range map[string]time.Duration{"3:45": 225 * time.Second, "1:00:01": time.Hour + time.Second, "": 0, "3": 0, "a:b": 0, "-1:00": 0} {
		if got := duration(in); got != want {
			t.Errorf("duration(%q) = %v", in, got)
		}
	}
	if got := credit([]artist{{Name: "A", Join: ","}, {Name: "B", Join: "and"}, {Name: "C"}}); got != "A, B and C" {
		t.Errorf("credit %q", got)
	}
}
