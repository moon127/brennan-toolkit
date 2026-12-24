package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/moon127/brennan-toolkit/internal/fix"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/probe"
	"github.com/moon127/brennan-toolkit/internal/tagwrite"
)

// fakeTagWriter changes the fake prober's tags, as tagwrite would the files.
type fakeTagWriter struct {
	p         fakeProber
	prev      map[string]probe.Info
	fail      map[string]error // Revert fails for these
	failWrite map[string]error // and Write for these, after its undo is saved
}

func state(i probe.Info) []byte { return fmt.Appendf(nil, "%+v %v", i.Tags, i.HasCover) }

func (w *fakeTagWriter) Write(_ context.Context, path string, in probe.Info, e tagwrite.Edit, commit func(tagwrite.Undo) error) (tagwrite.Undo, probe.Info, error) {
	out := in
	for _, c := range e.Changes {
		switch c.Field {
		case tagwrite.Compilation:
			out.Tags.Compilation = c.Value != ""
		case tagwrite.AlbumArtist:
			out.Tags.AlbumArtist = c.Value
		case tagwrite.Artist:
			out.Tags.Artist = c.Value
		}
	}
	u := tagwrite.Undo{Before: state(in), After: state(out)}
	if err := commit(u); err != nil {
		return tagwrite.Undo{}, probe.Info{}, err
	}
	if err := w.failWrite[filepath.Base(path)]; err != nil {
		return tagwrite.Undo{}, probe.Info{}, err
	}
	w.prev[filepath.Base(path)] = in
	w.p.infos[filepath.Base(path)] = out
	return u, out, nil
}

func (w *fakeTagWriter) Revert(_ context.Context, path string, u tagwrite.Undo, _ string) error {
	name := filepath.Base(path)
	if err := w.fail[name]; err != nil {
		return err
	}
	if string(state(w.p.infos[name])) == string(u.Before) { // as it was already, as tagwrite says
		return nil
	}
	if string(state(w.p.infos[name])) != string(u.After) {
		return tagwrite.ErrChangedSince
	}
	w.p.infos[name] = w.prev[name]
	return nil
}

// fakeFix: the fix library, a fake writer, a log folder of its own, and
// someone at the keyboard.
func fakeFix(t *testing.T) (root string, p fakeProber, w *fakeTagWriter) {
	t.Helper()
	root, p = fixLibrary(t)
	for name, i := range p.infos {
		i.Format = "flac"
		i.AudioStreams = 1
		p.infos[name] = i
	}
	fakeEnv(t, p)
	w = &fakeTagWriter{p: p, prev: map[string]probe.Info{}, fail: map[string]error{}, failWrite: map[string]error{}}
	logs := t.TempDir()
	origFix, origAdd := fixEnv, addEnv
	t.Cleanup(func() { fixEnv, addEnv = origFix, origAdd })
	fixEnv.writer = func(library.Prober, string) fix.Writer { return w }
	fixEnv.logDir = func() (string, error) { return logs, nil }
	addEnv.interactive = func(io.Reader) bool { return true }
	return root, p, w
}

func fixRun(t *testing.T, root string, f fixFlags, stdin string) (string, error) {
	t.Helper()
	var out, errOut strings.Builder
	f.kind = string(library.KindAuto)
	err := runFix(context.Background(), root, f, strings.NewReader(stdin), &out, &errOut)
	return out.String(), err
}

