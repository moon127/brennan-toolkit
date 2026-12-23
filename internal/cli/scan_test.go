package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/moon127/brennan-toolkit/internal/ffmpeg"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/pipeline"
	"github.com/moon127/brennan-toolkit/internal/probe"
)

// fakeProber answers from a table keyed on file name.
type fakeProber struct {
	infos map[string]probe.Info
	errs  map[string]error
}

func (f fakeProber) Probe(_ context.Context, path string) (probe.Info, error) {
	name := filepath.Base(path)
	if err := f.errs[name]; err != nil {
		return probe.Info{}, err
	}
	if info, ok := f.infos[name]; ok {
		return info, nil
	}
	return probe.Info{Codec: "mp3", BitRate: 320000, Duration: time.Minute}, nil
}

// fakeEnv swaps in a fake ffmpeg finder and prober for one test.
func fakeEnv(t *testing.T, p library.Prober) {
	t.Helper()
	orig := env
	origPipe := pipeline.Env
	t.Cleanup(func() { env, pipeline.Env = orig, origPipe })
	env.find = func(string) (ffmpeg.Tools, error) { return ffmpeg.Tools{FFmpeg: "ffmpeg", FFprobe: "ffprobe"}, nil }
	env.prober = func(string) library.Prober { return p }
	env.isTerminal = func(io.Writer) bool { return false }
	pipeline.Env.Check = func(context.Context, string) error { return nil }
}

