package shrink

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/probe"
)

var (
	wav   = probe.Info{Codec: "pcm_s16le", SampleRate: 44100, Channels: 2, BitsPerSample: 16, Duration: time.Minute}
	alac  = probe.Info{Codec: "alac", SampleRate: 44100, Channels: 2, BitsPerSample: 16, Duration: time.Minute}
	aac   = probe.Info{Codec: "aac", SampleRate: 44100, Channels: 2, Duration: time.Minute}
	mp3   = probe.Info{Codec: "mp3", SampleRate: 44100, Channels: 2, Duration: time.Minute}
	float = probe.Info{Codec: "pcm_f32le", SampleRate: 44100, Channels: 2, BitsPerSample: 32, Duration: time.Minute}
	flac  = probe.Info{Codec: "flac", SampleRate: 44100, Channels: 2, BitsPerSample: 16, Duration: time.Minute}
	tta   = probe.Info{Codec: "tta", SampleRate: 44100, Channels: 2, BitsPerSample: 16, Duration: time.Minute}
)

// lib makes an album folder under root with the named files, each holding
// its own name, and returns the album.
func lib(t *testing.T, root string, files map[string]probe.Info) *library.Album {
	t.Helper()
	dir := filepath.Join(root, "Artist", "Album")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	a := &library.Album{Dir: dir, Artist: "Artist", Title: "Album"}
	names := slices.Sorted(func(yield func(string) bool) {
		for n := range files {
			if !yield(n) {
				return
			}
		}
	})
	for _, n := range names {
		p := filepath.Join(dir, n)
		if err := os.WriteFile(p, []byte(n), 0o644); err != nil {
			t.Fatal(err)
		}
		a.Tracks = append(a.Tracks, &library.Track{Path: p, Name: n, Size: 1000, Info: files[n]})
	}
	return a
}

func names(jobs []Job) string {
	var s []string
	for _, j := range jobs {
		s = append(s, filepath.Base(j.Track.Path)+">"+filepath.Base(j.Out))
	}
	return strings.Join(s, " ")
}

func TestMakeChoosesTracks(t *testing.T) {
	root := t.TempDir()
	a := lib(t, root, map[string]probe.Info{
		"1.wav": wav, "2.m4a": alac, "3.m4a": aac, "4.mp3": mp3, "5.flac": flac, "6.wav": float,
	})
	a.Tracks = append(a.Tracks,
		&library.Track{Path: filepath.Join(a.Dir, "8.m4p"), Name: "8.m4p", Info: aac, Protected: true},
		&library.Track{Path: filepath.Join(a.Dir, "9.m4a"), Name: "9.m4a", Err: errors.New("unreadable")})
	for _, c := range []struct {
		from From
		tg   encode.Target
		jobs string
		left int
	}{
		// FLAC from lossless: not from FLAC itself, nor floating point (left out).
		{FromLossless, encode.Target{Format: encode.FLAC}, "1.wav>1.flac 2.m4a>2.flac", 3},
		// AAC from lossless: the Apple Lossless .m4a would take its own name.
		{FromLossless, encode.Target{Format: encode.AAC}, "1.wav>1.m4a 5.flac>5.m4a 6.wav>6.m4a", 3},
		{FromAAC, encode.Target{Format: encode.MP3}, "3.m4a>3.mp3", 2},
		{FromAll, encode.Target{Format: encode.MP3}, "1.wav>1.mp3 2.m4a>2.mp3 3.m4a>3.mp3 5.flac>5.mp3 6.wav>6.mp3", 2},
		// FLAC never from AAC: said so, as left out.
		{FromAll, encode.Target{Format: encode.FLAC}, "1.wav>1.flac 2.m4a>2.flac", 4},
	} {
		p := Make([]*library.Album{a}, Options{From: c.from, Target: c.tg, Root: root})
		if got := names(p.Jobs); got != c.jobs {
			t.Errorf("%s to %s: %s, want %s", c.from, c.tg, got, c.jobs)
		}
		if len(p.Left) != c.left {
			t.Errorf("%s to %s: left out %+v", c.from, c.tg, p.Left)
		}
	}
	// Kinds, for listing together.
	p := Make([]*library.Album{a}, Options{From: FromAll, Target: encode.Target{Format: encode.FLAC}, Root: root})
	kinds := map[string]LeftKind{}
	for _, l := range p.Left {
		kinds[filepath.Base(l.Path)] = l.Kind
	}
	if kinds["3.m4a"] != LeftAACToFLAC || kinds["8.m4p"] != LeftProtected || kinds["9.m4a"] != LeftOther {
		t.Errorf("kinds %v", kinds)
	}
	// Copying the rest, AAC is copied, not listed as left out too.
	p = Make([]*library.Album{a}, Options{From: FromAll, Target: encode.Target{Format: encode.FLAC}, Root: root, CopyRest: true, Out: t.TempDir()})
	for _, l := range p.Left {
		if l.Kind == LeftAACToFLAC {
			t.Errorf("left out and copied: %v", l)
		}
	}
}