func TestFixApplyAndUndo(t *testing.T) {
	root, p, _ := fakeFix(t)
	// Asked about each fix: no, then stop, changes nothing.
	out, err := fixRun(t, root, fixFlags{apply: true}, "n\ns\n")
	if err != nil || !strings.Contains(out, "Make this change (1 of ") || !strings.HasSuffix(out, "Nothing was changed.\n") {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "    compilation: “1” → (none) (2 tracks)\n") {
		t.Errorf("the change isn't described:\n%s", out)
	}
	// Yes, then stopping, then no at the last question: nothing.
	out, err = fixRun(t, root, fixFlags{apply: true}, "y\ns\nn\n")
	if err != nil || !strings.Contains(out, "Change the tags of 2 files, as you said yes to? [y/N]: Nothing was changed.") {
		t.Fatalf("%v\n%s", err, out)
	}
	// An answer that isn't one is asked again; Enter is no.
	out, err = fixRun(t, root, fixFlags{apply: true}, "yy\n\n")
	if err != nil || !strings.Contains(out, "Please answer y, n, a or s.") || !strings.HasSuffix(out, "Nothing was changed.\n") {
		t.Fatalf("%v\n%s", err, out)
	}
	// Yes to the first, and yes at the end.
	out, err = fixRun(t, root, fixFlags{apply: true}, "y\nmaybe\ny\n")
	if err != nil || !strings.Contains(out, "Changed 2 files in 1 album.\n") || !strings.Contains(out, "brennan fix --undo latest") {
		t.Fatalf("%v\n%s", err, out)
	}
	if i := p.infos["01 White Flag.flac"]; i.Tags.Compilation || i.Tags.AlbumArtist != "Dido" {
		t.Errorf("not changed: %+v", i.Tags)
	}

	// The run is listed, and put back.
	var o strings.Builder
	if err := listRuns(&o); err != nil || !strings.Contains(o.String(), "1. ") || !strings.Contains(o.String(), "2 files changed in 1 album") ||
		!strings.Contains(o.String(), `To put it back: brennan fix --undo "20`) {
		t.Errorf("%v\n%s", err, o.String())
	}
	// Asked first: no answer is no.
	code, stdout, _ := run(t, []string{"fix", "--undo", "latest"}, nil)
	if code != 0 || !strings.Contains(stdout, "changed 2 files in 1 album.\nPut those files' tags back as they were? [y/N]: Nothing was changed.") {
		t.Fatalf("code %d\n%s", code, stdout)
	}
	code, stdout, errOut := run(t, []string{"fix", "--undo", "LATEST", "--yes"}, nil)
	if code != 0 || !strings.Contains(stdout, "Put back 2 files.") {
		t.Fatalf("code %d\n%s\n%s", code, stdout, errOut)
	}
	if i := p.infos["01 White Flag.flac"]; !i.Tags.Compilation || i.Tags.AlbumArtist != "" {
		t.Errorf("not put back: %+v", i.Tags)
	}
	o.Reset()
	if err := listRuns(&o); err != nil || !strings.Contains(o.String(), "all put back") || strings.Contains(o.String(), "To put it back") {
		t.Errorf("%v\n%s", err, o.String())
	}
}

func TestFixApplyAll(t *testing.T) {
	root, p, w := fakeFix(t)
	out, err := fixRun(t, root, fixFlags{apply: true}, "a\ny\n")
	if err != nil || strings.Count(out, "Make this change") != 1 || !strings.Contains(out, "Changed ") {
		t.Fatalf("%v\n%s", err, out)
	}
	if p.infos["02 Stoned.flac"].Tags.Compilation {
		t.Errorf("not fixed: %+v", p.infos["02 Stoned.flac"].Tags)
	}
	// One file can't be put back: said so, and the run fails.
	w.fail["02 Stoned.flac"] = errors.New("it's read-only")
	code, stdout, _ := run(t, []string{"fix", "--undo", "1", "-y"}, nil)
	if code != 1 || !strings.Contains(stdout, "couldn't put back "+filepath.Join("Dido", "Life for Rent", "02 Stoned.flac")+": it's read-only") ||
		!strings.Contains(stdout, "run this again to try them again") {
		t.Errorf("code %d\n%s", code, stdout)
	}
	// ...and is tried again.
	delete(w.fail, "02 Stoned.flac")
	if code, stdout, _ := run(t, []string{"fix", "--undo", "1", "-y"}, nil); code != 0 || !strings.Contains(stdout, "Put back 1 file.") {
		t.Errorf("code %d\n%s", code, stdout)
	}
	if code, stdout, _ := run(t, []string{"fix", "--undo", "1", "-y"}, nil); code != 0 || !strings.Contains(stdout, "has been put back already") {
		t.Errorf("code %d\n%s", code, stdout)
	}
}