func makeFiles(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, n := range names {
		full := filepath.Join(root, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("12345"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// A little library: a full album, a small one with DRM, and a compilation.
func testLibrary(t *testing.T) (string, fakeProber) {
	root := t.TempDir()
	makeFiles(t, root,
		"Dido/No Angel/01 Here With Me.mp3", "Dido/No Angel/02 Hunter.mp3", "Dido/No Angel/03 x.mp3", "Dido/No Angel/04 y.mp3",
		"Abba/Gold/01 Dancing Queen.m4p", "Abba/Gold/02 Waterloo.m4a", "Abba/Gold/03 SOS.flac",
		"Various/Ladykillers/Stupid Girl.mp3",
	)
	return root, fakeProber{
		infos: map[string]probe.Info{"03 SOS.flac": {Codec: "flac", BitRate: 900000, Duration: 2 * time.Hour}},
		errs:  map[string]error{"01 Dancing Queen.m4p": errors.New("bad"), "02 Waterloo.m4a": errors.New("bad")},
	}
}

func TestScanReport(t *testing.T) {
	root, p := testLibrary(t)
	fakeEnv(t, p)
	code, out, errOut := run(t, []string{"scan", root}, nil)
	if code != 0 || errOut != "" {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	for _, want := range []string{
		"Scanned " + root,
		"8 tracks in 3 albums by 3 artists · 40 bytes · 2 h 5 min",
		"MP3", "320k", "FLAC, lossless", "900k", "Couldn't be read",
		".m4p", "1 copy-protected (DRM)", "1 possibly copy-protected", "no: converted when added", "Notes",
		"Needs a look: 2 albums",
		"1 track copy-protected (DRM); 1 track possibly copy-protected; only 3 tracks (fewer than 4)",
		"Various Artists  Ladykillers  track order unknown; only 1 track (fewer than 4)",
		"Found 1 track copy-protected (DRM) and 1 track possibly copy-protected (unreadable). These can't be converted.",
		"add --drm-list FILE",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "No Angel") {
		t.Errorf("No Angel needs no look:\n%s", out)
	}
	for _, l := range strings.Split(out, "\n") {
		if strings.HasSuffix(l, " ") {
			t.Errorf("trailing space: %q", l)
		}
	}
}

func TestScanAlbumsAndDRMList(t *testing.T) {
	root, p := testLibrary(t)
	fakeEnv(t, p)
	csv := filepath.Join(t.TempDir(), "drm.csv")
	code, out, errOut := run(t, []string{"scan", "--albums", "--drm-list", csv, "--min-tracks", "2", root}, nil)
	if code != 0 {
		t.Fatalf("code %d: %s", code, errOut)
	}
	for _, want := range []string{"On a JB7", "Dido   No Angel", "Various   Ladykillers", "only 1 track (fewer than 2)", "They're listed in " + csv} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q:\n%s", want, out)
		}
	}
	b, err := os.ReadFile(csv)
	if err != nil || !strings.Contains(string(b), "Abba,Gold,Dancing Queen,protected,") || strings.Count(string(b), "\n") != 3 {
		t.Errorf("drm.csv: %v\n%s", err, b)
	}
}

func TestScanJSON(t *testing.T) {
	root, p := testLibrary(t)
	makeFiles(t, root, "Pink Floyd/The Wall/CD1/01 a.mp3", "Pink Floyd/The Wall/CD2/01 b.mp3")
	fakeEnv(t, p)
	code, out, _ := run(t, []string{"scan", "--json", root}, nil)
	var got jsonLibrary
	if err := json.Unmarshal([]byte(out), &got); code != 0 || err != nil {
		t.Fatalf("code %d, %v:\n%s", code, err, out)
	}
	if got.Root != root || got.Summary.Tracks != 10 || len(got.Albums) != 4 || len(got.Skipped) != 0 {
		t.Errorf("summary %+v, %d albums", got.Summary, len(got.Albums))
	}
	gold := got.Albums[0]
	if gold.Title != "Gold" || !gold.Protected || !gold.Small || gold.Tracks[0].Title != "Dancing Queen" ||
		!gold.Tracks[0].Protected || !gold.Tracks[1].MaybeProtected || gold.Tracks[0].Error == "" {
		t.Errorf("Gold: %+v", gold)
	}
	wall := got.Albums[2]
	if strings.Join(wall.JB7Folders, "|") != "Pink Floyd   The Wall CD1|Pink Floyd   The Wall CD2" {
		t.Errorf("The Wall on a JB7: %v", wall.JB7Folders)
	}
	if !strings.Contains(out, `"schema": 1`) || !gold.MaybeProtected || !strings.Contains(out, `"skipped": []`) || !strings.Contains(out, `"jb7_plays": true`) {
		t.Errorf("JSON shape:\n%s", out)
	}
}

func TestScanSkippedFolder(t *testing.T) {
	if os.Getuid() == 0 || runtime.GOOS == "windows" {
		t.Skip("root, and Windows, can open a folder chmod 0 locks")
	}
	root, p := testLibrary(t)
	locked := filepath.Join(root, "Locked")
	makeFiles(t, root, "Locked/x/1.mp3")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	fakeEnv(t, p)
	code, _, errOut := run(t, []string{"scan", root}, nil)
	if code != 0 || errOut != "Couldn't open "+locked+": permission denied\n" {
		t.Errorf("code %d, stderr %q", code, errOut)
	}
	code, out, _ := run(t, []string{"scan", "--json", root}, nil)
	if code != 0 || !strings.Contains(out, `"path": "`+locked+`"`) {
		t.Errorf("JSON skipped:\n%s", out)
	}
}

func TestScanEmpty(t *testing.T) {
	fakeEnv(t, fakeProber{})
	code, out, _ := run(t, []string{"scan", t.TempDir()}, nil)
	if code != 0 || !strings.Contains(out, "No music files found.") {
		t.Errorf("code %d:\n%s", code, out)
	}
}

func TestScanErrors(t *testing.T) {
	root, p := testLibrary(t)
	file := filepath.Join(root, "Dido", "No Angel", "01 Here With Me.mp3")
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"scan"}, "accepts 1 arg"},
		{[]string{"scan", "--kind", "spotify", root}, `--kind "spotify": use one of auto, itunes, vinylstudio, folder`},
		{[]string{"scan", "--min-tracks", "0", root}, "--min-tracks 0: use 1 or more"},
		{[]string{"scan", "--drm-list", file, root}, "give a file name ending .csv"},
		{[]string{"scan", filepath.Join(root, "nowhere")}, "can't open " + filepath.Join(root, "nowhere")},
		{[]string{"scan", file}, "isn't a folder"},
		{[]string{"scan", "--drm-list", filepath.Join(root, "no", "such", "dir.csv"), root}, "--drm-list"},
	} {
		fakeEnv(t, p)
		code, out, errOut := run(t, c.args, nil)
		if code != 1 || out != "" || !strings.Contains(errOut, c.want) {
			t.Errorf("%v: code %d, stdout %q, stderr %q; want %q", c.args, code, out, errOut, c.want)
		}
	}
}

