package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/moon127/brennan-toolkit/internal/pipeline"
)

// radio is the first radio group in o, or nil.
func radio(o fyne.CanvasObject) *widget.RadioGroup {
	switch v := o.(type) {
	case *widget.RadioGroup:
		return v
	case *fyne.Container:
		for _, c := range v.Objects {
			if r := radio(c); r != nil {
				return r
			}
		}
	case fyne.Widget:
		for _, c := range test.WidgetRenderer(v).Objects() {
			if r := radio(c); r != nil {
				return r
			}
		}
	}
	return nil
}

func entry(o fyne.CanvasObject) *widget.Entry {
	switch v := o.(type) {
	case *widget.Entry:
		return v
	case *fyne.Container:
		for _, c := range v.Objects {
			if e := entry(c); e != nil {
				return e
			}
		}
	case fyne.Widget:
		for _, c := range test.WidgetRenderer(v).Objects() {
			if e := entry(c); e != nil {
				return e
			}
		}
	}
	return nil
}

// MusicBrainz's questions are dialogues, answered on the app's goroutine.
func TestAskerDialogues(t *testing.T) {
	m := fakeMain(t)
	w := test.NewTempApp(t).NewWindow("x")
	w.Resize(fyne.NewSize(800, 600))
	w.Show()
	r, content := newRun(w, "Adding", addNotes, func() {})
	w.SetContent(content)
	r.ctx = context.Background()
	a := asker{r}
	type answer struct {
		v   any
		err error
	}
	got := make(chan answer, 1)
	top := func() fyne.CanvasObject { return w.Canvas().Overlays().Top() }

	go func() { i, err := a.Pick("Which release?", []string{"1999 CD", "2000 CD"}, 1); got <- answer{i, err} }()
	m.until(t, "the pick", func() bool { return top() != nil && radio(top()) != nil })
	if rg := radio(top()); rg.Selected != "2000 CD" || len(rg.Options) != 3 {
		t.Errorf("radio: %q %v", rg.Selected, rg.Options)
	}
	radio(top()).SetSelected("1999 CD")
	test.Tap(button(top(), "OK"))
	if v := <-got; v.v != 0 || v.err != nil {
		t.Errorf("pick: %+v", v)
	}
	w.Canvas().Overlays().Remove(top())

	go func() { i, err := a.Pick("Which?", []string{"A"}, -1); got <- answer{i, err} }()
	m.until(t, "the pick", func() bool { return top() != nil && radio(top()) != nil })
	radio(top()).SetSelected("None of these")
	test.Tap(button(top(), "OK"))
	if v := <-got; v.v != -1 {
		t.Errorf("none: %+v", v)
	}
	w.Canvas().Overlays().Remove(top())

	for _, ok := range []string{"OK", "Stop"} {
		go func() { s, err := a.Name("Album name?", "No Angel"); got <- answer{s, err} }()
		m.until(t, "the name", func() bool { return top() != nil && entry(top()) != nil })
		if e := entry(top()); e.Text != "No Angel" || !strings.Contains(text(top()), "Album name?") {
			t.Errorf("name: %q\n%s", e.Text, text(top()))
		}
		entry(top()).SetText("No Angel (Deluxe)")
		test.Tap(button(top(), ok))
		want := map[string]string{"OK": "No Angel (Deluxe)", "Stop": ""}[ok]
		if v := <-got; v.v != want {
			t.Errorf("%s: %+v", ok, v)
		}
		w.Canvas().Overlays().Remove(top())
	}

	go func() { b, err := a.Confirm("Use it?"); got <- answer{b, err} }()
	m.until(t, "the question", func() bool { return top() != nil && button(top(), "Yes") != nil })
	test.Tap(button(top(), "Yes"))
	if v := <-got; v.v != true {
		t.Errorf("confirm: %+v", v)
	}

	// Stopping the task answers an open question.
	ctx, cancel := context.WithCancel(context.Background())
	r.ctx = ctx
	go func() { b, err := a.Confirm("Still there?"); got <- answer{b, err} }()
	m.until(t, "the question", func() bool { return top() != nil && strings.Contains(text(top()), "Still there?") })
	cancel()
	if v := <-got; !errors.Is(v.err, context.Canceled) {
		t.Errorf("stopped: %+v", v)
	}
}