func TestFixApplyRefusals(t *testing.T) {
	root, _, _ := fakeFix(t)
	addEnv.interactive = func(io.Reader) bool { return false }
	if _, err := fixRun(t, root, fixFlags{apply: true}, ""); err == nil || !strings.Contains(err.Error(), "add --yes") {
		t.Errorf("no keyboard: %v", err)
	}
	if out, err := fixRun(t, root, fixFlags{apply: true, yes: true, backup: t.TempDir()}, ""); err != nil || !strings.Contains(out, "copied to") {
		t.Errorf("--yes: %v\n%s", err, out)
	}
	music := filepath.Join(t.TempDir(), "Music", "Media.localized", "Music") //nolint:misspell // macOS's own folder name
	makeFiles(t, music, "A/B/01 x.flac")
	if _, err := fixRun(t, music, fixFlags{apply: true, yes: true}, ""); err == nil || !strings.Contains(err.Error(), "Music app") {
		t.Errorf("Music app folder: %v", err)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"fix", "--yes", root}, "--yes and --backup go with --apply"},
		{[]string{"fix", "--runs", root}, "--runs doesn't take a folder"},
		{[]string{"fix", "--undo", "latest", root}, "--undo doesn't take a folder: every run says which folder it changed (brennan fix --undo latest)"},
		{[]string{"fix", "--undo", "7"}, `--undo "7": there's no such run`},
		{[]string{"fix", "--undo", "7", "--backup", "x"}, "--undo doesn't go with --only, --lookup, --backup"},
		{[]string{"fix", "--runs", "--yes"}, "--runs doesn't go with --only, --lookup, --backup or --yes"},
		{[]string{"fix", "--apply", "--json", root}, "--apply and --json can't be used together: choose one"},
		{[]string{"fix", "--apply"}, "say which folder to check"},
		{[]string{"fix", "a", "b"}, "give one folder, not 2"},
		{[]string{"fix", "--apply", "--yes", "--backup", filepath.Join(root, "bk"), root}, "can't be inside"},
	} {
		if code, _, errOut := run(t, c.args, nil); code != 1 || !strings.Contains(errOut, c.want) {
			t.Errorf("%v: code %d, %q", c.args, code, errOut)
		}
	}
}

func TestFixNothingToApply(t *testing.T) {
	root, _, _ := fakeFix(t)
	if out, err := fixRun(t, root, fixFlags{apply: true, only: []string{"no-tags"}}, ""); err != nil || !strings.Contains(out, "There's nothing that can be changed here.") {
		t.Errorf("%v\n%s", err, out)
	}
	var o strings.Builder
	if err := listRuns(&o); err != nil || o.String() != "brennan fix hasn't changed anything yet.\n" {
		t.Errorf("%v %q", err, o.String())
	}
}

func TestDescribeProposal(t *testing.T) {
	var p fix.Proposal
	for i := range 6 {
		p.Changes = append(p.Changes, fix.TrackChange{Track: &library.Track{}, Field: tagwrite.Title, New: fmt.Sprint("t", i)})
	}
	p.Cover = "/a/cover.jpg"
	got := strings.Join(describeProposal(p), "\n")
	if !strings.Contains(got, "title: (none) → “t0” (1 track)") || !strings.Contains(got, "…and 3 more title changes") ||
		!strings.HasSuffix(got, "cover art: cover.jpg") || strings.Contains(got, "t4") {
		t.Errorf("%s", got)
	}
}