func TestScanFFmpegErrors(t *testing.T) {
	root, p := testLibrary(t)
	fakeEnv(t, p)
	env.find = func(string) (ffmpeg.Tools, error) { return ffmpeg.Tools{}, ffmpeg.ErrNotFound }
	if code, _, errOut := run(t, []string{"scan", root}, nil); code != 1 || !strings.Contains(errOut, "brew install ffmpeg") || !strings.Contains(errOut, "same folder as brennan") {
		t.Errorf("not found: code %d, %q", code, errOut)
	}
	env.find = func(string) (ffmpeg.Tools, error) {
		return ffmpeg.Tools{}, &ffmpeg.ConfiguredError{Tried: []string{"/x/ffmpeg", "/x/ffprobe"}}
	}
	if code, _, errOut := run(t, []string{"scan", "--ffmpeg", "/x", root}, nil); code != 1 || !strings.Contains(errOut, "--ffmpeg: the configured ffmpeg isn't usable") {
		t.Errorf("configured: code %d, %q", code, errOut)
	}
	// An ffprobe that starts but can't work stops the scan before it begins.
	fakeEnv(t, p)
	pipeline.Env.Check = func(context.Context, string) error { return errors.New("exec format error") }
	if code, _, errOut := run(t, []string{"scan", root}, nil); code != 1 || errOut != "Error: ffprobe (ffprobe) won't run: exec format error\n" {
		t.Errorf("check: code %d, %q", code, errOut)
	}
	// ffprobe that won't start stops the scan with a clear message.
	fakeEnv(t, fakeProber{errs: map[string]error{"01 Here With Me.mp3": fmt.Errorf("%w: %w", probe.ErrCantRun, exec.ErrNotFound)}})
	if code, _, errOut := run(t, []string{"scan", root}, nil); code != 1 || errOut != "Error: ffprobe (ffprobe) won't run: "+exec.ErrNotFound.Error()+"\n" {
		t.Errorf("can't run: code %d, %q", code, errOut)
	}
}

// Ctrl-C stops the scan, says so, and exits 130.
func TestScanCancelled(t *testing.T) {
	root, p := testLibrary(t)
	fakeEnv(t, p)
	orig := notifyContext
	t.Cleanup(func() { notifyContext = orig })
	notifyContext = func() (context.Context, context.CancelFunc) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		return ctx, cancel
	}
	code, out, errOut := run(t, []string{"scan", root}, nil)
	if code != 130 || out != "" || errOut != "Stopped.\n" {
		t.Errorf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
}

// The real thing: our ffprobe (or the system's) on generated files.
func TestScanRealFFprobe(t *testing.T) {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg on PATH")
	}
	root := t.TempDir()
	dir := filepath.Join(root, "Tone", "Test Album")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i, title := range []string{"One", "Two"} {
		out := filepath.Join(dir, fmt.Sprintf("0%d %s.mp3", i+1, title))
		cmd := exec.Command(ffmpegPath, "-v", "error", "-f", "lavfi", "-i", "sine=d=1", "-metadata", "title="+title, out)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Skipf("ffmpeg can't make an mp3: %v %s", err, b)
		}
	}
	code, out, errOut := run(t, []string{"scan", "--albums", root}, nil)
	if code != 0 || !strings.Contains(out, "2 tracks in 1 album by 1 artist") || !strings.Contains(out, "Tone   Test Album") {
		t.Errorf("code %d, stderr %q:\n%s", code, errOut, out)
	}
}

