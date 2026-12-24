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

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/drive"
	"github.com/moon127/brennan-toolkit/internal/ffmpeg"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/pipeline"
	"github.com/moon127/brennan-toolkit/internal/probe"
	"github.com/moon127/brennan-toolkit/internal/settings"
	"github.com/moon127/brennan-toolkit/internal/transfer"
)

// fakes is a music folder, a JB7 drive and the app's Env around them.
type fakes struct {
	music, drive string
	env          Env
	store        settings.Store
	ejected      bool
	mu           sync.Mutex
}

func newFakes(t *testing.T) *fakes {
	t.Helper()
	f := &fakes{music: t.TempDir(), drive: t.TempDir()}
	if err := os.MkdirAll(filepath.Join(f.drive, "hardfi", "music"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.store = settings.Store{Dir: t.TempDir()}
	lib := &library.Library{Root: f.music}
	for _, al := range []struct{ artist, title string }{{"Dido", "No Angel"}, {"Moby", "Play"}} {
		dir := filepath.Join(f.music, al.artist, al.title)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		a := &library.Album{Dir: dir, Artist: al.artist, Title: al.title}
		for i, title := range []string{"One", "Two"} {
			path := filepath.Join(dir, fmt.Sprintf("0%d %s.mp3", i+1, title))
			if err := os.WriteFile(path, []byte(al.title+title), 0o644); err != nil {
				t.Fatal(err)
			}
			a.Tracks = append(a.Tracks, &library.Track{Path: path, Name: filepath.Base(path), Size: int64(len(al.title + title)),
				Number: i + 1, Info: probe.Info{Codec: "mp3", Tags: probe.Tags{Title: title, Track: i + 1}}})
		}
		lib.Albums = append(lib.Albums, a)
	}
	f.env = Env{
		PickFolder: func(title, _ string) (string, error) {
			if strings.Contains(title, "drive") || strings.Contains(title, "network share") {
				return f.drive, nil
			}
			return f.music, nil
		},
		Settings: &f.store,
		Tools: func(context.Context, string) (ffmpeg.Tools, library.Prober, error) {
			return ffmpeg.Tools{FFmpeg: "ffmpeg", FFprobe: "ffprobe"}, nil, nil
		},
		Scan: func(_ context.Context, dir string, opt library.Options) (*library.Library, error) {
			if dir != f.music {
				return nil, errors.New("not the music folder")
			}
			opt.Progress(library.Progress{Done: 1, Total: 2})
			return lib, nil
		},
	}
	orig := pipeline.Env
	t.Cleanup(func() { pipeline.Env = orig })
	pipeline.Env.OpenDrive = func(path string, p device.Profile) (*drive.Drive, error) {
		if path != f.drive {
			return nil, fmt.Errorf("can't find %s: %w", path, os.ErrNotExist)
		}
		return &drive.Drive{Root: path, Music: p.MusicPath(path), Format: "msdos", Free: 1 << 30, Profile: p,
			Warnings: []string{"hardfi has a date"}, ShortNamesLong: drive.ShortNamesGetLongEntries}, nil
	}
	pipeline.Env.Lock = func(*drive.Drive) (func(), error) { return func() {}, nil }
	pipeline.Env.DriveFree = func(*drive.Drive) (uint64, error) { return 1 << 30, nil }
	pipeline.Env.Eject = func(context.Context, *drive.Drive) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.ejected = true
		return nil
	}
	return f
}

// mainLoop stands in for the app's goroutine: what the app hands to it runs
// on the test's goroutine, only while the test waits for something.
type mainLoop struct{ c chan func() }

func fakeMain(t *testing.T) *mainLoop {
	t.Helper()
	m := &mainLoop{c: make(chan func(), 10000)}
	old := setMain(func(f func()) { m.c <- f })
	t.Cleanup(func() { setMain(old) })
	return m
}

// until runs the app's work until ok, failing the test after a few seconds.
func (m *mainLoop) until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for !ok() {
		select {
		case f := <-m.c:
			f()
		case <-time.After(5 * time.Millisecond):
		case <-deadline:
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// button finds the button labelled text in o, or nil.
func button(o fyne.CanvasObject, text string) *widget.Button {
	switch v := o.(type) {
	case *widget.Button:
		if v.Text == text {
			return v
		}
	case *fyne.Container:
		for _, c := range v.Objects {
			if b := button(c, text); b != nil {
				return b
			}
		}
	case fyne.Widget:
		r := test.WidgetRenderer(v)
		for _, c := range r.Objects() {
			if b := button(c, text); b != nil {
				return b
			}
		}
	}
	return nil
}

// overlayButton is the button labelled text in the window's top dialog.
func overlayButton(w fyne.Window, text string) *widget.Button {
	top := w.Canvas().Overlays().Top()
	if top == nil {
		return nil
	}
	return button(top, text)
}

func openAdd(t *testing.T, f *fakes) (*Home, *mainLoop) {
	t.Helper()
	m := fakeMain(t)
	a := test.NewTempApp(t)
	h := NewHome(a, f.env)
	h.Window.Show()
	test.Tap(h.AddButton)
	if h.Add == nil {
		t.Fatal("no Add screen")
	}
	return h, m
}

func TestAddFlow(t *testing.T) {
	f := newFakes(t)
	h, m := openAdd(t, f)
	s := h.Add
	if s.Count.Text != "Choose your music folder first." {
		t.Errorf("count: %q", s.Count.Text)
	}
	// Choosing the folder scans it: every album is ticked.
	test.Tap(s.ChooseSource)
	m.until(t, "the scan", func() bool { return s.albumCount() == 2 })
	m.until(t, "the count", func() bool { return s.Count.Text == "2 albums of 2 chosen" })
	if s.Source.Text != f.music || s.Progress.Visible() {
		t.Errorf("source %q, progress shown %v", s.Source.Text, s.Progress.Visible())
	}
	test.Tap(s.None)
	if len(s.Chosen()) != 0 || s.Count.Text != "0 albums of 2 chosen" {
		t.Errorf("none: %d, %q", len(s.Chosen()), s.Count.Text)
	}
	// Tick one album in the list.
	c := widget.NewCheck("", nil)
	s.showAlbum(1, c)
	if c.Text != "Moby — Play" || c.Checked {
		t.Errorf("row: %q %v", c.Text, c.Checked)
	}
	test.Tap(c)
	if got := s.Chosen(); len(got) != 1 || got[0].Title != "Play" {
		t.Errorf("chosen: %v", got)
	}
	// Choosing the drive checks it now, warning about it.
	test.Tap(s.ChooseDrive)
	m.until(t, "the drive check", func() bool { return s.DriveInfo.Text == "1.1 GB free" })
	m.until(t, "the warning", func() bool { return h.Window.Canvas().Overlays().Top() != nil })
	h.Window.Canvas().Overlays().Top().Hide()
	h.Window.Canvas().Overlays().Remove(h.Window.Canvas().Overlays().Top())
	s.Suffix.SetText("DL")
	test.Tap(s.Go)
	run := s.Run
	if run == nil {
		t.Fatal("not started")
	}
	m.until(t, "the question", run.Yes.Visible)
	if !strings.HasPrefix(run.Question.Text, "Warning: hardfi has a date. Write 1 album folder to ") {
		t.Errorf("question: %q", run.Question.Text)
	}
	test.Tap(run.Yes)
	m.until(t, "the end", run.Close.Visible)
	dir := filepath.Join(f.drive, "hardfi", "music", "Moby   Play [DL]")
	if _, err := os.Stat(filepath.Join(dir, "Two.mp3")); err != nil {
		t.Errorf("not written: %v\n%s", err, run.Text())
	}
	if !run.Bar.Visible() || run.Bar.Value != run.Bar.Max || run.Bar.Max != 2 {
		t.Errorf("progress: %v %v of %v", run.Bar.Visible(), run.Bar.Value, run.Bar.Max)
	}
	if !f.ejected || run.Status.Text != "Finished." || !run.Close.Visible() || run.Stop.Visible() {
		t.Errorf("ejected %v, status %q\n%s", f.ejected, run.Status.Text, run.Text())
	}
	for _, want := range []string{"To add: 1 album folder", "Ejected: you can unplug the drive."} {
		if !strings.Contains(run.Text(), want) {
			t.Errorf("no %q in:\n%s", want, run.Text())
		}
	}
	// The choices are remembered.
	saved, err := f.store.Load()
	if err != nil || saved.Add.Library != f.music || saved.Add.Drive != f.drive || saved.Add.Suffix != "DL" ||
		saved.Add.Eject == nil || !*saved.Add.Eject || saved.Add.PauseMS == nil || *saved.Add.PauseMS != 500 {
		t.Errorf("saved %+v %v", saved.Add, err)
	}
	// Done goes back to the Add screen; Back to the home screen.
	test.Tap(run.Close)
	if h.Window.Content() != s.Content {
		t.Error("Done didn't go back")
	}
	test.Tap(button(s.Content, "Back"))
	if h.Window.Content() != h.content {
		t.Error("Back didn't go home")
	}
	// Next time, the screen starts with them, and reads the music again.
	test.Tap(h.AddButton)
	if h.Add.Source.Text != f.music || h.Add.Suffix.Text != "DL" || !h.Add.Eject.Checked {
		t.Errorf("not remembered: %q %q %v", h.Add.Source.Text, h.Add.Suffix.Text, h.Add.Eject.Checked)
	}
	m.until(t, "the scan", func() bool { return h.Add.albumCount() == 2 && h.Add.Go.Disabled() == false })
}

// Saying no to the question writes nothing; Stop stops a task.
func TestAddSayNoAndStop(t *testing.T) {
	f := newFakes(t)
	h, m := openAdd(t, f)
	s := h.Add
	test.Tap(s.ChooseSource)
	m.until(t, "the scan", func() bool { return s.albumCount() == 2 })
	s.Drive.SetText(f.drive)
	test.Tap(s.Go)
	m.until(t, "the question", s.Run.No.Visible)
	test.Tap(s.Run.No)
	m.until(t, "the end", s.Run.Close.Visible)
	if !strings.Contains(s.Run.Text(), "Nothing was written.") || s.Run.Status.Text != "Nothing was written." {
		t.Errorf("%q\n%s", s.Run.Status.Text, s.Run.Text())
	}
	test.Tap(s.Run.Close)
	test.Tap(s.Go)
	m.until(t, "the question", s.Run.Yes.Visible)
	test.Tap(s.Run.Stop)
	m.until(t, "the end", s.Run.Close.Visible)
	if s.Run.Status.Text != "Stopped. Eject the drive before unplugging it." || s.Run.Yes.Visible() {
		t.Errorf("%q", s.Run.Status.Text)
	}
	entries, _ := os.ReadDir(filepath.Join(f.drive, "hardfi", "music"))
	if len(entries) != 0 {
		t.Errorf("written: %v", entries)
	}
}

// What's missing or wrong is said before anything starts.
func TestAddChecksFirst(t *testing.T) {
	f := newFakes(t)
	h, m := openAdd(t, f)
	s := h.Add
	top := func() string {
		o := h.Window.Canvas().Overlays().Top()
		if o == nil {
			return ""
		}
		defer h.Window.Canvas().Overlays().Remove(o)
		return text(o)
	}
	test.Tap(s.Go)
	if got := top(); !strings.Contains(got, "Choose your music folder first.") {
		t.Errorf("no music: %q", got)
	}
	// A folder chosen, but not read (its scan failed): say to read it.
	s.Source.SetText(filepath.Join(f.music, "x"))
	test.Tap(s.Go)
	if got := top(); !strings.Contains(got, `Click "Look at the music" first`) {
		t.Errorf("not read: %q", got)
	}
	s.Source.SetText("No folder chosen")
	test.Tap(s.Look)
	if got := top(); !strings.Contains(got, "Choose the folder your albums are in first.") {
		t.Errorf("look: %q", got)
	}
	test.Tap(s.ChooseSource)
	m.until(t, "the scan", func() bool { return s.albumCount() == 2 })
	test.Tap(s.Go)
	if got := top(); !strings.Contains(got, "Choose the USB drive") {
		t.Errorf("no drive: %q", got)
	}
	s.Drive.SetText(f.drive)
	test.Tap(s.None)
	test.Tap(s.Go)
	if got := top(); !strings.Contains(got, "Tick the albums to add.") {
		t.Errorf("no albums: %q", got)
	}
	test.Tap(s.All)
	for _, bad := range []struct{ pause, suffix, want string }{
		{"soon", "", "give a number of seconds"},
		{"-1", "", "give a number of seconds"},
		{"NaN", "", "give a number of seconds"},
		{"0,25", "?*", "has nothing the Brennan JB7 can show"},
	} {
		s.Pause.SetText(bad.pause)
		s.Suffix.SetText(bad.suffix)
		test.Tap(s.Go)
		if got := top(); !strings.Contains(got, bad.want) {
			t.Errorf("%+v: %q", bad, got)
		}
	}
	// Every choice may make MP3s (Best sound makes AAC into MP3), so the
	// quality can always be chosen.
	for _, c := range asChoices {
		s.As.SetSelected(c.label)
		if s.Bitrate.Disabled() {
			t.Errorf("%s: no MP3 quality", c.label)
		}
	}
	// A drive the JB7 didn't prepare is refused when chosen.
	f.env.PickFolder = func(string, string) (string, error) { return filepath.Join(f.drive, "nope"), nil }
	s.env = f.env
	test.Tap(s.ChooseDrive)
	m.until(t, "the refusal", func() bool { return h.Window.Canvas().Overlays().Top() != nil })
	if got := top(); !strings.Contains(got, "is the drive plugged in?") {
		t.Errorf("bad drive: %q", got)
	}
	// A scan that fails says why.
	s.env.Scan = func(context.Context, string, library.Options) (*library.Library, error) {
		return nil, errors.New("disk on fire")
	}
	test.Tap(s.Look)
	m.until(t, "the error", func() bool { return h.Window.Canvas().Overlays().Top() != nil })
	if got := top(); !strings.Contains(got, "disk on fire") {
		t.Errorf("scan: %q", got)
	}
}

// text is all the label and button text in o.
func text(o fyne.CanvasObject) string {
	var b strings.Builder
	var walk func(fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		switch v := o.(type) {
		case *widget.Label:
			b.WriteString(v.Text + "\n")
		case *widget.RichText:
			b.WriteString(v.String() + "\n")
		case *fyne.Container:
			for _, c := range v.Objects {
				walk(c)
			}
		case fyne.Widget:
			for _, c := range test.WidgetRenderer(v).Objects() {
				walk(c)
			}
		}
	}
	walk(o)
	return b.String()
}

func TestAlbumLabel(t *testing.T) {
	a := &library.Album{Artist: "A", Title: "B", Disc: 2, Small: true,
		Tracks: []*library.Track{{Protected: true}}}
	if got := AlbumLabel(a); got != "A — B (disc 2)  (copy-protected: can't be added; track order unknown; 1 track)" {
		t.Error(got)
	}
	a.Tracks = append(a.Tracks, &library.Track{Number: 2}, &library.Track{Number: 3, Protected: true})
	a.Tracks[0].Number, a.Small = 1, false
	if got := AlbumLabel(a); got != "A — B (disc 2)  (2 copy-protected tracks left out)" {
		t.Error(got)
	}
}

// An album with only copy-protected tracks can't be ticked; one with some is
// ticked, and added without them, as on the command line.
func TestProtectedAlbums(t *testing.T) {
	f := newFakes(t)
	h, m := openAdd(t, f)
	s := h.Add
	test.Tap(s.ChooseSource)
	m.until(t, "the scan", func() bool { return s.albumCount() == 2 })
	all, some := s.albums()[0], s.albums()[1]
	for _, tr := range all.Tracks {
		tr.Protected = true
	}
	some.Tracks[0].Protected = true
	test.Tap(s.None)
	test.Tap(s.All)
	if s.Picked[all] || !s.Picked[some] {
		t.Errorf("picked: %v %v", s.Picked[all], s.Picked[some])
	}
	c := widget.NewCheck("", nil)
	s.showAlbum(0, c)
	if !c.Disabled() {
		t.Error("an album that can't be added can be ticked")
	}
	s.showAlbum(1, c)
	if c.Disabled() {
		t.Error("the next row is still disabled")
	}
}

// A folder the scan couldn't open is said, not silently left out.
func TestAddSkippedFolders(t *testing.T) {
	f := newFakes(t)
	scan := f.env.Scan
	f.env.Scan = func(ctx context.Context, dir string, opt library.Options) (*library.Library, error) {
		lib, err := scan(ctx, dir, opt)
		cp := *lib
		for i := range 7 {
			cp.Skipped = append(cp.Skipped, library.Skipped{Path: fmt.Sprintf("/m/locked%d", i), Err: os.ErrPermission})
		}
		return &cp, err
	}
	h, m := openAdd(t, f)
	test.Tap(h.Add.ChooseSource)
	m.until(t, "the dialog", func() bool { return h.Window.Canvas().Overlays().Top() != nil })
	got := text(h.Window.Canvas().Overlays().Top())
	if !strings.Contains(got, "/m/locked4") || strings.Contains(got, "/m/locked5") || !strings.Contains(got, "and 2 more") {
		t.Error(got)
	}
}

// A scan stopped by a newer one, or by Back, leaves the screen alone; an
// ffmpeg chosen after the scan is the one used.
func TestAddScanOwnsTheScreen(t *testing.T) {
	f := newFakes(t)
	release := map[string]chan struct{}{}
	var mu sync.Mutex
	var ctxs []context.Context
	scan := f.env.Scan
	f.env.Scan = func(ctx context.Context, dir string, opt library.Options) (*library.Library, error) {
		mu.Lock()
		ctxs = append(ctxs, ctx)
		c := release[dir]
		mu.Unlock()
		if c != nil {
			<-c
		}
		return scan(ctx, f.music, opt)
	}
	var tools []string
	f.env.Tools = func(_ context.Context, ff string) (ffmpeg.Tools, library.Prober, error) {
		mu.Lock()
		tools = append(tools, ff)
		mu.Unlock()
		return ffmpeg.Tools{FFmpeg: cmpOr(ff, "ffmpeg")}, nil, nil
	}
	h, m := openAdd(t, f)
	s := h.Add
	first, second := make(chan struct{}), make(chan struct{})
	release["/one"], release["/two"] = first, second
	s.Source.SetText("/one")
	s.scan()
	s.Source.SetText("/two")
	s.scan()
	close(first)
	m.until(t, "both scans to start", func() bool { mu.Lock(); defer mu.Unlock(); return len(ctxs) == 2 })
	time.Sleep(20 * time.Millisecond)
	m.until(t, "the first scan's end", func() bool { return len(m.c) == 0 })
	if !s.Progress.Visible() || !s.Look.Disabled() || !s.Go.Disabled() || s.Count.Text != "Reading your music…" {
		t.Errorf("the stopped scan took the screen: progress %v, look %v", s.Progress.Visible(), s.Look.Disabled())
	}
	close(second)
	m.until(t, "the second scan", func() bool { return s.albumCount() == 2 })
	// A new ffmpeg, chosen after the scan, is found before adding.
	s.FFmpeg.SetText("/opt/ffmpeg")
	s.Drive.SetText(f.drive)
	test.Tap(s.Go)
	m.until(t, "the question", s.Run.Yes.Visible)
	test.Tap(s.Run.No)
	m.until(t, "the end", s.Run.Close.Visible)
	if mu.Lock(); tools[len(tools)-1] != "/opt/ffmpeg" {
		t.Errorf("tools: %q", tools)
	}
	mu.Unlock()
	// Back stops a scan.
	test.Tap(s.Run.Close)
	block := make(chan struct{})
	release[f.music] = block
	test.Tap(s.Look)
	m.until(t, "the scan", func() bool { mu.Lock(); defer mu.Unlock(); return len(ctxs) == 3 })
	test.Tap(button(s.Content, "Back"))
	mu.Lock()
	err := ctxs[2].Err()
	mu.Unlock()
	if err == nil {
		t.Error("Back didn't stop the scan")
	}
	close(block)
}

// Closing the window mid-task asks first, then stops the task and waits.
func TestAddCloseWhileRunning(t *testing.T) {
	f := newFakes(t)
	h, m := openAdd(t, f)
	s := h.Add
	test.Tap(s.ChooseSource)
	m.until(t, "the scan", func() bool { return s.albumCount() == 2 })
	s.Drive.SetText(f.drive)
	test.Tap(s.Go)
	m.until(t, "the question", s.Run.Yes.Visible)
	s.Run.closing() // what closing the window does mid-task
	m.until(t, "the close question", func() bool { return overlayButton(h.Window, "Stop and close") != nil })
	test.Tap(overlayButton(h.Window, "Stop and close"))
	m.until(t, "the end", func() bool {
		select {
		case <-s.Run.Done:
			return true
		default:
			return false
		}
	})
}

// ffmpeg's folder can be chosen; a remembered drive is checked on opening;
// albums that don't fit get advice; a terminal's line breaks are joined.
func TestAddWalkthroughFixes(t *testing.T) {
	f := newFakes(t)
	opt := f.env.PickFolder
	f.env.PickFolder = func(title, start string) (string, error) {
		if strings.Contains(title, "ffmpeg") {
			return "/opt/ff", nil
		}
		return opt(title, start)
	}
	h, m := openAdd(t, f)
	s := h.Add
	test.Tap(s.ChooseFFmpeg)
	m.until(t, "ffmpeg's folder", func() bool { return s.FFmpeg.Text == "/opt/ff" })
	// Cancelled: left as it was.
	f.env.PickFolder = func(string, string) (string, error) { return "", nil }
	s.env = f.env
	h.Add.ChooseFFmpeg = chooseFFmpeg(f.env, h.Window, s.FFmpeg)
	test.Tap(h.Add.ChooseFFmpeg)
	m.until(t, "the picker", func() bool { return len(m.c) == 0 })
	time.Sleep(10 * time.Millisecond)
	m.until(t, "the picker", func() bool { return len(m.c) == 0 })
	if s.FFmpeg.Text != "/opt/ff" {
		t.Errorf("cancelled: %q", s.FFmpeg.Text)
	}
	f.env.PickFolder = opt
	s.env = f.env

	// Remembered: the drive is checked as the screen opens.
	test.Tap(s.ChooseSource)
	m.until(t, "the scan", func() bool { return s.albumCount() == 2 })
	test.Tap(s.ChooseDrive)
	m.until(t, "the drive check", func() bool { return s.DriveInfo.Text == "1.1 GB free" })
	h.Window.Canvas().Overlays().Remove(h.Window.Canvas().Overlays().Top())
	s.save(pipeline.AddOptions{})
	test.Tap(button(s.Content, "Back"))
	test.Tap(h.AddButton)
	m.until(t, "the remembered drive's check", func() bool {
		return h.Add.DriveInfo.Text == "1.1 GB free, with a warning: choose it again to see it."
	})
	if h.Window.Canvas().Overlays().Top() != nil {
		t.Error("a dialogue on opening")
	}
	s = h.Add
	m.until(t, "the scan", func() bool { return s.albumCount() == 2 })

	// Too big for the drive: what to do.
	pipeline.Env.DriveFree = func(*drive.Drive) (uint64, error) { return 1, nil }
	test.Tap(s.Go)
	m.until(t, "the end", func() bool { return s.Run != nil && s.Run.Close.Visible() })
	if !strings.Contains(s.Run.Text(), "Untick some albums") {
		t.Error(s.Run.Text())
	}

	showError(errors.New("one\nDido   No Angel"), h.Window)
	if got := text(h.Window.Canvas().Overlays().Top()); !strings.Contains(got, "One Dido   No Angel") {
		t.Errorf("%q", got)
	}
}

func TestShrinkChooseFFmpeg(t *testing.T) {
	f := shrinkFakes(t)
	f.env.PickFolder = func(string, string) (string, error) { return "/opt/ff", nil }
	h, m := openShrink(t, f)
	test.Tap(h.Shrink.ChooseFFmpeg)
	m.until(t, "ffmpeg's folder", func() bool { return h.Shrink.FFmpeg.Text == "/opt/ff" })
}

// A remembered drive that's gone, or isn't a JB7's now, is said beside it,
// without a dialogue.
func TestAddRememberedDriveQuiet(t *testing.T) {
	f := newFakes(t)
	other := t.TempDir()
	for path, want := range map[string]string{
		filepath.Join(f.drive, "gone"): "Not plugged in: plug it in, or choose the drive again.",
		other:                          "Can't use this drive now: choose it again to see why.",
	} {
		saved, _ := f.store.Load()
		saved.Add.Drive = path
		if err := f.store.Save(saved); err != nil {
			t.Fatal(err)
		}
		h, m := openAdd(t, f)
		m.until(t, "the check", func() bool { return h.Add.DriveInfo.Text == want })
		if h.Window.Canvas().Overlays().Top() != nil {
			t.Errorf("%s: a dialogue on opening", path)
		}
	}
}

// A remembered network share that isn't connected says how to connect.
func TestAddRememberedShareQuiet(t *testing.T) {
	f := newFakes(t)
	saved, _ := f.store.Load()
	saved.Add.Drive, saved.Add.Device = filepath.Join(f.drive, "gone"), "b2-share"
	if err := f.store.Save(saved); err != nil {
		t.Fatal(err)
	}
	h, m := openAdd(t, f)
	m.until(t, "the check", func() bool {
		return h.Add.DriveInfo.Text == "Not connected: turn on the player's NAS mode and connect to its music share, or choose it again."
	})
}

// Album details (the JB7's id files) are offered only where the JB7 can read
// them: not when written from macOS or Windows (D55).
func TestAddAlbumDetailsOffered(t *testing.T) {
	t.Cleanup(func() { drive.ShortNamesGetLongEntries = true })
	f := newFakes(t)
	w := test.NewTempWindow(t, nil)
	for _, long := range []bool{true, false} {
		drive.ShortNamesGetLongEntries = long
		s := newAdd(w, f.env, func() {})
		offered := false
		for _, it := range s.form.Items {
			offered = offered || it.Text == "Album details"
		}
		if offered != long {
			t.Errorf("long names %v: Album details offered %v", long, offered)
		}
	}
}

// What tracks become: Best sound is saved as itself, and the app's old "All
// CD-quality WAV" reopens as Best sound, its nearest choice.
func TestAddFormatChoices(t *testing.T) {
	f := newFakes(t)
	w := test.NewTempWindow(t, nil)
	for saved, want := range map[string]transfer.As{"wav": transfer.AsBest, "best": transfer.AsBest, "mp3": transfer.AsMP3, "": transfer.AsAuto} {
		if err := f.store.Save(settings.Settings{Add: settings.Add{As: saved}}); err != nil {
			t.Fatal(err)
		}
		s := newAdd(w, f.env, func() {})
		if got := pick(asChoices, s.As.Selected); got != want {
			t.Errorf("saved %q: shows %q", saved, got)
		}
	}
	s := newAdd(w, f.env, func() {})
	// The hint under the choice says what it costs, and follows the choice.
	for _, c := range asChoices {
		s.As.SetSelected(c.label)
		if s.asItem.HintText != asHints[c.value] || s.asItem.HintText == "" {
			t.Errorf("%s: hint %q", c.label, s.asItem.HintText)
		}
	}
	s.As.SetSelected(labelOf(asChoices, transfer.AsBest)) // what's saved is what the screen shows
	s.save(pipeline.AddOptions{Plan: transfer.Options{As: transfer.AsBest}})
	if got, err := f.store.Load(); err != nil || got.Add.As != "best" {
		t.Errorf("saved %q, %v", got.Add.As, err)
	}
}
