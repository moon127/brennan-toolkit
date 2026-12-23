package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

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