func TestProgress(t *testing.T) {
	var b bytes.Buffer
	now := time.Unix(0, 0)
	p := newProgress(&b, true, func() time.Time { return now })
	p.report(library.Progress{Phase: library.Finding, Done: 1200})
	p.report(library.Progress{Phase: library.Reading, Done: 1, Total: 1200}) // too soon: not drawn
	now = now.Add(time.Second)
	p.report(library.Progress{Phase: library.Reading, Done: 2, Total: 1200})
	p.report(library.Progress{Phase: library.Reading, Done: 1200, Total: 1200}) // the last is always drawn
	p.done()
	want := "\rFinding music files: 1,200\rReading files: 2 of 1,200 \rReading files: 1,200 of 1,200" +
		"\r" + strings.Repeat(" ", len("Reading files: 1,200 of 1,200")) + "\r"
	if got := b.String(); got != want {
		t.Errorf("progress\n got %q\nwant %q", got, want)
	}

	// Off a terminal, nothing.
	b.Reset()
	q := newProgress(&b, false, time.Now)
	q.report(library.Progress{Phase: library.Finding, Done: 1})
	q.done()
	newProgress(&b, true, time.Now).done() // on, but nothing drawn
	if b.Len() != 0 {
		t.Errorf("wrote %q", b.String())
	}
}

func TestIsTerminal(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if isTerminal(f) || isTerminal(&bytes.Buffer{}) {
		t.Error("a file or buffer isn't a terminal")
	}
	_ = f.Close()
	if isTerminal(f) {
		t.Error("a closed file isn't a terminal")
	}
}