// A task that fails says so, and its error ends the report.
func TestRunFails(t *testing.T) {
	m := fakeMain(t)
	w := test.NewTempApp(t).NewWindow("x")
	r, content := newRun(w, "Adding", addNotes, func() {})
	w.SetContent(content)
	r.start(func(_ context.Context, ui pipeline.UI) error {
		ui.Say("Writing...")
		return errors.New("the drive was unplugged")
	})
	m.until(t, "the end", func() bool { return r.Close.Visible() && r.Log.Text == r.Text() })
	if r.Status.Text != "It didn't finish: see the end of the report." ||
		!strings.HasSuffix(r.Text(), "Writing...\nError: the drive was unplugged\n") || r.Log.Text != r.Text() {
		t.Errorf("%q\n%q", r.Status.Text, r.Text())
	}
}

func TestEnv(t *testing.T) {
	e := DefaultEnv()
	if e.PickFolder == nil || e.Tools == nil || e.Scan == nil || e.MusicBrainz() == nil {
		t.Error("missing", e)
	}
	if _, _, err := findTools(context.Background(), t.TempDir()); err == nil || !strings.Contains(err.Error(), "Change it under Advanced > ffmpeg") {
		t.Error("an empty folder has ffmpeg:", err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	dir := t.TempDir()
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := findTools(context.Background(), dir); err == nil || !strings.Contains(err.Error(), "won't run") {
		t.Error("a broken ffprobe runs:", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := findTools(ctx, dir); !errors.Is(err, context.Canceled) {
		t.Error("stopped:", err)
	}
}

// Albums that couldn't be converted end the run as finished, but say so.
func TestRunSomeNotConverted(t *testing.T) {
	m := fakeMain(t)
	w := test.NewTempApp(t).NewWindow("x")
	r, content := newRun(w, "Adding", addNotes, func() {})
	w.SetContent(content)
	r.start(func(context.Context, pipeline.UI) error {
		return fmt.Errorf("x: %w", pipeline.ErrNotConverted)
	})
	m.until(t, "the end", r.Close.Visible)
	if r.Status.Text != "Finished, but some albums couldn't be added: see the end of the report." {
		t.Error(r.Status.Text)
	}
}

// The folder dialog gets its title, folders only, this system's options and,
// when given, where to start.
func TestFolderOptions(t *testing.T) {
	base := 2 + len(pickerOptions())
	if got := len(folderOptions("t", "")); got != base {
		t.Errorf("no start: %d options, want %d", got, base)
	}
	if got := len(folderOptions("t", "/music")); got != base+1 {
		t.Errorf("start: %d options, want %d", got, base+1)
	}
}

// Thousands of lines and counts reach the window as a few updates, not one
// each, and the window shows the end of a long report (the whole is kept).
func TestRunKeepsUp(t *testing.T) {
	m := fakeMain(t)
	w := test.NewTempWindow(t, nil)
	r, _ := newRun(w, "Shrinking", shrinkNotes, func() {})
	for i := range 3000 {
		r.say("  converted %d/3000\n", i+1)
		r.progress(i+1, 3000)
	}
	if n := len(m.c); n != 2 {
		t.Errorf("%d updates waiting, want 2 (one for the report, one for the bar)", n)
	}
	m.until(t, "the updates", func() bool { return len(m.c) == 0 })
	lines := strings.Split(strings.TrimSuffix(r.Log.Text, "\n"), "\n")
	if len(lines) != shownLines+1 || lines[0] != fmt.Sprintf("(%d earlier lines not shown: Save report keeps them all)", 3000-shownLines) ||
		lines[len(lines)-1] != "  converted 3000/3000" || strings.Count(r.Text(), "\n") != 3000 {
		t.Errorf("shown %d lines, first %q, last %q", len(lines), lines[0], lines[len(lines)-1])
	}
	if r.Bar.Value != 3000 || r.Bar.TextFormatter() != "Tracks: 3000 of 3000" {
		t.Errorf("bar %v %q", r.Bar.Value, r.Bar.TextFormatter())
	}
	// More after the window caught up: drawn again.
	r.say("Done.\n")
	m.until(t, "the last line", func() bool { return strings.HasSuffix(r.Log.Text, "Done.\n") })
}

// The report follows its end as lines come; scrolled up to read, it's left
// still (not laid out again under the reader), and catches up on scrolling
// back to the end.
func TestRunFollowsTheEnd(t *testing.T) {
	m := fakeMain(t)
	r, screen := newRun(nil, "Adding", addNotes, func() {})
	w := test.NewTempWindow(t, screen)
	r.w = w
	w.Resize(fyne.NewSize(700, 500))
	atEnd := func() bool {
		return r.scroll.Offset.Y > 0 && r.scroll.Offset.Y+r.scroll.Size().Height >= r.Log.Size().Height-1
	}
	for i := range 5 {
		for j := range 40 {
			r.say("album %d, track %d: a long enough line to wrap in a window this narrow, or nearly\n", i, j)
		}
		last := fmt.Sprintf("album %d, track 39", i)
		m.until(t, last, func() bool { return strings.Contains(r.Log.Text, last) })
		if !atEnd() {
			t.Fatalf("after %s: offset %v + view %v, report %v high: not at the end", last, r.scroll.Offset.Y, r.scroll.Size().Height, r.Log.Size().Height)
		}
	}
	// The bar appearing above, the window made shorter, or a question shown
	// below: still following,
	// as the user hasn't scrolled.
	r.progress(0, 10)
	m.until(t, "the bar", r.Bar.Visible)
	w.Resize(fyne.NewSize(700, 300))
	r.Question.SetText("Write 5 album folders?\nWarning: a second line.\nAnd a third.")
	r.showQuestion(true)
	r.say("after the resize\n")
	m.until(t, "after the resize", func() bool { return strings.HasSuffix(r.Log.Text, "after the resize\n") })
	if !atEnd() {
		t.Fatal("stopped following when the window changed")
	}
	r.showQuestion(false)

	// Scrolled up: more lines don't move or redraw what's being read.
	// (Set directly: test.Scroll moves it from another goroutine.)
	scrollTo := func(y float32) {
		r.scroll.ScrollToOffset(fyne.NewPos(0, y))
		r.scroll.OnScrolled(r.scroll.Offset)
	}
	scrollTo(r.scroll.Offset.Y - 300)
	up, text := r.scroll.Offset.Y, r.Log.Text
	if atEnd() {
		t.Fatal("still at the end after scrolling up")
	}
	r.say("while reading\n")
	m.until(t, "the update", func() bool { return len(m.c) == 0 && !r.logQueued })
	if r.Log.Text != text || r.scroll.Offset.Y != up {
		t.Error("the report changed under the reader")
	}
	// One notch of a Mac's wheel (10 points) up from the end is enough.
	scrollTo(r.Log.Size().Height - r.scroll.Size().Height)
	m.until(t, "the update", func() bool { return len(m.c) == 0 && !r.logQueued })
	scrollTo(r.scroll.Offset.Y - 10)
	notch := r.scroll.Offset.Y
	r.say("after a notch\n")
	m.until(t, "the update", func() bool { return len(m.c) == 0 && !r.logQueued })
	if r.scroll.Offset.Y != notch || strings.Contains(r.Log.Text, "after a notch") {
		t.Error("pulled back to the end after one notch up")
	}

	// Back to the end: caught up.
	scrollTo(r.Log.Size().Height - r.scroll.Size().Height)
	m.until(t, "catching up", func() bool { return strings.HasSuffix(r.Log.Text, "after a notch\n") })
	if !atEnd() {
		t.Error("not at the end after catching up")
	}

	// The task ends while the user is scrolled up: its last lines are drawn,
	// and the reader is left where they were.
	scrollTo(100)
	r.say("hidden for now\n")
	m.until(t, "the update", func() bool { return len(m.c) == 0 && !r.logQueued })
	r.finish(errors.New("boom"))
	m.until(t, "the end", func() bool { return strings.HasSuffix(r.Log.Text, "Error: boom\n") })
	if r.scroll.Offset.Y != 100 {
		t.Errorf("offset %v, want the reader's 100", r.scroll.Offset.Y)
	}
}

// The whole report is saved to a new file, never over another; saving can be
// cancelled; a folder that can't be written to is said.
func TestRunSaveReport(t *testing.T) {
	m := fakeMain(t)
	w := test.NewTempWindow(t, nil)
	r, _ := newRun(w, "Shrinking", shrinkNotes, func() {})
	if r.Save.Visible() {
		t.Error("Save without a way to choose a folder")
	}
	dir := t.TempDir()
	var pick atomic.Pointer[string]
	pick.Store(&dir)
	r.saveTo(func(string, string) (string, error) { return *pick.Load(), nil })
	for i := range 500 {
		r.say("line %d\n", i)
	}
	test.Tap(r.Save)
	m.until(t, "the save", func() bool { return w.Canvas().Overlays().Top() != nil })
	files, _ := filepath.Glob(filepath.Join(dir, "Brennan Toolkit report *.txt"))
	if len(files) != 1 {
		t.Fatal(files)
	}
	if b, _ := os.ReadFile(files[0]); string(b) != r.Text() {
		t.Error("not the whole report")
	}
	w.Canvas().Overlays().Remove(w.Canvas().Overlays().Top())

	at := time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC)
	p1, err1 := writeReport(dir, "a", at)
	p2, err2 := writeReport(dir, "b", at)
	if err1 != nil || err2 != nil || p1 == p2 || !strings.HasSuffix(p2, "(2).txt") {
		t.Errorf("%s %s %v %v", p1, p2, err1, err2)
	}
	if _, err := writeReport(filepath.Join(dir, "missing"), "x", at); err == nil {
		t.Error("wrote into a folder that isn't there")
	}

	pick.Store(new(string)) // cancelled: nothing happens
	test.Tap(r.Save)
	time.Sleep(20 * time.Millisecond)
	m.until(t, "nothing", func() bool { return len(m.c) == 0 })
	if w.Canvas().Overlays().Top() != nil {
		t.Error("a dialogue after cancelling")
	}
	missing := filepath.Join(dir, "missing")
	pick.Store(&missing)
	test.Tap(r.Save)
	m.until(t, "the error", func() bool { return w.Canvas().Overlays().Top() != nil })
	if !strings.Contains(strings.ToLower(text(w.Canvas().Overlays().Top())), "couldn't save the report") {
		t.Error(text(w.Canvas().Overlays().Top()))
	}
}

// Every app choice a message quotes is one the app shows, so following its
// advice finds it (a renamed choice once left a message naming the old one).
func TestTermsNameRealChoices(t *testing.T) {
	var all []string
	for _, l := range [][]string{labels(asChoices), labels(existingChoices), labels(idChoices), labels(kindChoices)} {
		all = append(all, l...)
	}
	re := regexp.MustCompile(`choosing "([^"]+)" and "([^"]+)"`)
	m := re.FindStringSubmatch(terms.ReAdd)
	if m == nil {
		t.Fatalf("ReAdd quotes no choices: %q", terms.ReAdd)
	}
	for _, q := range m[1:] {
		if !slices.Contains(all, q) {
			t.Errorf("ReAdd quotes %q, which isn't a choice: %q", q, all)
		}
	}
}
