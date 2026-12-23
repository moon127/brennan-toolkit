package ui

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/ffmpeg"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/pipeline"
	"github.com/moon127/brennan-toolkit/internal/probe"
	"github.com/moon127/brennan-toolkit/internal/shrink"
)

// fakeConverter "converts" by writing "converted".
type fakeConverter struct{}

func (fakeConverter) Check(context.Context, []encode.Target) error { return nil }

func (fakeConverter) Encode(ctx context.Context, _ string, _ probe.Info, out string, _ encode.Target) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	return 9, os.WriteFile(out, []byte("converted"), 0o644)
}

func (fakeConverter) Verify(context.Context, string, probe.Info, string, encode.Target) error {
	return nil
}

// shrinkFakes turns the fake music into WAVs, with a fake converter.
func shrinkFakes(t *testing.T) *fakes {
	t.Helper()
	f := newFakes(t)
	lib, _ := f.env.Scan(context.Background(), f.music, library.Options{Progress: func(library.Progress) {}})
	for _, a := range lib.Albums {
		for _, tr := range a.Tracks {
			wav := strings.TrimSuffix(tr.Path, ".mp3") + ".wav"
			if err := os.Rename(tr.Path, wav); err != nil {
				t.Fatal(err)
			}
			tr.Path, tr.Name = wav, filepath.Base(wav)
			tr.Info.Codec, tr.Info.SampleRate, tr.Info.Channels, tr.Info.BitsPerSample = "pcm_s16le", 44100, 2, 16
		}
	}
	scan := f.env.Scan
	f.env.Scan = func(ctx context.Context, dir string, opt library.Options) (*library.Library, error) {
		if opt.Progress == nil {
			t.Error("the scan shows no progress")
			opt.Progress = func(library.Progress) {}
		}
		return scan(ctx, dir, opt)
	}
	orig := pipeline.Env
	t.Cleanup(func() { pipeline.Env = orig })
	pipeline.Env.ShrinkConverter = func(string, library.Prober) pipeline.ShrinkConverter { return fakeConverter{} }
	pipeline.Env.Workers = func() int { return 1 }
	pipeline.Env.FreeSpace = func(string) (uint64, error) { return 1 << 40, nil }
	pipeline.Env.Check = func(context.Context, string) error { return nil }
	return f
}

func openShrink(t *testing.T, f *fakes) (*Home, *mainLoop) {
	t.Helper()
	m := fakeMain(t)
	h := NewHome(test.NewTempApp(t), f.env)
	h.Window.Show()
	test.Tap(h.ShrinkButton)
	if h.Shrink == nil {
		t.Fatal("no Shrink screen")
	}
	return h, m
}

func TestShrinkFlow(t *testing.T) {
	f := shrinkFakes(t)
	h, m := openShrink(t, f)
	s := h.Shrink
	if !s.Bitrate.Disabled() || s.Delete.Disabled() || s.Beside.Visible() {
		t.Error("FLAC has a quality, or deleting can't be chosen")
	}
	test.Tap(s.Go)
	m.until(t, "the dialog", func() bool { return h.Window.Canvas().Overlays().Top() != nil })
	if got := text(h.Window.Canvas().Overlays().Top()); !strings.Contains(got, "Choose the folder to shrink first") {
		t.Error(got)
	}
	h.Window.Canvas().Overlays().Top().Hide()
	h.Window.Canvas().Overlays().Remove(h.Window.Canvas().Overlays().Top())

	test.Tap(s.ChooseFolder)
	m.until(t, "the folder", func() bool { return s.Folder.Text == f.music })
	s.Delete.SetChecked(true)
	test.Tap(s.Go)
	run := s.Run
	m.until(t, "the question", run.Yes.Visible)
	if !strings.HasPrefix(run.Question.Text, "Convert 4 tracks, and delete each original once its copy is checked? Deleted originals don't go to the Trash") {
		t.Errorf("question: %q", run.Question.Text)
	}
	test.Tap(run.Yes)
	m.until(t, "the end", run.Close.Visible)
	if run.Status.Text != "Finished." || !strings.Contains(run.Text(), "4 originals deleted.") {
		t.Errorf("%q\n%s", run.Status.Text, run.Text())
	}
	if s.Delete.Checked {
		t.Error("deleting originals is still chosen for the next run")
	}
	if !run.Bar.Visible() || run.Bar.Value != 4 || run.Bar.TextFormatter() != "Tracks: 4 of 4" {
		t.Errorf("progress: %v %v", run.Bar.Visible(), run.Bar.Value)
	}
	if _, err := os.Stat(filepath.Join(f.music, "Dido", "No Angel", "01 One.flac")); err != nil {
		t.Error(err)
	}
	test.Tap(run.Close)

	// Remembered, except deleting originals.
	test.Tap(button(s.Content, "Back"))
	test.Tap(h.ShrinkButton)
	if h.Shrink.Folder.Text != f.music || h.Shrink.Delete.Checked {
		t.Errorf("remembered: %q %v", h.Shrink.Folder.Text, h.Shrink.Delete.Checked)
	}
}