func TestFormatting(t *testing.T) {
	for got, want := range map[string]string{
		count(0): "0", count(999): "999", count(1000): "1,000", count(1234567): "1,234,567",
		plural(1, "album"): "1 album", plural(2000, "track"): "2,000 tracks",
		size(999): "999 bytes", size(1500): "1.5 KB", size(8_100_000_000): "8.1 GB", size(3e15): "3000.0 TB",
		duration(20 * time.Second): "under 1 min", duration(42 * time.Minute): "42 min",
		duration(9*time.Hour + 31*time.Minute): "9 h 31 min", duration(74 * time.Hour): "3 d 2 h",
		bitrates(0, 0): "-", bitrates(320000, 320000): "320k", bitrates(128000, 320000): "128k–320k",
		pipeline.CodecName("alac", true): "Apple Lossless (ALAC)", pipeline.CodecName("pcm_s16le", true): "PCM, as in WAV and AIFF (pcm_s16le), lossless",
		pipeline.CodecName("wavpack", true): "WavPack, lossless", pipeline.CodecName("ape", true): "Monkey's Audio (APE), lossless", pipeline.CodecName("mp2", false): "mp2",
		joinNote("", "b"): "b", joinNote("a", "b"): "a; b",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestScanHelp(t *testing.T) {
	code, out, _ := run(t, []string{"scan", "--help"}, nil)
	for _, want := range []string{"--drm-list FILE", "--min-tracks N", "--ffmpeg LOCATION", "--kind KIND", "auto, itunes, vinylstudio, folder", "It changes nothing."} {
		if code != 0 || !strings.Contains(out, want) {
			t.Errorf("help lacks %q:\n%s", want, out)
		}
	}
}

// --drm-list never overwrites someone's file: only a new .csv, or a list it wrote.
func TestDRMListSafety(t *testing.T) {
	root, p := testLibrary(t)
	fakeEnv(t, p)
	dir := t.TempDir()
	notes := filepath.Join(dir, "notes.csv")
	if err := os.WriteFile(notes, []byte("my notes"), 0o644); err != nil {
		t.Fatal(err)
	}
	txt := filepath.Join(dir, "notes.txt")
	link := filepath.Join(dir, "link.csv")
	if err := os.Symlink(notes, link); err != nil {
		t.Skip("no symlinks:", err)
	}
	for _, path := range []string{notes, txt, link, filepath.Join(dir, "iTunes Library.itl")} {
		code, _, errOut := run(t, []string{"scan", "--drm-list", path, root}, nil)
		if code != 1 || !strings.Contains(errOut, "--drm-list") {
			t.Errorf("%s: code %d, %q", path, code, errOut)
		}
	}
	if b, _ := os.ReadFile(notes); string(b) != "my notes" {
		t.Errorf("notes.csv changed: %q", b)
	}
	// A list it wrote is replaced, and no temp files are left.
	list := filepath.Join(dir, "drm.CSV")
	for range 2 {
		if code, _, errOut := run(t, []string{"scan", "--drm-list", list, root}, nil); code != 0 {
			t.Fatalf("code %d, %q", code, errOut)
		}
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 3 {
		t.Errorf("files left: %v", entries)
	}
	// A folder named .csv isn't a list.
	if err := os.Mkdir(filepath.Join(dir, "d.csv"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := run(t, []string{"scan", "--drm-list", filepath.Join(dir, "d.csv"), root}, nil); code != 1 {
		t.Error("a folder was accepted")
	}
}

func TestWriteDRMListFails(t *testing.T) {
	if err := writeDRMList(filepath.Join(t.TempDir(), "no", "x.csv"), nil); err == nil {
		t.Error("no error for a missing folder")
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "x.csv"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeDRMList(filepath.Join(dir, "x.csv"), nil); err == nil {
		t.Error("renamed over a folder")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("temp file left: %v", entries)
	}
}

// Ctrl-C during the scan: exit 130, and no report or list from a cut-short scan.
func TestScanCancelledMidway(t *testing.T) {
	root, _ := testLibrary(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	fakeEnv(t, cancellingProber{cancel})
	list := filepath.Join(t.TempDir(), "drm.csv")
	err := runScan(ctx, root, scanFlags{kind: "auto", minTracks: 4, drmList: list}, io.Discard, io.Discard)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err %v", err)
	}
	if _, err := os.Stat(list); err == nil {
		t.Error("list written")
	}
}

type cancellingProber struct{ cancel context.CancelFunc }

func (c cancellingProber) Probe(context.Context, string) (probe.Info, error) {
	c.cancel()
	return probe.Info{}, errors.New("signal: interrupt")
}

// The GUI doesn't catch Ctrl-C; commands do.
func TestSignalsOnlyForCommands(t *testing.T) {
	orig := notifyContext
	t.Cleanup(func() { notifyContext = orig })
	calls := 0
	notifyContext = func() (context.Context, context.CancelFunc) {
		calls++
		return context.WithCancel(context.Background())
	}
	run(t, nil, func() error { return nil })
	if calls != 0 {
		t.Error("the GUI path caught signals")
	}
	run(t, []string{"version"}, nil)
	if calls != 1 {
		t.Errorf("%d calls for a command", calls)
	}
}

func TestJSONErrorsAreStable(t *testing.T) {
	root := t.TempDir()
	makeFiles(t, root, "A/B/01 a.mp3")
	fakeEnv(t, fakeProber{errs: map[string]error{"01 a.mp3": errors.New("[mp3 @ 0x7f8e2c004a00] invalid data")}})
	_, out, _ := run(t, []string{"scan", "--json", root}, nil)
	if !strings.Contains(out, `"error": "[mp3] invalid data"`) {
		t.Errorf("error field:\n%s", out)
	}
}

func TestProtectedTypeCantBeConverted(t *testing.T) {
	root, p := testLibrary(t)
	fakeEnv(t, p)
	_, out, _ := run(t, []string{"scan", root}, nil)
	if !strings.Contains(out, "no: can't be converted") {
		t.Errorf("report:\n%s", out)
	}
}

// The check before a scan: a real one against a program that isn't ffprobe.
func TestCheckFFprobe(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	if err := pipeline.Env.Check(ctx, filepath.Join(t.TempDir(), "none")); err == nil {
		t.Error("a missing ffprobe passed the check")
	}
	root, p := testLibrary(t)
	fakeEnv(t, p)
	pipeline.Env.Check = func(context.Context, string) error { cancel(); return errors.New("signal: interrupt") }
	if err := runScan(ctx, root, scanFlags{kind: "auto", minTracks: 4}, io.Discard, io.Discard); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled check: %v", err)
	}
}

func TestEmptyDRMList(t *testing.T) {
	root := t.TempDir()
	makeFiles(t, root, "A/B/01 a.mp3")
	fakeEnv(t, fakeProber{})
	list := filepath.Join(t.TempDir(), "drm.csv")
	_, out, _ := run(t, []string{"scan", "--drm-list", list, root}, nil)
	if !strings.Contains(out, "No copy-protected tracks; "+list+" lists none.") {
		t.Errorf("report:\n%s", out)
	}
}

func TestReason(t *testing.T) {
	plain := errors.New("x")
	if !errors.Is(reason(plain), plain) || reason(&fs.PathError{Op: "open", Path: "/a", Err: plain}).Error() != "x" {
		t.Error("reason")
	}
}
