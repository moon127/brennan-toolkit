package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/pipeline"
	"github.com/moon127/brennan-toolkit/internal/probe"
	"github.com/moon127/brennan-toolkit/internal/shrink"
)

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

var (
	cdWAV    = probe.Info{Codec: "pcm_s16le", SampleRate: 44100, Channels: 2, BitsPerSample: 16, Duration: time.Minute}
	alacInfo = probe.Info{Codec: "alac", SampleRate: 44100, Channels: 2, BitsPerSample: 16, Duration: time.Minute}
)

// shrinkLibrary: two WAVs, an Apple Lossless track and an MP3, with fakes for
// the prober and converter. It returns the library's folder.
func shrinkLibrary(t *testing.T, conv *fakeShrinker) string {
	t.Helper()
	root := t.TempDir()
	makeFiles(t, root, "Bjork/Homogenic/01 Hunter.wav", "Bjork/Homogenic/02 Joga.wav",
		"Dido/No Angel/01 Here With Me.m4a", "Dido/No Angel/02 Hunter.mp3")
	fakeEnv(t, fakeProber{infos: map[string]probe.Info{
		"01 Hunter.wav": cdWAV, "02 Joga.wav": cdWAV, "01 Here With Me.m4a": alacInfo,
	}})
	origAdd, origShrink, origPipe := addEnv, shrinkEnv, pipeline.Env
	t.Cleanup(func() { addEnv, shrinkEnv, pipeline.Env = origAdd, origShrink, origPipe })
	addEnv.interactive = func(io.Reader) bool { return false }
	pipeline.Env.FreeSpace = func(string) (uint64, error) { return 1 << 40, nil }
	shrinkEnv.converter = func(string, library.Prober) shrinkConverter { return conv }
	shrinkEnv.workers = func() int { return 1 }
	return root
}

func exist(t *testing.T, root string, names ...string) string {
	t.Helper()
	var got []string
	for _, n := range names {
		if _, err := os.Stat(filepath.Join(root, n)); err == nil {
			got = append(got, n)
		}
	}
	return strings.Join(got, "|")
}

func TestShrinkDryRun(t *testing.T) {
	root := shrinkLibrary(t, &fakeShrinker{})
	code, out, errOut := run(t, []string{"shrink", root, "--dry-run"}, nil)
	if code != 0 {
		t.Fatalf("code %d: %s", code, errOut)
	}
	for _, want := range []string{
		"lossless tracks to FLAC, beside the originals; the originals are kept.",
		"Bjork/Homogenic", "WAV", "Dido/No Angel", "Apple Lossless (ALAC)", "Total: 3 tracks",
		"Dry run: nothing was changed.",
	} {
		if !strings.Contains(out, filepath.FromSlash(want)) && !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "02 Hunter.mp3") || exist(t, root, "Bjork/Homogenic/01 Hunter.flac") != "" {
		t.Errorf("MP3 listed, or something written:\n%s", out)
	}
}

