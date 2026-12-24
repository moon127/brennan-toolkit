package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"

	"github.com/moon127/brennan-toolkit/internal/discogs"
	"github.com/moon127/brennan-toolkit/internal/ffmpeg"
	"github.com/moon127/brennan-toolkit/internal/fix"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/probe"
	"github.com/moon127/brennan-toolkit/internal/settings"
	"github.com/moon127/brennan-toolkit/internal/tagwrite"
)

// tagFiles is a fake prober and tag writer sharing one set of tags, by file
// name, as ffprobe and tagwrite would share the files.
type tagFiles struct {
	mu    sync.Mutex
	infos map[string]probe.Info
	prev  map[string]probe.Info
	fail  map[string]error // Write fails for these
}

func (f *tagFiles) Probe(_ context.Context, path string) (probe.Info, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.infos[filepath.Base(path)], nil
}

func tagState(i probe.Info) []byte { return fmt.Appendf(nil, "%+v %v", i.Tags, i.HasCover) }

func (f *tagFiles) Write(_ context.Context, path string, in probe.Info, e tagwrite.Edit, commit func(tagwrite.Undo) error) (tagwrite.Undo, probe.Info, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	name := filepath.Base(path)
	if err := f.fail[name]; err != nil {
		return tagwrite.Undo{}, probe.Info{}, err
	}
	out := in
	for _, c := range e.Changes {
		switch c.Field {
		case tagwrite.Compilation:
			out.Tags.Compilation = c.Value != ""
		case tagwrite.AlbumArtist:
			out.Tags.AlbumArtist = c.Value
		case tagwrite.Year:
			_, _ = fmt.Sscan(c.Value, &out.Tags.Year)
		}
	}
	u := tagwrite.Undo{Before: tagState(in), After: tagState(out)}
	if err := commit(u); err != nil {
		return tagwrite.Undo{}, probe.Info{}, err
	}
	f.prev[name], f.infos[name] = in, out
	return u, out, nil
}

func (f *tagFiles) Revert(_ context.Context, path string, u tagwrite.Undo, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	name := filepath.Base(path)
	if string(tagState(f.infos[name])) != string(u.After) {
		return tagwrite.ErrChangedSince
	}
	f.infos[name] = f.prev[name]
	return nil
}

// fixFakes: a music folder with a one-artist "compilation" (two tracks) and
// an album with no year, read through tagFiles.
func fixFakes(t *testing.T) (*fakes, *tagFiles) {
	t.Helper()
	f := &fakes{music: t.TempDir(), store: settings.Store{Dir: t.TempDir()}}
	tf := &tagFiles{infos: map[string]probe.Info{}, prev: map[string]probe.Info{}, fail: map[string]error{}}
	add := func(rel string, n int, album string, year int, comp bool) {
		path := filepath.Join(f.music, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(rel), 0o644); err != nil {
			t.Fatal(err)
		}
		tf.infos[filepath.Base(path)] = probe.Info{Codec: "mp3", Format: "mp3", AudioStreams: 1, Duration: time.Minute, HasCover: true,
			Tags: probe.Tags{Track: n, Title: "t", Artist: "Dido", Album: album, Year: year, Compilation: comp}}
	}
	add("Dido/Life for Rent/01 White Flag.mp3", 1, "Life for Rent", 2003, true)
	add("Dido/Life for Rent/02 Stoned.mp3", 2, "Life for Rent", 2003, true)
	add("Dido/No Angel/01 Here With Me.mp3", 1, "No Angel", 0, false)
	f.env = Env{
		PickFolder: func(title, _ string) (string, error) {
			if strings.Contains(title, "backup") {
				return filepath.Join(filepath.Dir(f.music), "Backups"), nil
			}
			return f.music, nil
		},
		Settings: &f.store,
		Tools: func(context.Context, string) (ffmpeg.Tools, library.Prober, error) {
			return ffmpeg.Tools{FFmpeg: "ffmpeg", FFprobe: "ffprobe"}, tf, nil
		},
		Scan:      library.Scan,
		FixWriter: func(library.Prober, string) fix.Writer { return tf },
		Lookup:    func(string, string) fix.Service { return nil },
	}
	return f, tf
}

func openFix(t *testing.T, f *fakes) (*Home, *mainLoop) {
	t.Helper()
	m := fakeMain(t)
	h := NewHome(test.NewTempApp(t), f.env)
	h.Window.Show()
	test.Tap(h.FixButton)
	if h.Fix == nil {
		t.Fatal("no Fix screen")
	}
	return h, m
}