func TestMakeReasons(t *testing.T) {
	root := t.TempDir()
	a := lib(t, root, map[string]probe.Info{"6.wav": float, "7.tta": tta, "2.M4A": alac})
	a.Tracks = append(a.Tracks, &library.Track{Path: filepath.Join(a.Dir, "8.m4p"), Name: "8.m4p", Info: aac, Protected: true})
	p := Make([]*library.Album{a}, Options{From: FromAll, Target: encode.Target{Format: encode.FLAC}, Root: root})
	var got []string
	for _, l := range p.Left {
		got = append(got, filepath.Base(l.Path)+": "+l.Reason)
	}
	want := "6.wav: floating-point or 32-bit audio, which FLAC can't keep exactly|" +
		"7.tta: in a format that can't be converted (tta)|8.m4p: copy-protected, so it can't be converted"
	if strings.Join(got, "|") != want {
		t.Errorf("reasons:\n%s", strings.Join(got, "\n"))
	}
	// Apple Lossless to AAC takes the original's own name: only with Delete,
	// and then exactly its name, whatever the case of its extension.
	p = Make([]*library.Album{a}, Options{From: FromLossless, Target: encode.Target{Format: encode.AAC}, Root: root})
	if len(p.Jobs) != 1 || !strings.Contains(p.Left[0].Reason, "would take its name") {
		t.Errorf("without delete: %s %+v", names(p.Jobs), p.Left)
	}
	p = Make([]*library.Album{a}, Options{From: FromLossless, Target: encode.Target{Format: encode.AAC}, Root: root, Delete: true})
	var replace *Job
	for i := range p.Jobs {
		if p.Jobs[i].Replace {
			replace = &p.Jobs[i]
		}
	}
	if replace == nil || replace.Out != filepath.Join(a.Dir, "2.M4A") {
		t.Errorf("with delete: %+v", p.Jobs)
	}
}