func TestShrinkChoices(t *testing.T) {
	f := shrinkFakes(t)
	h, m := openShrink(t, f)
	s := h.Shrink
	s.Folder.SetText(f.music)
	s.As.SetSelected(labelOf(formatChoices, encode.AAC))
	if s.Bitrate.Disabled() || s.Bitrate.Selected != "256k" {
		t.Errorf("AAC quality: %q", s.Bitrate.Selected)
	}
	s.As.SetSelected(labelOf(formatChoices, encode.MP3))
	if s.Bitrate.Selected != "320k" {
		t.Errorf("MP3 after AAC: %q", s.Bitrate.Selected)
	}
	s.Bitrate.SetSelected("192k")
	s.As.SetSelected(labelOf(formatChoices, encode.AAC))
	if s.Bitrate.Selected != "192k" {
		t.Errorf("a rate chosen by hand: %q", s.Bitrate.Selected)
	}
	s.From.SetSelected(labelOf(fromChoices, shrink.FromAll))
	out := t.TempDir()
	f.env.PickFolder = func(string, string) (string, error) { return out, nil }
	s.env = f.env
	s.Delete.SetChecked(true)
	test.Tap(s.ChooseOut)
	m.until(t, "the copies' folder", func() bool { return s.Out.Text == out })
	if s.Delete.Checked || !s.Delete.Disabled() || !s.Beside.Visible() {
		t.Error("deleting originals is offered with copies elsewhere")
	}
	if !s.CopyRest.Visible() {
		t.Error("copying the rest isn't offered with copies elsewhere")
	}
	s.CopyRest.SetChecked(true)
	o, err := s.options()
	if err != nil || o.Out != out || o.Target != (encode.Target{Format: encode.AAC, Bitrate: 192}) || o.From != shrink.FromAll ||
		!o.CopyRest {
		t.Errorf("%+v %v", o, err)
	}
	s.FFmpeg.SetText(" /opt/ffmpeg ")
	s.save(o)
	saved, _ := f.store.Load()
	if saved.Shrink.As != "aac" || saved.Shrink.From != "all" || saved.Shrink.Bitrate != "192k" || saved.Shrink.Out != out ||
		saved.FFmpeg != "/opt/ffmpeg" || !saved.Shrink.CopyRest {
		t.Errorf("%+v %q", saved.Shrink, saved.FFmpeg)
	}
	// Reopened, the box is ticked and shown with the copies' folder.
	if again := newShrink(h.Window, f.env, func() {}); !again.CopyRest.Checked || !again.CopyRest.Visible() {
		t.Error("copy the rest not restored")
	}
	// FLAC has no quality: the AAC one is kept for next time.
	s.As.SetSelected(labelOf(formatChoices, encode.FLAC))
	o.Target = encode.Target{Format: encode.FLAC}
	s.save(o)
	if saved, _ = f.store.Load(); saved.Shrink.Bitrate != "192k" {
		t.Errorf("quality lost: %q", saved.Shrink.Bitrate)
	}
	test.Tap(s.Beside)
	if s.Out.Text != besideOriginals || s.Delete.Disabled() || s.CopyRest.Visible() {
		t.Error("not back beside the originals")
	}
	// Ticked but hidden, beside the originals: not used.
	if o, err := s.options(); err != nil || o.CopyRest {
		t.Errorf("copy the rest beside the originals: %+v %v", o, err)
	}
	// ...nor remembered.
	s.save(shrink.Options{Root: f.music, From: shrink.FromLossless, Target: encode.Target{Format: encode.FLAC}})
	if saved, _ := f.store.Load(); saved.Shrink.CopyRest {
		t.Error("a hidden box remembered as ticked")
	}

	for _, c := range []struct {
		as   encode.Format
		from shrink.From
		out  string
		want string
	}{
		{encode.FLAC, shrink.FromAAC, besideOriginals, "a FLAC copy of an AAC track would be bigger"},
		{encode.FLAC, shrink.FromLossless, filepath.Join(f.music, "x"), "use a folder outside"},
	} {
		s.As.SetSelected(labelOf(formatChoices, c.as))
		s.From.SetSelected(labelOf(fromChoices, c.from))
		s.Out.SetText(c.out)
		if _, err := s.options(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v", err)
		}
	}
	if formatOf("x") != encode.FLAC || fromOf("x") != shrink.FromLossless || formatOf("mp3") != encode.MP3 {
		t.Error("names")
	}
}