// dismiss closes the window's top dialog.
func dismiss(h *Home) {
	o := h.Window.Canvas().Overlays()
	o.Top().Hide()
	o.Remove(o.Top())
}

func TestFixFlow(t *testing.T) {
	f, tf := fixFakes(t)
	h, m := openFix(t, f)
	x := h.Fix
	if x.Token.Visible() || x.NoBackup.Visible() || x.Backup.Text != noBackup {
		t.Error("the token box or No backup shows at first")
	}
	// No folder yet.
	test.Tap(x.Check)
	m.until(t, "the dialog", func() bool { return h.Window.Canvas().Overlays().Top() != nil })
	if got := text(h.Window.Canvas().Overlays().Top()); !strings.Contains(got, "Choose your music folder first") {
		t.Error(got)
	}
	dismiss(h)
	test.Tap(x.ChooseFolder)
	m.until(t, "the folder", func() bool { return x.Folder.Text == f.music })
	test.Tap(x.ChooseBackup)
	m.until(t, "the backup folder", func() bool { return x.Backup.Text != noBackup })
	if !x.NoBackup.Visible() {
		t.Error("no way back to no backup")
	}

	test.Tap(x.Check)
	run := x.Run
	m.until(t, "the check", run.Close.Visible)
	out := run.Text()
	for _, want := range []string{
		"Various Artists – Life for Rent",
		"    Proposed: Make it an album by “Dido”, not a compilation",
		"Checked 2 albums: 2 albums to look at.",
		"Nothing has been changed yet. Choose Review the fixes",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if run.Close.Text != "Review the fixes" || x.Review == nil {
		t.Fatalf("no review: %q", run.Close.Text)
	}
	test.Tap(run.Close)
	r := x.Review
	if h.Window.Content() != r.Content {
		t.Fatal("the review isn't shown")
	}
	// Back to the Fix screen, and to the review again.
	test.Tap(button(r.Content, "Back"))
	if h.Window.Content() != x.Content || !x.ReviewAgain.Visible() {
		t.Fatal("no way back to the review")
	}
	test.Tap(x.ReviewAgain)
	if h.Window.Content() != r.Content {
		t.Fatal("the review isn't shown again")
	}
	// Nothing ticked at first.
	if r.Count.Text != "Nothing ticked" || !r.Go.Disabled() || len(r.Chosen()) != 0 {
		t.Errorf("ticked at first: %q", r.Count.Text)
	}
	if len(r.Kinds) != 1 || r.Kinds[0].Text != "Marked as a compilation, but one artist's (1 fix)" {
		t.Fatalf("kinds: %d %q", len(r.Kinds), r.Kinds[0].Text)
	}
	// A whole kind ticks its fixes; their parts can then be left out.
	r.Kinds[0].SetChecked(true)
	it := r.Items[0]
	if !it.On.Checked || r.Count.Text != "2 files to change" || r.Go.Disabled() {
		t.Errorf("kind tick: %v %q", it.On.Checked, r.Count.Text)
	}
	if len(it.Parts) != 2 || it.Parts[0].Disabled() || it.Lines[0].Text != "compilation: “1” → (none) (2 tracks)" {
		t.Fatalf("parts: %d %q", len(it.Parts), it.Lines[0].Text)
	}
	it.Parts[1].SetChecked(false) // the album artist left out
	if ch := r.Chosen(); len(ch) != 1 || len(ch[0].Changes) != 2 || ch[0].Changes[0].Field != tagwrite.Compilation {
		t.Errorf("chosen: %+v", ch)
	}
	// Unticking the fix disables its parts.
	it.On.SetChecked(false)
	if !it.Parts[0].Disabled() || !r.Go.Disabled() {
		t.Error("parts still enabled with the fix unticked")
	}
	it.On.SetChecked(true)

	test.Tap(r.Go)
	m.until(t, "the confirm", func() bool { return overlayButton(h.Window, "Make the changes") != nil })
	if got := text(h.Window.Canvas().Overlays().Top()); !strings.Contains(got, "Change the tags of 2 files, as you ticked?") ||
		!strings.Contains(got, "Each file is copied to "+x.Backup.Text+" first.") {
		t.Error(got)
	}
	test.Tap(overlayButton(h.Window, "Make the changes"))
	run = x.Run
	m.until(t, "the fix", run.Close.Visible)
	if run.Status.Text != "Finished." || !strings.Contains(run.Text(), "Changed 2 files in 1 album.") ||
		!strings.Contains(run.Text(), "choose Put back a run on the Fix my music screen") {
		t.Errorf("%q\n%s", run.Status.Text, run.Text())
	}
	if tf.infos["01 White Flag.mp3"].Tags.Compilation || tf.infos["01 White Flag.mp3"].Tags.AlbumArtist != "" {
		t.Errorf("tags: %+v", tf.infos["01 White Flag.mp3"].Tags)
	}
	if _, err := os.Stat(x.Backup.Text); err != nil {
		t.Error("no backup folder:", err)
	}
	test.Tap(run.Close)
	if h.Window.Content() != x.Content || x.Review != nil || x.ReviewAgain.Visible() {
		t.Error("not back on the Fix screen, with the old review gone")
	}

	// Remembered: the folder and the backup folder.
	saved, _ := f.store.Load()
	if saved.Fix.Folder != f.music || saved.Fix.Backup != x.Backup.Text {
		t.Errorf("remembered %+v", saved.Fix)
	}

	// Put it back.
	test.Tap(x.PutBack)
	m.until(t, "the runs", func() bool { return overlayButton(h.Window, "Put it back") != nil })
	if rg := radio(h.Window.Canvas().Overlays().Top()); rg == nil || len(rg.Options) != 1 || !strings.HasSuffix(rg.Options[0], filepath.Base(f.music)+": 2 files in 1 album") ||
		rg.Selected != rg.Options[0] {
		t.Errorf("runs: %+v", rg)
	}
	test.Tap(overlayButton(h.Window, "Put it back"))
	run = x.Run
	m.until(t, "the undo", run.Close.Visible)
	if run.Status.Text != "Finished." || !strings.Contains(run.Text(), "Put back 2 files.") {
		t.Errorf("%q\n%s", run.Status.Text, run.Text())
	}
	if !tf.infos["01 White Flag.mp3"].Tags.Compilation {
		t.Error("not put back")
	}
	test.Tap(run.Close)
	// Nothing left to put back.
	test.Tap(x.PutBack)
	m.until(t, "the note", func() bool { return h.Window.Canvas().Overlays().Top() != nil })
	if got := text(h.Window.Canvas().Overlays().Top()); !strings.Contains(got, "There's nothing to put back") {
		t.Error(got)
	}
}

func TestFixSomeFail(t *testing.T) {
	f, tf := fixFakes(t)
	tf.fail["02 Stoned.mp3"] = errors.New("the disk gave an error")
	h, m := openFix(t, f)
	x := h.Fix
	x.Folder.SetText(f.music)
	test.Tap(x.Check)
	m.until(t, "the check", x.Run.Close.Visible)
	test.Tap(x.Run.Close)
	x.Review.Items[0].On.SetChecked(true)
	test.Tap(x.Review.Go)
	m.until(t, "the confirm", func() bool { return overlayButton(h.Window, "Make the changes") != nil })
	if got := text(h.Window.Canvas().Overlays().Top()); !strings.Contains(got, "No backup copies are made") {
		t.Error(got)
	}
	test.Tap(overlayButton(h.Window, "Make the changes"))
	run := x.Run
	m.until(t, "the fix", run.Close.Visible)
	if run.Status.Text != fixNotes.partly || !strings.Contains(run.Text(), "couldn't change "+filepath.Join("Dido", "Life for Rent", "02 Stoned.mp3")+": the disk gave an error") {
		t.Errorf("%q\n%s", run.Status.Text, run.Text())
	}
}

func TestFixNothingToChange(t *testing.T) {
	f, tf := fixFakes(t)
	// M4A files: listed, but nothing can be changed here.
	for name, i := range tf.infos {
		i.Format, i.Codec = "mov,mp4,m4a,3gp,3g2,mj2", "aac"
		tf.infos[name] = i
	}
	h, m := openFix(t, f)
	x := h.Fix
	x.Folder.SetText(f.music)
	test.Tap(x.Check)
	m.until(t, "the check", x.Run.Close.Visible)
	out := x.Run.Text()
	if x.Review != nil || x.Run.Close.Text != "Done" || !strings.Contains(out, "2 files can't be changed here: it's named .mp3, but it's really an M4A file.") ||
		!strings.Contains(out, "Nothing was changed. Fix the tags in the program you keep your music in") {
		t.Errorf("%q\n%s", x.Run.Close.Text, out)
	}
	test.Tap(x.Run.Close)
	if h.Window.Content() != x.Content {
		t.Error("not back on the Fix screen")
	}
}

func TestFixRefusedFolder(t *testing.T) {
	f, _ := fixFakes(t)
	// The Music app's own folder: the list, but no fixes made here.
	media := filepath.Join(f.music, "Music", "Media.localized", "Music") //nolint:misspell // macOS's own folder name
	if err := os.MkdirAll(media, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(f.music, "Dido"), filepath.Join(media, "Dido")); err != nil {
		t.Fatal(err)
	}
	h, m := openFix(t, f)
	x := h.Fix
	x.Folder.SetText(media)
	x.Lookup.SetSelected(lookupChoices[1].label) // not looked up: it would be for nothing
	test.Tap(x.Check)
	m.until(t, "the check", x.Run.Close.Visible)
	out := x.Run.Text()
	if x.Review != nil || !strings.Contains(out, "The fixes can't be made here: this looks like the Music app's") || strings.Contains(out, "Looking up") ||
		!strings.Contains(out, "The albums aren't looked up: this looks like the Music app's") {
		t.Error(out)
	}
}

func TestFixRefusedNoProposals(t *testing.T) {
	// The Music app's folder, with problems but no fixes proposed: still says why.
	f, tf := fixFakes(t)
	for name, i := range tf.infos {
		i.Tags.Compilation = false
		tf.infos[name] = i
	}
	media := filepath.Join(f.music, "Music", "Media.localized", "Music") //nolint:misspell // macOS's own folder name
	if err := os.MkdirAll(media, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(f.music, "Dido"), filepath.Join(media, "Dido")); err != nil {
		t.Fatal(err)
	}
	h, m := openFix(t, f)
	x := h.Fix
	x.Folder.SetText(media)
	test.Tap(x.Check)
	m.until(t, "the check", x.Run.Close.Visible)
	if out := x.Run.Text(); !strings.Contains(out, "No fixes can be made here: this looks like the Music app's") || x.Review != nil {
		t.Error(out)
	}
}

func TestFixNoAlbums(t *testing.T) {
	f, _ := fixFakes(t)
	empty := t.TempDir()
	f.env.PickFolder = func(string, string) (string, error) { return empty, nil }
	h, m := openFix(t, f)
	x := h.Fix
	x.Folder.SetText(empty)
	test.Tap(x.Check)
	m.until(t, "the check", x.Run.Close.Visible)
	if !strings.Contains(x.Run.Text(), "No albums found in "+empty) || x.Review != nil {
		t.Error(x.Run.Text())
	}
}

func TestFixChecksFirst(t *testing.T) {
	f, _ := fixFakes(t)
	h, m := openFix(t, f)
	x := h.Fix
	// A folder that's gone.
	x.Folder.SetText(filepath.Join(f.music, "gone"))
	test.Tap(x.Check)
	m.until(t, "the dialog", func() bool { return h.Window.Canvas().Overlays().Top() != nil })
	if got := text(h.Window.Canvas().Overlays().Top()); !strings.Contains(got, "choose the folder again") {
		t.Error(got)
	}
	dismiss(h)
	// Discogs needs a token, of letters and digits.
	x.Folder.SetText(f.music)
	x.Lookup.SetSelected(lookupChoices[2].label)
	if !x.Token.Visible() {
		t.Error("no token box for Discogs")
	}
	for _, tok := range []string{"", "has space"} {
		x.Token.SetText(tok)
		test.Tap(x.Check)
		m.until(t, "the dialog", func() bool { return h.Window.Canvas().Overlays().Top() != nil })
		if got := text(h.Window.Canvas().Overlays().Top()); !strings.Contains(got, "Paste your Discogs personal access token") {
			t.Error(got)
		}
		dismiss(h)
	}
	x.Lookup.SetSelected(lookupChoices[0].label)
	if x.Token.Visible() {
		t.Error("the token box shows without Discogs")
	}
	// No backup again.
	x.Backup.SetText("/somewhere")
	x.shown()
	test.Tap(x.NoBackup)
	if x.Backup.Text != noBackup || x.NoBackup.Visible() {
		t.Error("No backup didn't")
	}
	// ffmpeg can't be found: said at the end.
	f.env.Tools = func(context.Context, string) (ffmpeg.Tools, library.Prober, error) {
		return ffmpeg.Tools{}, nil, errNoFFmpeg
	}
	x.env = f.env
	test.Tap(x.Check)
	m.until(t, "the check", x.Run.Close.Visible)
	if !strings.Contains(x.Run.Text(), "can't find ffmpeg") {
		t.Error(x.Run.Text())
	}
}

// lookupService is a fake lookup service: one release, or an error.
type lookupService struct {
	release fix.Release
	err     error
}

func (s lookupService) Source() fix.Source { return fix.FromDiscogs }

func (s lookupService) Search(context.Context, string, string) ([]fix.Candidate, error) {
	if s.err != nil {
		return nil, s.err
	}
	return []fix.Candidate{{ID: "1", Title: s.release.Title, Artist: s.release.Artist}}, nil
}

func (s lookupService) Release(context.Context, string) (fix.Release, error) { return s.release, nil }

func (s lookupService) CoverArt(context.Context, fix.Release) ([]byte, string, error) {
	return nil, "", errors.New("no picture")
}

func TestFixLookup(t *testing.T) {
	f, _ := fixFakes(t)
	var source, token string
	f.env.Lookup = func(s, tok string) fix.Service {
		source, token = s, tok
		return lookupService{release: fix.Release{Source: fix.FromDiscogs, ID: "1", Title: "No Angel", Artist: "Dido", Year: "1999",
			Discs: [][]fix.ReleaseTrack{{{Title: "Here With Me", Artist: "Dido", Length: time.Minute}}}}}
	}
	h, m := openFix(t, f)
	x := h.Fix
	x.Folder.SetText(f.music)
	x.Lookup.SetSelected(lookupChoices[2].label)
	x.Token.SetText(" abc123 ")
	test.Tap(x.Check)
	m.until(t, "the check", x.Run.Close.Visible)
	out := x.Run.Text()
	if source != lookupDiscogs || token != "abc123" || !strings.Contains(out, "Looking up 2 albums on Discogs") ||
		!strings.Contains(out, "Proposed: Fill in what's missing from Discogs's “No Angel”") {
		t.Errorf("%s %q\n%s", source, token, out)
	}
	if saved, _ := f.store.Load(); saved.Fix.DiscogsToken != "abc123" {
		t.Errorf("token not kept: %q", saved.Fix.DiscogsToken)
	}
	var looked *ReviewItem
	for _, it := range x.Review.Items {
		if it.Proposal.Kind == fix.LookedUp {
			looked = it
		}
	}
	if looked == nil || !strings.Contains(x.Review.Kinds[len(x.Review.Kinds)-1].Text, "Looked up online") {
		t.Fatal("no looked-up fix to review")
	}

	// A refused token stops, naming the box.
	f.env.Lookup = func(string, string) fix.Service { return lookupService{err: discogs.ErrBadToken} }
	x.env = f.env
	test.Tap(x.Run.Close)
	test.Tap(button(x.Review.Content, "Back"))
	test.Tap(x.Check)
	m.until(t, "the check", x.Run.Close.Visible)
	if !strings.Contains(x.Run.Text(), "Discogs didn't accept the token in "+tokenFrom) {
		t.Error(x.Run.Text())
	}
}

func TestFixCleanLibrary(t *testing.T) {
	f, tf := fixFakes(t)
	for name, i := range tf.infos {
		i.Tags.Compilation, i.Tags.Year = false, 2003
		tf.infos[name] = i
	}
	h, m := openFix(t, f)
	x := h.Fix
	x.Folder.SetText(f.music)
	test.Tap(x.Check)
	m.until(t, "the check", x.Run.Close.Visible)
	if out := x.Run.Text(); !strings.Contains(out, "Checked 2 albums: nothing looks wrong.") || strings.Contains(out, "Nothing was changed") || x.Review != nil {
		t.Error(out)
	}
}

func TestFixReviewFitsTheWindow(t *testing.T) {
	// Long titles, many of them: the review stays as wide as the window.
	f, _ := fixFakes(t)
	h, _ := openFix(t, f)
	lib, err := library.Scan(context.Background(), f.music, library.Options{Prober: &tagFiles{infos: map[string]probe.Info{}}})
	if err != nil {
		t.Fatal(err)
	}
	a := lib.Albums[0]
	var changes []fix.TrackChange
	for _, tr := range a.Tracks {
		changes = append(changes, fix.TrackChange{Track: tr, Field: tagwrite.Title, Old: strings.Repeat("A very long old title ", 10),
			New: strings.Repeat("An even longer new title ", 10)})
	}
	p := fix.Proposal{Album: a, Kind: fix.LookedUp, Source: fix.FromMusicBrainz, What: strings.Repeat("Change what differs ", 20),
		Changes: changes, Cover: filepath.Join(t.TempDir(), "musicbrainz-1.jpg")}
	r := newReview(h.Fix, lib, []fix.Proposal{p}, nil, "")
	if w := r.Content.MinSize().Width; w > 860 {
		t.Errorf("the review is %v wide", w)
	}
	if got := r.Items[0].Lines[len(r.Items[0].Lines)-1].Text; got != "cover art: the picture from MusicBrainz" {
		t.Error(got)
	}
}

// A fix from a release it isn't sure of says so (once), as one changing set
// tags does; neither starts ticked.
func TestFixReviewWarns(t *testing.T) {
	f, _ := fixFakes(t)
	h, _ := openFix(t, f)
	lib, err := library.Scan(context.Background(), f.music, library.Options{Prober: &tagFiles{infos: map[string]probe.Info{}}})
	if err != nil {
		t.Fatal(err)
	}
	a := lib.Albums[0]
	change := []fix.TrackChange{{Track: a.Tracks[0], Field: tagwrite.Year, New: "2019"}}
	props := []fix.Proposal{
		{Album: a, Kind: fix.LookedUp, What: "Fill in (it may not be this album, so check each change)", Changes: change, Unsure: true, Replaces: true},
		{Album: a, Kind: fix.LookedUp, What: "Change what differs", Changes: change, Replaces: true},
	}
	r := newReview(h.Fix, lib, props, nil, "")
	got := text(r.Content)
	if strings.Count(got, "check each") != 2 || !strings.Contains(got, "Change what differs. This changes tags that are set already") ||
		strings.Contains(got, "check each change. This changes") || r.Items[0].On.Checked || r.Items[1].On.Checked {
		t.Error(got)
	}
	// A kind's box leaves out the unsure one: it's ticked after a look.
	if len(r.Kinds) != 1 || !strings.Contains(r.Kinds[0].Text, "(1 fix)") {
		t.Fatalf("kinds %d", len(r.Kinds))
	}
	r.Kinds[0].SetChecked(true)
	if r.Items[0].On.Checked || !r.Items[1].On.Checked {
		t.Error("the kind's box ticked the unsure fix")
	}
	only := newReview(h.Fix, lib, props[:1], nil, "")
	if len(only.Kinds) != 0 {
		t.Error("a box for unsure fixes alone")
	}
}

func TestFixBadBackupKeepsTheReview(t *testing.T) {
	f, _ := fixFakes(t)
	h, m := openFix(t, f)
	x := h.Fix
	x.Folder.SetText(f.music)
	x.Backup.SetText(filepath.Join(f.music, "Backups")) // inside the music folder
	test.Tap(x.Check)
	m.until(t, "the check", x.Run.Close.Visible)
	test.Tap(x.Run.Close)
	r := x.Review
	r.Kinds[0].SetChecked(true)
	test.Tap(r.Go)
	m.until(t, "the error", func() bool { return h.Window.Canvas().Overlays().Top() != nil })
	if got := text(h.Window.Canvas().Overlays().Top()); !strings.Contains(got, "can't be inside") || h.Window.Content() != r.Content || !r.Items[0].On.Checked {
		t.Error(got)
	}
}

func TestFixNeedsSettings(t *testing.T) {
	f, _ := fixFakes(t)
	f.env.Settings = nil
	h, m := openFix(t, f)
	x := h.Fix
	x.Folder.SetText(f.music)
	for _, b := range []func(){func() { test.Tap(x.Check) }, func() { test.Tap(x.PutBack) }} {
		b()
		m.until(t, "the error", func() bool { return h.Window.Canvas().Overlays().Top() != nil })
		if got := text(h.Window.Canvas().Overlays().Top()); !strings.Contains(got, "find the settings folder, where the record") || x.Run != nil {
			t.Error(got)
		}
		dismiss(h)
	}
}

func TestFixRunsListed(t *testing.T) {
	// Many runs scroll; a log that can't be read is said.
	f, _ := fixFakes(t)
	h, m := openFix(t, f)
	x := h.Fix
	dir, _ := x.logDir()
	if err := os.MkdirAll(filepath.Join(dir, "broken"), 0o755); err != nil {
		t.Fatal(err)
	}
	test.Tap(x.PutBack)
	m.until(t, "the note", func() bool { return h.Window.Canvas().Overlays().Top() != nil })
	if got := text(h.Window.Canvas().Overlays().Top()); !strings.Contains(got, "The record of 1 run in "+dir+" can't be read, so it's not listed.") {
		t.Error(got)
	}
	l := &fix.Log{Root: "/Users/sam/Music/a folder with a very long name indeed/and another inside it"}
	if got := runLabel(l); !strings.HasPrefix(got[strings.Index(got, ", ")+2:], "…") || len([]rune(got)) > 90 {
		t.Error(got)
	}
}

func TestFixKeepsTheToken(t *testing.T) {
	// The box is empty (say the settings couldn't be read when the screen
	// opened), but Discogs isn't used: the saved token stays.
	f, _ := fixFakes(t)
	h, m := openFix(t, f)
	saved, _ := f.store.Load()
	saved.Fix.DiscogsToken = "abc123"
	if err := f.store.Save(saved); err != nil {
		t.Fatal(err)
	}
	x := h.Fix
	x.Folder.SetText(f.music)
	x.Token.SetText("")
	test.Tap(x.Check)
	m.until(t, "the check", x.Run.Close.Visible)
	if saved, _ := f.store.Load(); saved.Fix.DiscogsToken != "abc123" || saved.Fix.Folder != f.music {
		t.Errorf("%+v", saved.Fix)
	}
}

// stopAt is a lookup service that presses Stop at its second search.
type stopAt struct {
	lookupService
	stop func()
	n    int
}

func (s *stopAt) Search(ctx context.Context, artist, title string) ([]fix.Candidate, error) {
	if s.n++; s.n == 2 {
		s.stop()
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return s.lookupService.Search(ctx, artist, title)
}

func TestFixLookupStopped(t *testing.T) {
	// Stopped during the lookups: what was found is listed, no review.
	f, _ := fixFakes(t)
	h, m := openFix(t, f)
	x := h.Fix
	s := &stopAt{lookupService: lookupService{release: fix.Release{Source: fix.FromDiscogs, ID: "1", Title: "No Angel", Artist: "Dido",
		Year: "1999", Discs: [][]fix.ReleaseTrack{{{Title: "Here With Me", Artist: "Dido", Length: time.Minute}}}}}}
	s.stop = func() { onMain(func() { test.Tap(x.Run.Stop) }) }
	f.env.Lookup = func(string, string) fix.Service { return s }
	x.env = f.env
	x.Folder.SetText(f.music)
	x.Lookup.SetSelected(lookupChoices[1].label)
	test.Tap(x.Check)
	m.until(t, "the check", x.Run.Close.Visible)
	out := x.Run.Text()
	if x.Run.Status.Text != checkNotes.stopped || x.Review != nil || !strings.Contains(out, "Lookups stopped: you stopped them, so 1 album wasn't looked up.") ||
		!strings.Contains(out, "Proposed: Fill in what's missing from Discogs's “No Angel”") {
		t.Errorf("%q\n%s", x.Run.Status.Text, out)
	}
}

func TestSaveSettingsKeepsAnUnreadableFile(t *testing.T) {
	m := fakeMain(t)
	w := test.NewTempApp(t).NewWindow("")
	dir := t.TempDir()
	st := settings.Store{Dir: dir}
	// A settings "file" that's a folder can't be read: left alone, and said.
	if err := os.Mkdir(filepath.Join(dir, "settings.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	changed := false
	saveSettings(Env{Settings: &st}, w, func(*settings.Settings) { changed = true })
	m.until(t, "the error", func() bool { return w.Canvas().Overlays().Top() != nil })
	if changed || !strings.Contains(text(w.Canvas().Overlays().Top()), "so your choices weren't saved") {
		t.Error("saved over a file it couldn't read")
	}
	// A damaged one is replaced.
	dir = t.TempDir()
	st = settings.Store{Dir: dir}
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	saveSettings(Env{Settings: &st}, w, func(s *settings.Settings) { s.Fix.Folder = "/music" })
	if s, err := st.Load(); err != nil || s.Fix.Folder != "/music" {
		t.Error(s, err)
	}
	// No settings at all: nothing to do.
	saveSettings(Env{}, w, func(*settings.Settings) { t.Error("changed with no settings") })
}