func TestShrinkConverts(t *testing.T) {
	root := shrinkLibrary(t, &fakeShrinker{})
	code, out, errOut := run(t, []string{"shrink", root, "--yes"}, nil)
	if code != 0 {
		t.Fatalf("code %d: %s", code, errOut)
	}
	if got := exist(t, root, "Bjork/Homogenic/01 Hunter.flac", "Bjork/Homogenic/01 Hunter.wav",
		"Dido/No Angel/01 Here With Me.flac", "Dido/No Angel/01 Here With Me.m4a"); strings.Count(got, "|") != 3 {
		t.Errorf("files: %s", got)
	}
	for _, want := range []string{"converted 1/3", "converted 3/3", "Done: 3 tracks converted", "run the same command with\n--delete-originals"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	// Run again with --delete-originals: the FLACs are checked, the originals go.
	code, out, errOut = run(t, []string{"shrink", root, "--yes", "--delete-originals"}, nil)
	if code != 0 {
		t.Fatalf("code %d: %s", code, errOut)
	}
	if got := exist(t, root, "Bjork/Homogenic/01 Hunter.wav", "Dido/No Angel/01 Here With Me.m4a"); got != "" {
		t.Errorf("originals left: %s", got)
	}
	for _, want := range []string{"3 copies already made, to check", "checked 1/3", "Done: 3 copies checked", "3 originals deleted"} {
		if !strings.Contains(out, want) && !strings.Contains(out, strings.Replace(want, "3 copies", "2 copies", 1)) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	// And again: nothing left to do.
	if code, out, _ := run(t, []string{"shrink", root, "--yes"}, nil); code != 0 || !strings.Contains(out, "Nothing to convert") {
		t.Errorf("third run: %d\n%s", code, out)
	}
}

func TestShrinkToAACWithDelete(t *testing.T) {
	root := shrinkLibrary(t, &fakeShrinker{failOn: "02 Joga.wav"})
	code, out, errOut := run(t, []string{"shrink", root, "--as", "aac", "--yes", "--delete-originals"}, nil)
	if code != 1 || !strings.Contains(errOut, "1 track couldn't be converted") {
		t.Fatalf("code %d: %s", code, errOut)
	}
	// The ALAC .m4a is replaced by its AAC; Joga failed, so it's kept.
	if got := exist(t, root, "Bjork/Homogenic/01 Hunter.wav", "Bjork/Homogenic/01 Hunter.m4a", "Bjork/Homogenic/02 Joga.wav",
		"Bjork/Homogenic/02 Joga.m4a"); got != "Bjork/Homogenic/01 Hunter.m4a|Bjork/Homogenic/02 Joga.wav" {
		t.Errorf("files: %s", got)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "Dido", "No Angel", "01 Here With Me.m4a")); string(b) != "converted" {
		t.Errorf("ALAC not replaced: %q", b)
	}
	for _, want := range []string{"AAC 256k", "couldn't convert", "ffmpeg: broken", "2 originals deleted"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
}

func TestShrinkOut(t *testing.T) {
	root := shrinkLibrary(t, &fakeShrinker{})
	out := filepath.Join(t.TempDir(), "small")
	code, so, errOut := run(t, []string{"shrink", root, "--as", "mp3", "--bitrate", "192k", "--out", out, "--yes"}, nil)
	if code != 0 {
		t.Fatalf("code %d: %s", code, errOut)
	}
	if got := exist(t, out, "Bjork/Homogenic/01 Hunter.mp3", "Dido/No Angel/01 Here With Me.mp3"); strings.Count(got, "|") != 1 {
		t.Errorf("out: %s\n%s", got, so)
	}
	if !strings.Contains(so, "MP3 192k, in "+out) || !strings.Contains(so, "delete them yourself") {
		t.Errorf("output:\n%s", so)
	}
}

func TestShrinkRefuses(t *testing.T) {
	root := shrinkLibrary(t, &fakeShrinker{})
	jb7 := t.TempDir()
	if err := os.MkdirAll(filepath.Join(jb7, "hardfi", "music", "A   B"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--as", "ogg"}, `--as "ogg": use flac, aac or mp3`},
		{[]string{"--from", "mp3"}, `--from "mp3": use lossless, aac or all`},
		{[]string{"--bitrate", "192k"}, "--bitrate is for AAC and MP3"},
		{[]string{"--from", "aac"}, "a FLAC of an AAC would be bigger"},
		{[]string{"--as", "mp3", "--bitrate", "100k"}, "100k"},
		{[]string{"--out", filepath.Join(root, "small")}, "use a folder outside"},
		{[]string{"--out", t.TempDir(), "--delete-originals"}, "not with --out"},
		{[]string{"--out", filepath.Join(jb7, "hardfi", "music")}, "is on a JB7 drive"},
		{nil, "use --yes to convert without being asked"},
	} {
		code, _, errOut := run(t, append([]string{"shrink", root}, c.args...), nil)
		if code == 0 || !strings.Contains(errOut, c.want) {
			t.Errorf("%v: code %d, %s", c.args, code, errOut)
		}
	}
	for _, p := range []string{jb7, filepath.Join(jb7, "hardfi", "music", "A   B")} {
		if code, _, errOut := run(t, []string{"shrink", p}, nil); code == 0 || !strings.Contains(errOut, "is on a JB7 drive") {
			t.Errorf("%s: code %d, %s", p, code, errOut)
		}
	}
	if code, _, errOut := run(t, []string{"shrink", filepath.Join(root, "missing")}, nil); code == 0 || errOut == "" {
		t.Errorf("missing folder: %d", code)
	}
}

func TestShrinkChecks(t *testing.T) {
	root := shrinkLibrary(t, &fakeShrinker{checkErr: encode.ErrTooOld})
	if code, _, errOut := run(t, []string{"shrink", root, "--dry-run"}, nil); code == 0 || !strings.Contains(errOut, "version 5.1 or later") {
		t.Errorf("old ffmpeg: %d %s", code, errOut)
	}
	root = shrinkLibrary(t, &fakeShrinker{})
	pipeline.Env.FreeSpace = func(string) (uint64, error) { return 10, nil }
	if code, _, errOut := run(t, []string{"shrink", root, "--yes"}, nil); code == 0 || !strings.Contains(errOut, "not enough space") {
		t.Errorf("space: %d %s", code, errOut)
	}
}

func TestShrinkAsks(t *testing.T) {
	root := shrinkLibrary(t, &fakeShrinker{})
	addEnv.interactive = func(io.Reader) bool { return true }
	for _, c := range []struct {
		args         []string
		answer, want string
		converted    bool
	}{
		{nil, "n\n", "Convert 3 tracks? The originals are kept. [y/N] Nothing was changed.", false},
		{[]string{"--delete-originals"}, "\n", "Convert 3 tracks, and delete each original once its copy is checked? [y/N]", false},
		{nil, "y\n", "Done: 3 tracks converted", true},
	} {
		var o, e strings.Builder
		cmd := newShrinkCmd()
		cmd.SetArgs(append([]string{root}, c.args...))
		cmd.SetIn(strings.NewReader(c.answer))
		cmd.SetOut(&o)
		cmd.SetErr(&e)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("%v: %v", c.args, err)
		}
		if !strings.Contains(o.String(), c.want) {
			t.Errorf("%v: no %q in:\n%s", c.args, c.want, o.String())
		}
	}
	// With FLACs there, deleting asks about checking them too.
	var o strings.Builder
	cmd := newShrinkCmd()
	cmd.SetArgs([]string{root, "--delete-originals"})
	cmd.SetIn(strings.NewReader("no\n"))
	cmd.SetOut(&o)
	cmd.SetErr(io.Discard)
	if err := cmd.Execute(); err != nil || !strings.Contains(o.String(), "Convert 0 tracks, check 3 copies already made") {
		t.Errorf("%v:\n%s", err, o.String())
	}
}

func TestShrinkCtrlC(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	root := shrinkLibrary(t, &fakeShrinker{before: cancel})
	var o, e strings.Builder
	err := runShrink(ctx, root, shrinkFlags{yes: true}, strings.NewReader(""), &o, &e)
	if !errors.Is(err, context.Canceled) || !strings.Contains(o.String(), "Stopped: 0 tracks converted") {
		t.Errorf("%v:\n%s", err, o.String())
	}
	if got := exist(t, root, "Bjork/Homogenic/01 Hunter.flac", "Bjork/Homogenic/02 Joga.flac"); got != "" {
		t.Errorf("made after the stop: %s", got)
	}
}

func TestShrinkUndeleted(t *testing.T) {
	root := shrinkLibrary(t, &fakeShrinker{})
	var o strings.Builder
	p := shrink.Plan{Jobs: []shrink.Job{{Track: &library.Track{Path: filepath.Join(root, "x.wav"), Size: 5}, Out: filepath.Join(root, "x.flac")}}}
	opt := shrink.Options{Root: root, Target: encode.Target{Format: encode.FLAC}, Delete: true}
	err := runShrinkJobs(context.Background(), func(f string, a ...any) { o.WriteString(fmtS(f, a...)) }, &fakeShrinker{}, p, opt)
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
		if got := musicAppFolder(filepath.FromSlash(strings.ReplaceAll(p, `\`, "/"))); got != want {
			t.Errorf("%s: %v", p, got)
		}
	}
	root := shrinkLibrary(t, &fakeShrinker{})
	media := filepath.Join(root, "Music", "Media")
	if err := os.MkdirAll(media, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "Bjork"), filepath.Join(media, "Bjork")); err != nil {
		t.Fatal(err)
	}
	if _, out, _ := run(t, []string{"shrink", media, "--dry-run"}, nil); !strings.Contains(out, "Music app's (or iTunes's) own folder") {
		t.Errorf("no warning:\n%s", out)
	}
}

func TestExistingParent(t *testing.T) {
	dir := t.TempDir()
	if got := existingParent(filepath.Join(dir, "a", "b")); got != dir {
		t.Errorf("%s", got)
	}
}

func fmtS(f string, a ...any) string { return fmt.Sprintf(f, a...) }

func TestShrinkPlanNotes(t *testing.T) {
	root := shrinkLibrary(t, &fakeShrinker{})
	makeFiles(t, root, "Bjork/Homogenic/01 Hunter.flac", "Bjork/Homogenic/03 Float.wav")
	fakeEnv(t, fakeProber{infos: map[string]probe.Info{
		"01 Hunter.wav": cdWAV, "02 Joga.wav": cdWAV, "01 Here With Me.m4a": alacInfo, "01 Hunter.flac": {Codec: "flac"},
		"03 Float.wav": {Codec: "pcm_f32le", BitsPerSample: 32, SampleRate: 44100, Channels: 2},
	}})
	_, out, _ := run(t, []string{"shrink", root, "--dry-run"}, nil)
	for _, want := range []string{"Already converted: 1 track (the copy is there; left as they are).", "Left out:",
		filepath.Join("Bjork", "Homogenic", "03 Float.wav") + ": floating-point"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
}

func TestShrinkNames(t *testing.T) {
	for name, want := range map[string]string{"a.aiff": "AIFF", "a.AIF": "AIFF", "a.wav": "WAV", "a.caf": "PCM, as in WAV and AIFF (pcm_s16le)"} {
		if got := formatName(&library.Track{Name: name, Info: probe.Info{Codec: "pcm_s16le"}}); got != want {
			t.Errorf("%s: %s", name, got)
		}
	}
	root := filepath.Join(string(filepath.Separator), "music", "Dido")
	if got := albumName(&library.Album{Dir: root}, root); got != "Dido" {
		t.Errorf("album at the root: %s", got)
	}
	if got := rel(root, filepath.Join(string(filepath.Separator), "elsewhere")); got != filepath.Join(string(filepath.Separator), "elsewhere") {
		t.Errorf("outside: %s", got)
	}
	if got := existingParent(string(filepath.Separator) + "no-such-folder-here"); got != string(filepath.Separator) {
		t.Errorf("existingParent: %s", got)
	}
}

// A JB7 drive is refused however it's reached: a drive whose top folder holds
// other things too, or an --out that's a link into one.
func TestShrinkRefusesJB7Ways(t *testing.T) {
	root := shrinkLibrary(t, &fakeShrinker{})
	drv := t.TempDir()
	makeFiles(t, drv, "hardfi/music/Dido   No Angel/01 Here With Me.wav", "Photos/a.txt")
	if code, _, errOut := run(t, []string{"shrink", drv, "--dry-run"}, nil); code == 0 || !strings.Contains(errOut, "is on a JB7 drive") {
		t.Errorf("drive with more on it: %d %s", code, errOut)
	}
	link := filepath.Join(t.TempDir(), "jl")
	if err := os.Symlink(filepath.Join(drv, "hardfi", "music"), link); err != nil {
		t.Skip("no symlinks here")
	}
	if code, _, errOut := run(t, []string{"shrink", root, "--out", link, "--dry-run"}, nil); code == 0 || !strings.Contains(errOut, "is on a JB7 drive") {
		t.Errorf("--out through a link: %d %s", code, errOut)
	}
}

func TestShrinkCheckFails(t *testing.T) {
	root := shrinkLibrary(t, &fakeShrinker{verifyErr: encode.ErrCheck})
	makeFiles(t, root, "Bjork/Homogenic/01 Hunter.flac")
	code, out, errOut := run(t, []string{"shrink", root, "--yes", "--delete-originals"}, nil)
	if code != 1 || !strings.Contains(errOut, "1 track couldn't be converted or checked; its original is as before") {
		t.Errorf("code %d: %s", code, errOut)
	}
	for _, want := range []string{"couldn't check " + filepath.Join("Bjork", "Homogenic", "01 Hunter.wav"),
		"move or delete 01 Hunter.flac and run again"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	if exist(t, root, "Bjork/Homogenic/01 Hunter.wav") == "" {
		t.Error("original deleted")
	}
}

func TestShrinkNothingDone(t *testing.T) {
	root := shrinkLibrary(t, &fakeShrinker{})
	var o strings.Builder
	p := shrink.Plan{Jobs: []shrink.Job{{Track: &library.Track{Path: filepath.Join(root, "Bjork", "Homogenic", "01 Hunter.wav")},
		Album: &library.Album{Dir: root}, Out: filepath.Join(root, "x.flac")}}}
	err := runShrinkJobs(context.Background(), func(f string, a ...any) { o.WriteString(fmtS(f, a...)) },
		&fakeShrinker{failOn: "01 Hunter.wav"}, p, shrink.Options{Root: root, Target: encode.Target{Format: encode.FLAC}})
	if err == nil || !strings.Contains(o.String(), "Done: nothing converted") || strings.Contains(o.String(), "originals are kept") {
		t.Errorf("%v:\n%s", err, o.String())
	}
}

func TestAlbumNameShortened(t *testing.T) {
	root := filepath.Join(string(filepath.Separator), "m")
	long := strings.Repeat("x", 60)
	if got := albumName(&library.Album{Dir: filepath.Join(root, long)}, root); len([]rune(got)) != 48 || !strings.HasPrefix(got, "…") {
		t.Errorf("%q", got)
	}
}