func TestMakeSkipsWhatsThere(t *testing.T) {
	root := t.TempDir()
	a := lib(t, root, map[string]probe.Info{"1.wav": wav, "1.flac": flac, "2.wav": wav, "2.aiff": wav})
	if err := os.WriteFile(filepath.Join(a.Dir, "3.mp3"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	a.Tracks = append(a.Tracks, &library.Track{Path: filepath.Join(a.Dir, "3.wav"), Name: "3.wav", Info: wav})
	// 1.wav's FLAC is there; 2.wav and 2.aiff would both make 2.flac.
	p := Make([]*library.Album{a}, Options{From: FromLossless, Target: encode.Target{Format: encode.FLAC}, Root: root})
	if got := names(p.Jobs); got != "2.aiff>2.flac 3.wav>3.flac" {
		t.Errorf("jobs %s", got)
	}
	if len(p.Done) != 1 || p.Done[0].Name != "1.wav" {
		t.Errorf("done %+v", p.Done)
	}
	if len(p.Left) != 1 || !strings.Contains(p.Left[0].Reason, "same name as 2.aiff's") {
		t.Errorf("left %+v", p.Left)
	}
	// With Delete, an existing FLAC is checked and its original deleted.
	p = Make([]*library.Album{a}, Options{From: FromLossless, Target: encode.Target{Format: encode.FLAC}, Root: root, Delete: true})
	if len(p.Jobs) != 3 || !p.Jobs[0].Verify || p.Jobs[0].Track.Name != "1.wav" || p.Jobs[0].Estimate != 0 {
		t.Errorf("verify job: %+v", p.Jobs)
	}
	// ...but an existing MP3 isn't: it may be the owner's own, at any rate.
	p = Make([]*library.Album{a}, Options{From: FromLossless, Target: encode.Target{Format: encode.MP3}, Root: root, Delete: true})
	for _, j := range p.Jobs {
		if j.Verify || j.Track.Name == "3.wav" {
			t.Errorf("MP3 there: %+v", j)
		}
	}
	if len(p.Done) != 1 || p.Done[0].Name != "3.wav" {
		t.Errorf("done %+v", p.Done)
	}
}

func TestOutPath(t *testing.T) {
	root := filepath.Join("/", "music")
	src := filepath.Join(root, "A", "B", "01 X.wav")
	o := Options{Root: root, Target: encode.Target{Format: encode.FLAC}}
	if got := OutPath(src, o); got != filepath.Join(root, "A", "B", "01 X.flac") {
		t.Errorf("in place: %s", got)
	}
	o.Out = filepath.Join("/", "small")
	if got := OutPath(src, o); got != filepath.Join(o.Out, "A", "B", "01 X.flac") {
		t.Errorf("to Out: %s", got)
	}
	if got := OutPath(filepath.Join("/", "elsewhere", "x.wav"), o); got != filepath.Join(o.Out, "x.flac") {
		t.Errorf("outside Root: %s", got)
	}
	a, b := partial(filepath.Join(root, "x.flac")), partial(filepath.Join(root, "x.flac"))
	if a == b || filepath.Dir(a) != root || !strings.HasPrefix(filepath.Base(a), ".x.flac.") || !strings.HasSuffix(a, partialSuffix) {
		t.Errorf("partial: %s, %s", a, b)
	}
}

// fakeConv writes "converted" to the output, or fails for sources it's told to.
type fakeConv struct {
	mu        sync.Mutex
	encErr    map[string]error
	verifyErr error
	encoded   []string
	verified  []string
	before    func(out string) // runs before writing
}

func (f *fakeConv) Encode(_ context.Context, src string, _ probe.Info, out string, _ encode.Target) (int64, error) {
	f.mu.Lock()
	f.encoded = append(f.encoded, filepath.Base(src))
	f.mu.Unlock()
	if f.before != nil {
		f.before(out)
	}
	if err := f.encErr[filepath.Base(src)]; err != nil {
		return 0, err
	}
	if strings.Contains(filepath.Base(out), "brennan-partial") == false {
		return 0, errors.New("not made under its partial name")
	}
	return 9, os.WriteFile(out, []byte("converted"), 0o644)
}

func (f *fakeConv) Verify(_ context.Context, src string, _ probe.Info, _ string, _ encode.Target) error {
	f.mu.Lock()
	f.verified = append(f.verified, filepath.Base(src))
	f.mu.Unlock()
	return f.verifyErr
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		return "(missing)"
	}
	return string(b)
}

func TestRunInPlace(t *testing.T) {
	root := t.TempDir()
	a := lib(t, root, map[string]probe.Info{"1.wav": wav, "2.wav": wav, "3.wav": wav})
	if err := os.WriteFile(filepath.Join(a.Dir, "._1.wav"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	// A partial copy left by a killed run is removed.
	if err := os.WriteFile(filepath.Join(a.Dir, ".2.flac.dead.brennan-partial"), []byte("half"), 0o644); err != nil {
		t.Fatal(err)
	}
	o := Options{From: FromLossless, Target: encode.Target{Format: encode.FLAC}, Root: root}
	p := Make([]*library.Album{a}, o)
	c := &fakeConv{encErr: map[string]error{"3.wav": errors.New("boom")}}
	var calls int
	rs := Run(context.Background(), c, p.Jobs, o, 2, func(int, Result) { calls++ })
	if calls != 3 || rs[0].Err != nil || rs[1].Err != nil || rs[2].Err == nil || rs[0].Size != 9 || rs[0].Deleted {
		t.Errorf("results %+v", rs)
	}
	for f, want := range map[string]string{
		"1.wav": "1.wav", "1.flac": "converted", "2.flac": "converted", "3.wav": "3.wav", "3.flac": "(missing)",
		"._1.wav": "", ".2.flac.dead.brennan-partial": "(missing)",
	} {
		if got := read(t, filepath.Join(a.Dir, f)); got != want {
			t.Errorf("%s: %q, want %q", f, got, want)
		}
	}
}

func TestRunDeletesOnlyChecked(t *testing.T) {
	root := t.TempDir()
	a := lib(t, root, map[string]probe.Info{"1.wav": wav, "2.wav": wav, "4.wav": wav})
	for _, f := range []string{"._1.wav", "4.flac"} {
		if err := os.WriteFile(filepath.Join(a.Dir, f), []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	o := Options{From: FromLossless, Target: encode.Target{Format: encode.FLAC}, Root: root, Delete: true}
	p := Make([]*library.Album{a}, o)
	c := &fakeConv{encErr: map[string]error{"2.wav": encode.ErrCheck}}
	rs := Run(context.Background(), c, p.Jobs, o, 1, nil)
	// 1: made and deleted; 2: failed, kept; 4: its FLAC there, checked, deleted.
	if !rs[0].Deleted || rs[1].Deleted || rs[1].Err == nil || !rs[2].Deleted || rs[2].Size != 3 {
		t.Errorf("results %+v", rs)
	}
	for f, want := range map[string]string{
		"1.wav": "(missing)", "._1.wav": "(missing)", "1.flac": "converted", "2.wav": "2.wav", "2.flac": "(missing)",
		"4.wav": "(missing)", "4.flac": "old",
	} {
		if got := read(t, filepath.Join(a.Dir, f)); got != want {
			t.Errorf("%s: %q, want %q", f, got, want)
		}
	}
	if !slices.Equal(c.verified, []string{"4.wav"}) {
		t.Errorf("verified %v", c.verified)
	}
	// An existing copy that fails its check keeps its original.
	b := lib(t, t.TempDir(), map[string]probe.Info{"5.wav": wav})
	if err := os.WriteFile(filepath.Join(b.Dir, "5.flac"), []byte("other"), 0o644); err != nil {
		t.Fatal(err)
	}
	o.Root = filepath.Dir(filepath.Dir(b.Dir))
	p = Make([]*library.Album{b}, o)
	rs = Run(context.Background(), &fakeConv{verifyErr: encode.ErrCheck}, p.Jobs, o, 1, nil)
	if rs[0].Err == nil || rs[0].Deleted || read(t, filepath.Join(b.Dir, "5.wav")) != "5.wav" {
		t.Errorf("bad existing copy: %+v", rs)
	}
}

func TestRunReplaces(t *testing.T) {
	root := t.TempDir()
	a := lib(t, root, map[string]probe.Info{"2.m4a": alac})
	o := Options{From: FromLossless, Target: encode.Target{Format: encode.AAC}, Root: root, Delete: true}
	p := Make([]*library.Album{a}, o)
	rs := Run(context.Background(), &fakeConv{}, p.Jobs, o, 1, nil)
	if rs[0].Err != nil || !rs[0].Deleted || read(t, filepath.Join(a.Dir, "2.m4a")) != "converted" {
		t.Errorf("replace: %+v", rs)
	}
	// A failed conversion leaves the original.
	b := lib(t, t.TempDir(), map[string]probe.Info{"2.m4a": alac})
	p = Make([]*library.Album{b}, o)
	rs = Run(context.Background(), &fakeConv{encErr: map[string]error{"2.m4a": errors.New("x")}}, p.Jobs, o, 1, nil)
	if rs[0].Err == nil || rs[0].Deleted || read(t, filepath.Join(b.Dir, "2.m4a")) != "2.m4a" {
		t.Errorf("failed replace: %+v", rs)
	}
}

func TestRunToOut(t *testing.T) {
	root := t.TempDir()
	a := lib(t, root, map[string]probe.Info{"1.wav": wav})
	out := filepath.Join(t.TempDir(), "small")
	o := Options{From: FromLossless, Target: encode.Target{Format: encode.MP3}, Root: root, Out: out}
	p := Make([]*library.Album{a}, o)
	rs := Run(context.Background(), &fakeConv{}, p.Jobs, o, 1, nil)
	if rs[0].Err != nil || read(t, filepath.Join(out, "Artist", "Album", "1.mp3")) != "converted" ||
		read(t, filepath.Join(a.Dir, "1.wav")) != "1.wav" {
		t.Errorf("to out: %+v", rs)
	}
	// A folder that can't be made.
	if err := os.WriteFile(filepath.Join(t.TempDir(), "f"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	o.Out = blocked
	p = Make([]*library.Album{a}, o)
	if rs := Run(context.Background(), &fakeConv{}, p.Jobs, o, 1, nil); rs[0].Err == nil {
		t.Error("made a folder inside a file")
	}
}

func TestRunNameTakenMeanwhile(t *testing.T) {
	root := t.TempDir()
	a := lib(t, root, map[string]probe.Info{"1.wav": wav})
	o := Options{From: FromLossless, Target: encode.Target{Format: encode.FLAC}, Root: root, Delete: true}
	p := Make([]*library.Album{a}, o)
	c := &fakeConv{before: func(string) { _ = os.WriteFile(filepath.Join(a.Dir, "1.flac"), []byte("theirs"), 0o644) }}
	rs := Run(context.Background(), c, p.Jobs, o, 1, nil)
	if !errors.Is(rs[0].Err, ErrAppeared) || rs[0].Deleted || read(t, filepath.Join(a.Dir, "1.flac")) != "theirs" ||
		read(t, filepath.Join(a.Dir, "1.wav")) != "1.wav" || len(partials(t, a.Dir)) > 0 {
		t.Errorf("%+v", rs)
	}
}

func TestRunCancelled(t *testing.T) {
	root := t.TempDir()
	a := lib(t, root, map[string]probe.Info{"1.wav": wav, "2.wav": wav, "3.wav": wav})
	o := Options{From: FromLossless, Target: encode.Target{Format: encode.FLAC}, Root: root, Delete: true}
	p := Make([]*library.Album{a}, o)
	ctx, cancel := context.WithCancel(context.Background())
	c := &fakeConv{before: func(string) { cancel() }}
	rs := Run(ctx, c, p.Jobs, o, 1, nil)
	var stopped int
	for _, r := range rs {
		if errors.Is(r.Err, context.Canceled) {
			stopped++
		}
	}
	if stopped < 2 || len(c.encoded) != 1 {
		t.Errorf("after cancel: %+v, encoded %v", rs, c.encoded)
	}
	for _, f := range []string{"2.wav", "3.wav"} {
		if read(t, filepath.Join(a.Dir, f)) != f {
			t.Errorf("%s touched", f)
		}
	}
}

func TestDeleteFails(t *testing.T) {
	if r := deleted(5, filepath.Join(t.TempDir(), "missing.wav")); !errors.Is(r.Err, ErrNotDeleted) || r.Deleted || r.Size != 5 {
		t.Errorf("%+v", r)
	}
}

// The rarer failures of one job: each leaves the original, and no partial copy.
func TestOneFailures(t *testing.T) {
	o := Options{From: FromLossless, Target: encode.Target{Format: encode.FLAC}, Delete: true}
	setup := func(t *testing.T) (string, *library.Track) {
		dir := t.TempDir()
		src := filepath.Join(dir, "1.wav")
		if err := os.WriteFile(src, []byte("1.wav"), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir, &library.Track{Path: src, Name: "1.wav", Info: wav}
	}
	fullDir := func(t *testing.T, p string) {
		if err := os.MkdirAll(filepath.Join(p, "x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("cancelled before it starts", func(t *testing.T) {
		_, tr := setup(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if r := one(ctx, &fakeConv{}, Job{Track: tr, Out: tr.Path + ".flac"}, o); !errors.Is(r.Err, context.Canceled) {
			t.Errorf("%+v", r)
		}
	})
	t.Run("the checked copy vanishes", func(t *testing.T) {
		dir, tr := setup(t)
		r := one(context.Background(), &fakeConv{}, Job{Track: tr, Out: filepath.Join(dir, "gone.flac"), Verify: true}, o)
		if r.Err == nil || r.Deleted || read(t, tr.Path) != "1.wav" {
			t.Errorf("%+v", r)
		}
	})
	t.Run("a copy that can't take its name", func(t *testing.T) {
		dir, tr := setup(t)
		out := filepath.Join(dir, "1.flac")
		c := &fakeConv{before: func(string) { fullDir(t, out) }} // a folder takes the name meanwhile
		if r := one(context.Background(), c, Job{Track: tr, Out: out}, o); !errors.Is(r.Err, ErrAppeared) || read(t, tr.Path) != "1.wav" {
			t.Errorf("%+v", r)
		}
		// Replacing an original that has become a full folder.
		c = &fakeConv{before: func(string) { _ = os.Remove(tr.Path); fullDir(t, tr.Path) }}
		if r := one(context.Background(), c, Job{Track: tr, Out: tr.Path, Replace: true}, o); r.Err == nil || r.Deleted {
			t.Errorf("replace: %+v", r)
		}
		if m := partials(t, filepath.Dir(tr.Path)); len(m) > 0 {
			t.Errorf("partial copy left: %v", m)
		}
	})
	t.Run("other lossy formats aren't converted", func(t *testing.T) {
		tr := &library.Track{Info: probe.Info{Codec: "vorbis"}}
		if wanted(tr, Options{From: FromAll, Target: encode.Target{Format: encode.MP3}}) {
			t.Error("Ogg Vorbis chosen")
		}
	})
}

func partials(t *testing.T, dir string) []string {
	t.Helper()
	m, err := filepath.Glob(filepath.Join(dir, ".*"+partialSuffix))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestMakeLeavesOutWhatCantBeKept(t *testing.T) {
	root := t.TempDir()
	video := alac
	video.HasVideo = true
	two := wav
	two.AudioStreams = 2
	wv := probe.Info{Codec: "wavpack", SampleRate: 44100, Channels: 2, BitsPerSample: 16, Duration: time.Minute}
	a := lib(t, root, map[string]probe.Info{"clip.mp4": video, "two.wav": two, "hybrid.wv": wv, "plain.wv": wv, "Café.wav": wav})
	if err := os.WriteFile(filepath.Join(a.Dir, "hybrid.wvc"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	// The same name with the accent stored the other way (NFD), as an AIFF.
	nfd := "Cafe\u0301.aiff"
	a.Tracks = append(a.Tracks, &library.Track{Path: filepath.Join(a.Dir, nfd), Name: nfd, Info: wav})
	a.Tracks = append(a.Tracks, &library.Track{Path: filepath.Join(a.Dir, "bad.mp3"), Name: "bad.mp3", Err: errors.New("x")})
	p := Make([]*library.Album{a}, Options{From: FromAll, Target: encode.Target{Format: encode.FLAC}, Root: root})
	if got := names(p.Jobs); got != "Café.wav>Café.flac plain.wv>plain.flac" {
		t.Errorf("jobs: %s", got)
	}
	var got []string
	for _, l := range p.Left {
		got = append(got, filepath.Base(l.Path)+": "+l.Reason)
	}
	want := "clip.mp4: holds video, not only music|" +
		"hybrid.wv: WavPack with a correction file (.wvc), which can't be read with it|" +
		"two.wav: holds more than one audio stream, and only the first would be kept|" +
		nfd + ": its copy would have the same name as Café.wav's"
	if strings.Join(got, "|") != want {
		t.Errorf("left:\n%s", strings.Join(got, "\n"))
	}
}

func TestClearPartials(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{".a.flac.1234.brennan-partial", "keep.flac", ".hidden"} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, ".dir.brennan-partial"), 0o755); err != nil {
		t.Fatal(err)
	}
	clearPartials([]Job{{Out: filepath.Join(dir, "a.flac")}, {Out: filepath.Join(dir, "b.flac")}})
	entries, _ := os.ReadDir(dir)
	var left []string
	for _, e := range entries {
		left = append(left, e.Name())
	}
	if strings.Join(left, " ") != ".dir.brennan-partial .hidden keep.flac" {
		t.Errorf("left %v", left)
	}
}