// The real thing: tags changed in FLAC files made with our ffmpeg, then put
// back byte for byte.
func TestFixApplyRealFiles(t *testing.T) {
	bins, _ := filepath.Glob(filepath.Join("..", "..", "ffmpeg", "out", "*", "bin"))
	if d := os.Getenv("BRENNAN_TEST_FFMPEG"); d != "" {
		bins = append([]string{d}, bins...)
	}
	var bin string
	for _, b := range bins {
		if exec.Command(filepath.Join(b, "ffmpeg"+exeSuffix()), "-version").Run() == nil {
			bin = b
			break
		}
	}
	if bin == "" { // the system's, as CI has
		if ff, err := exec.LookPath("ffmpeg"); err == nil {
			if _, err := exec.LookPath("ffprobe"); err == nil {
				bin = filepath.Dir(ff)
			}
		}
	}
	if bin == "" {
		if os.Getenv("BRENNAN_REQUIRE_FFMPEG") != "" {
			t.Fatal("no ffmpeg")
		}
		t.Skip("no ffmpeg")
	}
	ff := filepath.Join(bin, "ffmpeg"+exeSuffix())
	root := t.TempDir()
	dir := filepath.Join(root, "Dido", "Life for Rent")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var files []string
	for i, title := range []string{"White Flag", "Stoned"} {
		f := filepath.Join(dir, fmt.Sprintf("%02d %s.flac", i+1, title))
		cmd := exec.Command(ff, "-nostdin", "-v", "error", "-f", "lavfi", "-i", "sine=d=1", "-c:a", "flac",
			"-metadata", "title="+title, "-metadata", "artist=Dido", "-metadata", "album=Life for Rent",
			"-metadata", "compilation=1", "-metadata", fmt.Sprintf("track=%d/2", i+1), "-metadata", "date=2003", f)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, b)
		}
		files = append(files, f)
	}
	orig := map[string][]byte{}
	for _, f := range files {
		orig[f], _ = os.ReadFile(f)
	}
	logs := t.TempDir()
	origFix := fixEnv
	t.Cleanup(func() { fixEnv = origFix })
	fixEnv.logDir = func() (string, error) { return logs, nil }

	code, out, errOut := run(t, []string{"fix", "--apply", "--yes", "--ffmpeg", bin, root}, nil)
	if code != 0 || !strings.Contains(out, "Changed 2 files in 1 album.") {
		t.Fatalf("code %d\n%s\n%s", code, out, errOut)
	}
	info, err := probe.Prober{FFprobe: filepath.Join(bin, "ffprobe"+exeSuffix())}.Probe(context.Background(), files[0])
	if err != nil || info.Tags.Compilation || info.Tags.AlbumArtist != "Dido" || info.Tags.Title != "White Flag" || info.Tags.TrackTotal != 2 {
		t.Errorf("after: %+v %v", info.Tags, err)
	}
	code, out, errOut = run(t, []string{"fix", "--undo", "latest", "--yes", "--ffmpeg", bin}, nil)
	if code != 0 || !strings.Contains(out, "Put back 2 files.") {
		t.Fatalf("code %d\n%s\n%s", code, out, errOut)
	}
	for _, f := range files {
		if b, _ := os.ReadFile(f); !bytes.Equal(b, orig[f]) {
			t.Errorf("%s isn't as it was", filepath.Base(f))
		}
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// Never on a JB7 drive: changing a file there moves it in the album's
// order. Nor a backup there.
func TestFixApplyNotOnJB7(t *testing.T) {
	root, _, w := fakeFix(t)
	drive := t.TempDir()
	makeFiles(t, filepath.Join(drive, "hardfi", "music"), "Dido   Life for Rent/01 White Flag.mp3")
	for _, d := range []string{drive, filepath.Join(drive, "hardfi", "music")} {
		if _, err := fixRun(t, d, fixFlags{apply: true, yes: true}, ""); err == nil || !strings.Contains(err.Error(), "is on a JB7 drive") {
			t.Errorf("%s: %v", d, err)
		}
	}
	if _, err := fixRun(t, root, fixFlags{apply: true, yes: true, backup: filepath.Join(drive, "hardfi", "music", "x")}, ""); err == nil ||
		!strings.Contains(err.Error(), "backup folder") || !strings.Contains(err.Error(), "JB7") {
		t.Errorf("backup: %v", err)
	}
	if len(w.prev) != 0 {
		t.Errorf("changed %v", w.prev)
	}
	// An album reached through a link to the drive.
	link := filepath.Join(root, "On the stick")
	if err := os.Symlink(filepath.Join(drive, "hardfi", "music", "Dido   Life for Rent"), link); err == nil {
		lib := &library.Library{Root: root, Albums: []*library.Album{{Dir: link}}}
		if err := applyFixes(context.Background(), lib, nil, true, "", nil, "", nil, io.Discard); err == nil || !strings.Contains(err.Error(), "JB7") {
			t.Errorf("link: %v", err)
		}
	}
}

func TestFixApplyChecksFirst(t *testing.T) {
	root, _, _ := fakeFix(t)
	// A backup folder that can't be made: said before anything is asked.
	blocker := filepath.Join(t.TempDir(), "file")
	makeFiles(t, filepath.Dir(blocker), "file")
	out, err := fixRun(t, root, fixFlags{apply: true, backup: filepath.Join(blocker, "Before")}, "y\n")
	if err == nil || !strings.Contains(err.Error(), "can't be made (is its drive plugged in") || out != "" {
		t.Errorf("%v\n%s", err, out)
	}
	// A link to the Music app's own folder is that folder.
	music := filepath.Join(t.TempDir(), "Music", "Media", "Music")
	makeFiles(t, music, "A/B/01 x.flac")
	link := filepath.Join(t.TempDir(), "Tunes")
	if os.Symlink(music, link) == nil {
		if _, err := fixRun(t, link, fixFlags{apply: true, yes: true}, ""); err == nil || !strings.Contains(err.Error(), "Music app") {
			t.Errorf("link: %v", err)
		}
	}
}

// Files that can't be written aren't asked about.
func TestFixApplyUnsupported(t *testing.T) {
	root, p, _ := fakeFix(t)
	for name, i := range p.infos {
		i.Codec, i.Format = "alac", "mov,mp4,m4a,3gp,3g2,mj2"
		p.infos[name] = i
	}
	out, err := fixRun(t, root, fixFlags{apply: true}, "y\n")
	if err != nil || strings.Contains(out, "Make this change") || !strings.Contains(out, "files can't be changed here: it's named .flac, but it's really an Apple Lossless (M4A) file.") ||
		!strings.Contains(out, "There's nothing that can be changed here.") {
		t.Errorf("%v\n%s", err, out)
	}
}

// A file that couldn't be changed fails the run (exit 1), and a change that
// failed after its undo was saved is listed, and put back.
func TestFixApplyFailure(t *testing.T) {
	root, _, w := fakeFix(t)
	w.failWrite["02 Stoned.flac"] = errors.New("the disk is full")
	out, err := fixRun(t, root, fixFlags{apply: true, yes: true}, "")
	if err == nil || err.Error() != "1 file couldn't be changed" || !strings.Contains(out, "couldn't change "+filepath.Join("Dido", "Life for Rent", "02 Stoned.flac")) {
		t.Fatalf("%v\n%s", err, out)
	}
	var o strings.Builder
	if err := listRuns(&o); err != nil || !strings.Contains(o.String(), "2 files changed in 1 album") || !strings.Contains(o.String(), "To put it back") {
		t.Errorf("%v\n%s", err, o.String())
	}
	if code, stdout, _ := run(t, []string{"fix", "--undo", "latest", "-y"}, nil); code != 0 || !strings.Contains(stdout, "Put back 2 files") {
		t.Errorf("code %d\n%s", code, stdout)
	}
	// Undo without anyone at the keyboard needs --yes.
	if _, err := fixRun(t, root, fixFlags{apply: true, yes: true}, ""); err == nil {
		t.Fatal("expected the failure again")
	}
	addEnv.interactive = func(io.Reader) bool { return false }
	if code, _, errOut := run(t, []string{"fix", "--undo", "latest"}, nil); code != 1 || !strings.Contains(errOut, "add --yes") {
		t.Errorf("code %d %s", code, errOut)
	}
}

// --undo latest is the newest run with something to put back.
func TestFixUndoLatest(t *testing.T) {
	root, p, _ := fakeFix(t)
	if _, err := fixRun(t, root, fixFlags{apply: true, yes: true}, ""); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := run(t, []string{"fix", "--undo", "latest", "-y"}, nil); code != 0 {
		t.Fatal(code)
	}
	if code, stdout, _ := run(t, []string{"fix", "--undo", "latest", "-y"}, nil); code != 0 || !strings.Contains(stdout, "There's nothing to put back") {
		t.Errorf("code %d\n%s", code, stdout)
	}
	if !p.infos["01 White Flag.flac"].Tags.Compilation {
		t.Error("not put back")
	}
}

func TestFixReportMusicApp(t *testing.T) {
	lib := &library.Library{Root: filepath.Join("/u", "Music", "Media", "Music"), Albums: []*library.Album{{Dir: "/u/Music/Media/Music/A/B", Artist: "A", Title: "B"}}}
	var o strings.Builder
	writeFixReport(&o, lib, []fix.Problem{{Album: lib.Albums[0], Kind: fix.Kinds()[0]}}, []fix.Proposal{{Album: lib.Albums[0]}}, nil, false, false)
	if !strings.Contains(o.String(), "make these fixes there") || strings.Contains(o.String(), "add --apply") {
		t.Errorf("%s", o.String())
	}
}