// Saying no changes nothing; stopping and a failing scan say how it ended.
func TestShrinkNoAndStop(t *testing.T) {
	f := shrinkFakes(t)
	h, m := openShrink(t, f)
	s := h.Shrink
	s.Folder.SetText(f.music)
	test.Tap(s.Go)
	m.until(t, "the question", s.Run.No.Visible)
	test.Tap(s.Run.No)
	m.until(t, "the end", s.Run.Close.Visible)
	if s.Run.Bar.Visible() {
		t.Error("the bar still shows the folder's reading")
	}
	if s.Run.Status.Text != "Nothing was changed." || !strings.Contains(s.Run.Text(), "Nothing was changed.") {
		t.Errorf("%q\n%s", s.Run.Status.Text, s.Run.Text())
	}
	test.Tap(s.Run.Close)
	test.Tap(s.Go)
	m.until(t, "the question", s.Run.Yes.Visible)
	test.Tap(s.Run.Stop)
	m.until(t, "the end", s.Run.Close.Visible)
	if s.Run.Status.Text != shrinkNotes.stopped {
		t.Errorf("%q", s.Run.Status.Text)
	}
	test.Tap(s.Run.Close)
	s.env.Scan = func(context.Context, string, library.Options) (*library.Library, error) {
		return nil, errors.New("gone")
	}
	test.Tap(s.Go)
	m.until(t, "the end", s.Run.Close.Visible)
	if !strings.Contains(s.Run.Text(), "couldn't read "+f.music+": gone") {
		t.Error(s.Run.Text())
	}
	test.Tap(s.Run.Close)
	s.env.Tools = func(context.Context, string) (ffmpeg.Tools, library.Prober, error) {
		return ffmpeg.Tools{}, nil, errNoFFmpeg
	}
	test.Tap(s.Go)
	m.until(t, "the end", s.Run.Close.Visible)
	if !strings.Contains(s.Run.Text(), errNoFFmpeg.Error()) {
		t.Error(s.Run.Text())
	}
}

// A remembered folder that has gone is said before anything runs; a folder
// that couldn't be opened is named once.
func TestShrinkFolderGone(t *testing.T) {
	f := shrinkFakes(t)
	h, m := openShrink(t, f)
	s := h.Shrink
	s.Folder.SetText(filepath.Join(f.music, "gone"))
	test.Tap(s.Go)
	m.until(t, "the dialog", func() bool { return h.Window.Canvas().Overlays().Top() != nil })
	if got := text(h.Window.Canvas().Overlays().Top()); !strings.Contains(got, "Can't open") || s.Run != nil {
		t.Error(got)
	}
	pe := &fs.PathError{Op: "open", Path: "/m/a", Err: fs.ErrPermission}
	if !errors.Is(plainError(pe), fs.ErrPermission) || !errors.Is(plainError(fs.ErrClosed), fs.ErrClosed) || strings.Contains(plainError(pe).Error(), "/m/a") {
		t.Error("plainError")
	}
}
