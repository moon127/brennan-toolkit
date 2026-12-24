package pipeline

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/probe"
	"github.com/moon127/brennan-toolkit/internal/shrink"
)

func fmtS(f string, a ...any) string { return fmt.Sprintf(f, a...) }

// shrinkRoot is a folder to shrink, with one worker converting.
func shrinkRoot(t *testing.T) string {
	t.Helper()
	orig := Env
	t.Cleanup(func() { Env = orig })
	Env.Workers = func() int { return 1 }
	return t.TempDir()
}

// fakeShrinker "converts" by writing "converted", or fails for one source.
type fakeShrinker struct {
	checkErr  error
	failOn    string
	verifyErr error
	before    func() // runs as each job begins
}

func (f *fakeShrinker) Check(context.Context, []encode.Target) error { return f.checkErr }

func (f *fakeShrinker) Encode(ctx context.Context, src string, _ probe.Info, out string, _ encode.Target) (int64, error) {
	if f.before != nil {
		f.before()
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if filepath.Base(src) == f.failOn {
		return 0, errors.New("ffmpeg: broken")
	}
	return 9, os.WriteFile(out, []byte("converted"), 0o644)
}

func (f *fakeShrinker) Verify(context.Context, string, probe.Info, string, encode.Target) error {
	return f.verifyErr
}

func TestShrinkUndeleted(t *testing.T) {
	root := shrinkRoot(t)
	var o strings.Builder
	p := shrink.Plan{Jobs: []shrink.Job{{Track: &library.Track{Path: filepath.Join(root, "x.wav"), Size: 5}, Out: filepath.Join(root, "x.flac")}}}
	opt := shrink.Options{Root: root, Target: encode.Target{Format: encode.FLAC}, Delete: true}
	err := runShrinkJobs(context.Background(), func(f string, a ...any) { o.WriteString(fmtS(f, a...)) }, noProgress, &fakeShrinker{}, p, opt, Terms{})
	// x.wav doesn't exist, so its delete fails once the copy is made.
	if err == nil || !strings.Contains(err.Error(), "1 original couldn't be deleted") || !strings.Contains(o.String(), "couldn't be deleted") {
		t.Errorf("%v:\n%s", err, o.String())
	}
}

func TestMusicAppFolder(t *testing.T) {
	for p, want := range map[string]bool{
		"/Users/sam/Music/Music/Media.localized/Music": true, //nolint:misspell // macOS names the folder so
		"/Users/sam/Music/Music/Media/Music/Dido":      true,
		"/Users/sam/Music/iTunes/iTunes Media/Music":   true,
		"/Users/sam/Music/VinylStudio":                 false,
		"/Volumes/Media/Music":                         false,
		`C:\Users\sam\Music\iTunes\iTunes Media\Music`: true,
		`C:\Users\sam\Music\Apple Music\Media\Music`:   true,
	} {
		if got := MusicAppFolder(filepath.FromSlash(strings.ReplaceAll(p, `\`, "/"))); got != want {
			t.Errorf("%s: %v", p, got)
		}
	}
}

func TestExistingParent(t *testing.T) {
	dir := t.TempDir()
	if got := ExistingParent(filepath.Join(dir, "a", "b")); got != dir {
		t.Errorf("%s", got)
	}
}

func TestShrinkNames(t *testing.T) {
	for name, want := range map[string]string{"a.aiff": "AIFF", "a.AIF": "AIFF", "a.wav": "WAV", "a.caf": "PCM, as in WAV and AIFF (pcm_s16le)"} {
		if got := formatName(&library.Track{Name: name, Info: probe.Info{Codec: "pcm_s16le"}}); got != want {
			t.Errorf("%s: %s", name, got)
		}
	}
	root := filepath.Join(string(filepath.Separator), "music", "Dido")
	if got := AlbumName(&library.Album{Dir: root}, root); got != "Dido" {
		t.Errorf("album at the root: %s", got)
	}
	if got := rel(root, filepath.Join(string(filepath.Separator), "elsewhere")); got != filepath.Join(string(filepath.Separator), "elsewhere") {
		t.Errorf("outside: %s", got)
	}
	if got := ExistingParent(string(filepath.Separator) + "no-such-folder-here"); got != string(filepath.Separator) {
		t.Errorf("existingParent: %s", got)
	}
}

func TestShrinkNothingDone(t *testing.T) {
	root := shrinkRoot(t)
	var o strings.Builder
	p := shrink.Plan{Jobs: []shrink.Job{{Track: &library.Track{Path: filepath.Join(root, "Bjork", "Homogenic", "01 Hunter.wav")},
		Album: &library.Album{Dir: root}, Out: filepath.Join(root, "x.flac")}}}
	err := runShrinkJobs(context.Background(), func(f string, a ...any) { o.WriteString(fmtS(f, a...)) },
		noProgress, &fakeShrinker{failOn: "01 Hunter.wav"}, p, shrink.Options{Root: root, Target: encode.Target{Format: encode.FLAC}}, Terms{})
	if err == nil || !strings.Contains(o.String(), "Done: nothing converted") || strings.Contains(o.String(), "originals are kept") {
		t.Errorf("%v:\n%s", err, o.String())
	}
}

func TestAlbumNameShortened(t *testing.T) {
	root := filepath.Join(string(filepath.Separator), "m")
	long := strings.Repeat("x", 60)
	if got := AlbumName(&library.Album{Dir: filepath.Join(root, long)}, root); len([]rune(got)) != 48 || !strings.HasPrefix(got, "…") {
		t.Errorf("%q", got)
	}
}

// The app's terms name its own choices in shrink's messages.
func TestShrinkTerms(t *testing.T) {
	root := shrinkRoot(t)
	terms := Terms{Out: `"Put the copies in"`, Deleting: `"Delete each original"`, Again: "shrink the folder again", Delete: `shrink again with "Delete the originals" ticked`,
		ReAdd: "add them again with Add music"}
	var o strings.Builder
	say := func(f string, a ...any) { o.WriteString(fmtS(f, a...)) }
	wav := filepath.Join(root, "x.wav")
	if err := os.WriteFile(wav, []byte("RIFF"), 0o644); err != nil {
		t.Fatal(err)
	}
	album := &library.Album{Dir: filepath.Join(root, "Music", "Media", "A")}
	p := shrink.Plan{Jobs: []shrink.Job{{Track: &library.Track{Path: wav, Name: "x.wav", Info: probe.Info{Codec: "pcm_s16le"}},
		Album: album, Out: filepath.Join(root, "x.flac")}}}
	opt := shrink.Options{Root: root, Target: encode.Target{Format: encode.FLAC}}
	p.Left = []shrink.LeftOut{{Path: filepath.Join(root, "y.m4a"), Reason: shrink.SameName}}
	showShrinkPlan(say, p, opt, terms)
	p.Left = nil
	if err := runShrinkJobs(context.Background(), say, noProgress, &fakeShrinker{}, p, opt, terms); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	opt.Delete = true
	_ = runShrinkJobs(ctx, say, noProgress, &fakeShrinker{}, p, opt, terms)
	opt.Delete = false
	if strings.Contains(o.String(), "--") || strings.Contains(o.String(), "brennan ") {
		t.Errorf("the command line's words, with the app's terms:\n%s", o.String())
	}
	for _, want := range []string{`Use "Put the copies in" to make`, `happy with the copies, shrink again with "Delete the originals" ticked to delete`,
		"To go on, shrink the folder again:", `its copy would take its name: use "Put the copies in", or "Delete each original" to replace it`,
		"0 originals deleted before you stopped."} {
		if !strings.Contains(o.String(), want) {
			t.Errorf("no %q in:\n%s", want, o.String())
		}
	}
	for _, c := range []struct {
		o    shrink.Options
		want string
	}{
		{shrink.Options{Root: root, Out: filepath.Join(t.TempDir(), "o"), Delete: true}, `"Delete each original" works only with copies beside their originals, not with "Put the copies in"`},
		{shrink.Options{Root: root, Out: filepath.Join(root, "o")}, "the copies can't go in " + filepath.Join(root, "o") + ` ("Put the copies in"): use a folder outside`},
		{shrink.Options{Root: filepath.Join(root, "hardfi", "music")}, "add them again with Add music"},
		{shrink.Options{Root: "music"}, "must be full paths"},
		{shrink.Options{Root: root, Out: "copies"}, "must be full paths"},
		{shrink.Options{Root: root, From: shrink.FromAAC, Target: encode.Target{Format: encode.FLAC}}, "a FLAC copy of an AAC track"},
	} {
		if err := CheckShrink(c.o, terms); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: %v", c.o, err)
		}
	}
}

func TestShrinkQuestion(t *testing.T) {
	p := shrink.Plan{Jobs: []shrink.Job{{}, {Verify: true}}}
	for o, want := range map[shrink.Options]string{
		{}: "Convert 1 track? The originals are kept.",
		{Delete: true, Target: encode.Target{Format: encode.FLAC}}: "Convert 1 track, check 1 copy already made, and delete each original once its copy is checked? " + backup,
	} {
		if got := shrinkQuestion(p, o); got != want {
			t.Errorf("%q", got)
		}
	}
	flac := encode.Target{Format: encode.FLAC}
	if got := shrinkQuestion(shrink.Plan{Jobs: p.Jobs[:1]}, shrink.Options{Delete: true, Target: flac}); got != "Convert 1 track, and delete each original once its copy is checked? "+backup {
		t.Errorf("%q", got)
	}
	if got := shrinkQuestion(shrink.Plan{Jobs: p.Jobs[:1]}, shrink.Options{Delete: true, Target: encode.Target{Format: encode.MP3}}); !strings.Contains(got, "can't be got back") {
		t.Errorf("%q", got)
	}
}

// Shrink, as the app calls it: a question said no to, or not answered,
// changes nothing; a JB7 drive's albums are refused in the app's words; a
// track that can't be converted is ErrNotShrunk.
func TestShrinkAsTheAppCallsIt(t *testing.T) {
	root := shrinkRoot(t)
	Env.FreeSpace = func(string) (uint64, error) { return 1 << 40, nil }
	Env.Check = func(context.Context, string) error { return nil }
	conv := &fakeShrinker{}
	Env.ShrinkConverter = func(string, library.Prober) ShrinkConverter { return conv }
	wav := filepath.Join(root, "A", "01 x.wav")
	if err := os.MkdirAll(filepath.Dir(wav), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wav, []byte("RIFF"), 0o644); err != nil {
		t.Fatal(err)
	}
	albums := []*library.Album{{Dir: filepath.Dir(wav), Tracks: []*library.Track{{Path: wav, Name: "01 x.wav", Size: 4,
		Info: probe.Info{Codec: "pcm_s16le", SampleRate: 44100, Channels: 2, BitsPerSample: 16}}}}}
	o := shrink.Options{Root: root, From: shrink.FromLossless, Target: encode.Target{Format: encode.FLAC}, Delete: true}
	var out strings.Builder
	ui := UI{Say: func(f string, a ...any) { out.WriteString(fmtS(f, a...)) }, Terms: Terms{ReAdd: "add them again in the app"}}
	ui.Confirm = func(context.Context, string) (bool, error) { return false, nil }
	if err := Shrink(context.Background(), albums, o, ShrinkRun{FFmpeg: "ffmpeg"}, ui); err != nil || !strings.Contains(out.String(), "Nothing was changed.") {
		t.Errorf("%v\n%s", err, out.String())
	}
	stop := errors.New("stopped")
	ui.Confirm = func(context.Context, string) (bool, error) { return false, stop }
	if err := Shrink(context.Background(), albums, o, ShrinkRun{FFmpeg: "ffmpeg"}, ui); !errors.Is(err, stop) {
		t.Error(err)
	}
	if _, err := os.Stat(wav); err != nil {
		t.Error("the original went:", err)
	}
	var steps [][2]int
	ui.Confirm = nil
	ui.Progress = func(done, total int) { steps = append(steps, [2]int{done, total}) }
	if err := Shrink(context.Background(), albums, o, ShrinkRun{FFmpeg: "ffmpeg"}, ui); err != nil {
		t.Fatal(err)
	}
	if len(steps) != 2 || steps[0] != [2]int{0, 1} || steps[1] != [2]int{1, 1} {
		t.Errorf("progress: %v", steps)
	}
	if err := os.WriteFile(wav, []byte("RIFF"), 0o644); err != nil { // deleted once its copy was checked
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "A", "01 x.flac")); err != nil {
		t.Fatal(err)
	}
	conv.failOn = "01 x.wav"
	if err := Shrink(context.Background(), albums, o, ShrinkRun{FFmpeg: "ffmpeg"}, ui); !errors.Is(err, ErrNotShrunk) {
		t.Error(err)
	}
	onDrive := []*library.Album{{Dir: filepath.Join(root, "hardfi", "music", "A   B")}}
	if err := Shrink(context.Background(), onDrive, shrink.Options{Root: root, From: shrink.FromLossless}, ShrinkRun{}, ui); err == nil ||
		!strings.Contains(err.Error(), "add them again in the app") {
		t.Error(err)
	}
}

// Copies beside the originals aren't judged by the working folder, even one
// on a JB7 drive.
func TestCheckShrinkNoOut(t *testing.T) {
	drv := t.TempDir()
	if err := os.MkdirAll(filepath.Join(drv, "hardfi", "music"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(drv, "hardfi"))
	if err := CheckShrink(shrink.Options{Root: t.TempDir()}, Terms{}); err != nil {
		t.Error(err)
	}
}

func TestShrinkBitrate(t *testing.T) {
	if ShrinkBitrate(encode.AAC) != 256 || ShrinkBitrate(encode.MP3) != 320 {
		t.Error("bit rates")
	}
}

func noProgress(int, int) {}

const backup = "Deleted originals don't go to the Trash (or Recycle Bin): make sure you have a backup."

// Only checks to do, or the Music app's folder: the question says so plainly.
func TestShrinkQuestionChecksAndMusicApp(t *testing.T) {
	flac := shrink.Options{Delete: true, Target: encode.Target{Format: encode.FLAC}}
	if got := shrinkQuestion(shrink.Plan{Jobs: []shrink.Job{{Verify: true}, {Verify: true}}}, flac); got !=
		"Check 2 copies already made, and delete each original once its copy is checked? "+backup {
		t.Errorf("%q", got)
	}
	app := shrink.Plan{Jobs: []shrink.Job{{Album: &library.Album{Dir: filepath.FromSlash("/Users/sam/Music/Music/Media/Music/Dido")}}}}
	if got := shrinkQuestion(app, flac); !strings.Contains(got, "Music app's (or iTunes's) own folder") {
		t.Errorf("%q", got)
	}
}

// A complete library in another folder: the plan, the question, the run and
// its report all say what's copied as it is (D49).
func TestShrinkCopyTheRest(t *testing.T) {
	root := shrinkRoot(t)
	Env.FreeSpace = func(string) (uint64, error) { return 1 << 40, nil }
	Env.Check = func(context.Context, string) error { return nil }
	conv := &fakeShrinker{}
	Env.ShrinkConverter = func(string, library.Prober) ShrinkConverter { return conv }
	dir := filepath.Join(root, "A", "B")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	a := &library.Album{Dir: dir}
	for _, tr := range []struct {
		name string
		info probe.Info
	}{
		{"01 x.wav", probe.Info{Codec: "pcm_s16le", SampleRate: 44100, Channels: 2, BitsPerSample: 16}},
		{"02 y.m4a", probe.Info{Codec: "aac", SampleRate: 44100, Channels: 2}},
	} {
		name, info := tr.name, tr.info
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
		a.Tracks = append(a.Tracks, &library.Track{Path: p, Name: name, Size: 8, Info: info})
	}
	if err := os.WriteFile(filepath.Join(dir, "cover.jpg"), []byte("jpeg"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "lib")
	o := shrink.Options{Root: root, Out: out, From: shrink.FromLossless, Target: encode.Target{Format: encode.FLAC}, CopyRest: true}
	var got strings.Builder
	var question string
	ui := UI{Say: func(f string, a ...any) { got.WriteString(fmtS(f, a...)) }}
	ui.Confirm = func(_ context.Context, q string) (bool, error) { question = q; return true, nil }
	if err := Shrink(context.Background(), []*library.Album{a}, o, ShrinkRun{FFmpeg: "ffmpeg"}, ui); err != nil {
		t.Fatalf("%v\n%s", err, got.String())
	}
	for _, want := range []string{
		"To copy as they are, each checked byte for byte: 1 track and 1 other file, 12 bytes.",
		"  " + filepath.FromSlash("A/B/02 y.m4a") + "\n", "  copied ", "  converted ",
		"Done: 1 track converted", "1 track and 1 other file copied as they are",
		"The originals are kept, as they were.",
	} {
		if !strings.Contains(got.String(), want) {
			t.Errorf("no %q in:\n%s", want, got.String())
		}
	}
	if question != "Convert 1 track and copy 1 track and 1 other file as they are? The originals are kept." {
		t.Errorf("question: %q", question)
	}

	// Again: everything's there.
	got.Reset()
	if err := Shrink(context.Background(), []*library.Album{a}, o, ShrinkRun{FFmpeg: "ffmpeg"}, ui); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Already there: 2 tracks and 1 other file", "Nothing to convert or copy."} {
		if !strings.Contains(got.String(), want) {
			t.Errorf("again: no %q in:\n%s", want, got.String())
		}
	}

	// Only copies to make, one of which fails; and stopping.
	if err := os.RemoveAll(out); err != nil {
		t.Fatal(err)
	}
	got.Reset()
	o.Target = encode.Target{Format: encode.AAC, Bitrate: 256} // AAC stays AAC: nothing converts
	// The WAV isn't listed as a track here, so it's copied as one of the other files.
	a.Tracks = []*library.Track{a.Tracks[1], {Path: filepath.Join(dir, "03 gone.mp3"), Name: "03 gone.mp3", Size: 8,
		Info: probe.Info{Codec: "mp3"}}}
	err := Shrink(context.Background(), []*library.Album{a}, o, ShrinkRun{FFmpeg: "ffmpeg"}, ui)
	if !errors.Is(err, ErrNotShrunk) || !strings.Contains(err.Error(), "1 file couldn't be copied") {
		t.Errorf("%v\n%s", err, got.String())
	}
	if question != "Copy 2 tracks and 2 other files as they are? The originals are kept." {
		t.Errorf("question: %q", question)
	}
	if !strings.Contains(got.String(), "What went wrong:\n  couldn't copy "+filepath.FromSlash("A/B/03 gone.mp3")) {
		t.Errorf("no failed copy in:\n%s", got.String())
	}
	if strings.Contains(got.String(), "0 tracks converted") {
		t.Errorf("said nothing was converted:\n%s", got.String())
	}

	ctx, cancel := context.WithCancel(context.Background())
	if err := os.RemoveAll(out); err != nil {
		t.Fatal(err)
	}
	got.Reset()
	ui.Confirm = func(context.Context, string) (bool, error) { cancel(); return true, nil }
	if err := Shrink(ctx, []*library.Album{a}, o, ShrinkRun{FFmpeg: "ffmpeg"}, ui); !errors.Is(err, context.Canceled) ||
		!strings.Contains(got.String(), "what's already\nthere is skipped") || strings.Contains(got.String(), "0 tracks converted") {
		t.Errorf("%v\n%s", err, got.String())
	}
	o.Out = filepath.Join(t.TempDir(), "lib2")
	got.Reset()
	if err := Shrink(context.Background(), []*library.Album{a}, o, ShrinkRun{FFmpeg: "ffmpeg", DryRun: true}, ui); err != nil ||
		!strings.Contains(got.String(), "to make the copies") {
		t.Errorf("dry run: %v\n%s", err, got.String())
	}

	// Only with the copies in a folder of their own.
	o.Out = ""
	if err := CheckShrink(o, Terms{}); err == nil || !strings.Contains(err.Error(), "--copy-the-rest works only") {
		t.Error(err)
	}
	if got := filesNamed(0, 2); got != "2 files" {
		t.Error(got)
	}
}

// A long run's failures are listed again at its end, at most 50 of them.
func TestSayList(t *testing.T) {
	var out strings.Builder
	say := func(f string, a ...any) { out.WriteString(fmtS(f, a...)) }
	var items []string
	for i := range 53 {
		items = append(items, fmtS("track %d", i))
	}
	sayList(say, items)
	if got := out.String(); strings.Count(got, "\n") != 51 || !strings.HasSuffix(got, "  track 49\n  and 3 more (above)\n") {
		t.Errorf("%q", got)
	}
}

// Left-out tracks: copy-protected ones counted per album folder, AAC when
// making FLAC counted in all, the rest one by one.
func TestShowLeftGrouped(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "A", "One"), filepath.Join(root, "B", "Two")
	left := []shrink.LeftOut{
		{Path: filepath.Join(a, "1.m4p"), Reason: "copy-protected, so it can't be converted", Kind: shrink.LeftProtected},
		{Path: filepath.Join(a, "2.m4a"), Reason: shrink.AACToFLAC, Kind: shrink.LeftAACToFLAC},
		{Path: filepath.Join(a, "3.m4p"), Reason: "copy-protected, so it can't be converted", Kind: shrink.LeftProtected},
		{Path: filepath.Join(b, "1.m4p"), Reason: "copy-protected, so it can't be converted", Kind: shrink.LeftProtected},
		{Path: filepath.Join(b, "2.m4a"), Reason: shrink.AACToFLAC, Kind: shrink.LeftAACToFLAC},
		{Path: filepath.Join(b, "3.wav"), Reason: "floating-point or 32-bit audio, which FLAC can't keep exactly"},
	}
	var o strings.Builder
	showLeft(func(f string, x ...any) { o.WriteString(fmtS(f, x...)) }, left, root, Terms{})
	want := "  " + filepath.Join("B", "Two", "3.wav") + ": floating-point or 32-bit audio, which FLAC can't keep exactly\n" +
		"  " + filepath.Join("A", "One") + ": 2 copy-protected tracks, which can't be converted\n" +
		"  " + filepath.Join("B", "Two", "1.m4p") + ": copy-protected, so it can't be converted\n" +
		"  2 AAC tracks: FLAC made from AAC would be bigger, and sound no better (AAC is small already: they stay as they are)\n"
	if o.String() != want {
		t.Errorf("got\n%s\nwant\n%s", o.String(), want)
	}
	// At the top of the folder shrunk, protected tracks are named one by one,
	// not as "."; one AAC track is named.
	o.Reset()
	showLeft(func(f string, x ...any) { o.WriteString(fmtS(f, x...)) }, []shrink.LeftOut{
		{Path: filepath.Join(root, "1.m4p"), Kind: shrink.LeftProtected}, {Path: filepath.Join(root, "2.m4p"), Kind: shrink.LeftProtected},
		{Path: filepath.Join(root, "3.m4a"), Kind: shrink.LeftAACToFLAC}}, root+string(filepath.Separator), Terms{})
	if want := "  1.m4p: copy-protected, so it can't be converted\n  2.m4p: copy-protected, so it can't be converted\n" +
		"  3.m4a: AAC, and FLAC made from AAC would be bigger, and sound no better\n"; o.String() != want {
		t.Errorf("got\n%s\nwant\n%s", o.String(), want)
	}
}

// Copies that would be bigger than their originals are warned of, with the
// bit rate that keeps them about the size they are, in the caller's terms.
func TestBiggerWarning(t *testing.T) {
	mp3 := func(r int) encode.Target { return encode.Target{Format: encode.MP3, Bitrate: r} }
	aac := func(kbps int, secs float64) (probe.Info, int64) { // a track of that rate and length
		return probe.Info{Codec: "aac", Duration: time.Duration(secs * float64(time.Second))}, int64(float64(kbps) * 1000 / 8 * secs)
	}
	app := Terms{Quality: `"Quality"`, Lossless: `"Convert: Lossless ones"`}
	for _, c := range []struct {
		name      string
		kbps      int
		target    encode.Target
		terms     Terms
		est       float64 // the estimate, as a multiple of the size
		want, not string
	}{
		{"256k to 320k", 256, mp3(320), Terms{}, 1.25, "Warning: the copies will take more room than the originals", ""},
		{"256k to 320k, advice", 256, mp3(320), Terms{}, 1.25, "With --bitrate 256k they'd stay about the size they are now; or use --from lossless.", ""},
		{"app terms", 256, mp3(320), app, 1.25, `With "Quality" 256k they'd stay about the size they are now; or use "Convert: Lossless ones".`, "--"},
		{"128k to 320k", 128, mp3(320), Terms{}, 2.5, "With --bitrate 128k", "256k"},
		{"128k at 256k", 128, mp3(256), Terms{}, 2, "With --bitrate 128k", ""},
		{"at the lowest", 128, mp3(128), Terms{}, 1.1, "To keep them as they are, use --from lossless.", "With"},
		{"not MP3", 256, encode.Target{Format: encode.FLAC}, Terms{}, 1.1, "as FLAC, and sound no better.\n", "With"},
		{"under 5%", 256, mp3(320), Terms{}, 1.04, "", "bigger"},
	} {
		var g growth
		in, size := aac(c.kbps, 200)
		g.add(in, size, int64(float64(size)*c.est))
		var o strings.Builder
		biggerWarning(func(f string, x ...any) { o.WriteString(fmtS(f, x...)) }, g, g.was, g.will, c.target, c.terms)
		if c.want != "" && !strings.Contains(o.String(), c.want) || c.not != "" && strings.Contains(o.String(), c.not) {
			t.Errorf("%s: %q", c.name, o.String())
		}
	}
	// A short track's estimate allowance, a length guessed or unknown: not counted.
	var g growth
	in, size := aac(256, 2)
	in2, size2 := aac(256, 200)
	in2.Format = "aac"
	if g.add(in, size, size+60<<10) || g.add(in2, size2, 3*size2) || g.add(probe.Info{Codec: "aac"}, size2, 3*size2) || g.n != 0 {
		t.Errorf("counted: %+v", g)
	}
	if !encode.LengthGuessed(in2) {
		t.Error("a raw .aac's length should read as guessed")
	}
}

// The plan counts the tracks whose copy grows: AAC at 256k to MP3 at 320k.
func TestShrinkPlanBigger(t *testing.T) {
	root := t.TempDir()
	album := &library.Album{Dir: filepath.Join(root, "A")}
	job := func(name string, size, est int64) shrink.Job {
		return shrink.Job{Track: &library.Track{Path: filepath.Join(album.Dir, name), Name: name, Size: size,
			Info: probe.Info{Codec: "aac", Duration: time.Duration(size*8/256) * time.Millisecond}},
			Album: album, Out: filepath.Join(album.Dir, name+".mp3"), Estimate: est}
	}
	const mb = 1 << 20
	p := shrink.Plan{Jobs: []shrink.Job{job("1.m4a", 8*mb, 10*mb), job("2.m4a", 8*mb, 8*mb+mb/4), job("3.m4a", 8*mb, 10*mb)}}
	var o strings.Builder
	showShrinkPlan(func(f string, x ...any) { o.WriteString(fmtS(f, x...)) }, p,
		shrink.Options{Root: root, From: shrink.FromAAC, Target: encode.Target{Format: encode.MP3, Bitrate: 320}}, Terms{})
	if !strings.Contains(o.String(), "Warning: the copies will take more room than the originals (about 29.6 MB, now 25.2 MB): 2 tracks will get bigger as MP3 320k, and sound no better. With --bitrate 256k") {
		t.Errorf("%s", o.String())
	}
}
