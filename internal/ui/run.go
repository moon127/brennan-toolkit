package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/moon127/brennan-toolkit/internal/pipeline"
)

// Run shows a task's report as it goes, with a button to stop it, and
// answers its questions with dialogues. The task runs on its own goroutine.
type Run struct {
	Log    *widget.Label
	Status *widget.Label
	Stop   *widget.Button
	Close  *widget.Button      // shown when the task has finished
	Bar    *widget.ProgressBar // tracks done of all, once the task says
	Done   chan struct{}       // closed when the task has finished
	// The task's question to go ahead, below the report so it can be read
	// first: Question, then Yes and No.
	Question *widget.Label
	Yes, No  *widget.Button

	w        fyne.Window
	scroll   *container.Scroll
	mu       sync.Mutex
	text     strings.Builder
	ctx      context.Context
	cancel   context.CancelFunc
	answer   chan bool
	declined bool   // the user said no: nothing was done
	closing  func() // asks before closing the window mid-task
	notes    runNotes
}

// runNotes say what stopping a task leaves, and how it can end.
type runNotes struct {
	stopping, stopped string // the status while stopping, and once stopped
	closing           string // why closing mid-task asks first
	declined          string // the status when the user says no
	partly            string // the status when some of it couldn't be done
}

var addNotes = runNotes{
	stopping: "Stopping… (the album being written is removed, so the drive holds only whole albums)",
	stopped:  "Stopped. Eject the drive before unplugging it.",
	closing:  "The album being written is removed, so the drive holds only whole albums.",
	declined: "Nothing was written.",
	partly:   "Finished, but some albums couldn't be added: see the end of the report.",
}

// newRun builds the run screen. back is called by Close.
func newRun(w fyne.Window, title string, notes runNotes, back func()) (*Run, fyne.CanvasObject) {
	r := &Run{w: w, notes: notes, Log: widget.NewLabel(""), Status: widget.NewLabel("Working…"), Done: make(chan struct{})}
	r.Log.Wrapping = fyne.TextWrapWord
	r.Log.TextStyle = fyne.TextStyle{Monospace: true}
	r.scroll = container.NewVScroll(r.Log)
	r.Bar = widget.NewProgressBar()
	r.Bar.Hide()
	r.Stop = widget.NewButton("Stop", r.stop)
	r.Close = widget.NewButton("Done", func() {
		w.SetCloseIntercept(nil)
		back()
	})
	r.Close.Importance = widget.HighImportance
	r.Close.Hide()
	r.Question = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	r.Question.Wrapping = fyne.TextWrapWord
	r.Yes = widget.NewButton("Yes", func() { r.reply(true) })
	r.Yes.Importance = widget.HighImportance
	r.No = widget.NewButton("No", func() { r.reply(false) })
	r.showQuestion(false)
	head := widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	foot := container.NewBorder(nil, nil, r.Stop, container.NewHBox(r.No, r.Yes, r.Close), r.Question)
	return r, container.NewBorder(container.NewVBox(head, r.Status, r.Bar), foot, nil, nil, r.scroll)
}

// stop stops the task: the album being written is removed, so the drive holds
// only whole albums.
func (r *Run) stop() {
	r.Stop.Disable()
	r.showQuestion(false)
	r.Status.SetText(r.notes.stopping)
	if r.cancel != nil {
		r.cancel()
	}
}

func (r *Run) showQuestion(on bool) {
	for _, o := range []fyne.CanvasObject{r.Question, r.Yes, r.No} {
		if on {
			o.Show()
		} else {
			o.Hide()
		}
	}
}

func (r *Run) reply(yes bool) {
	r.showQuestion(false)
	if r.answer != nil {
		r.answer <- yes
		r.answer = nil
	}
}

// start runs task on its own goroutine, then shows how it ended.
func (r *Run) start(task func(ctx context.Context, ui pipeline.UI) error) {
	ctx, cancel := context.WithCancel(context.Background())
	r.ctx, r.cancel = ctx, cancel
	ui := pipeline.UI{Say: r.say, Confirm: r.confirm, Asker: asker{r}, Terms: terms, Progress: r.progress}
	// Closing the window mid-task would leave half an album on the drive: ask,
	// then stop the task and wait for it before closing.
	r.closing = func() {
		d := dialog.NewConfirm("Stop and close?", "Brennan Toolkit is still working. Stop it and close? "+
			r.notes.closing, func(ok bool) {
			if !ok {
				return
			}
			r.stop()
			go func() {
				<-r.Done
				onMain(r.w.Close)
			}()
		}, r.w)
		d.SetConfirmText("Stop and close")
		d.SetDismissText("Keep going")
		d.Show()
	}
	r.w.SetCloseIntercept(r.closing)
	go func() {
		defer close(r.Done)
		defer cancel()
		err := task(ctx, ui)
		onMain(func() { r.finish(err) })
	}()
}

func (r *Run) finish(err error) {
	r.w.SetCloseIntercept(nil)
	r.Stop.Hide()
	r.showQuestion(false)
	r.Close.Show()
	switch {
	case errors.Is(err, context.Canceled):
		r.Status.SetText(r.notes.stopped)
	case errors.Is(err, pipeline.ErrNotConverted) || errors.Is(err, pipeline.ErrNotShrunk):
		r.Status.SetText(r.notes.partly)
		r.say("\n%v\n", err)
	case err == nil && r.declined:
		r.Status.SetText(r.notes.declined)
	case err != nil:
		r.Status.SetText("It didn't finish: see the end of the report.")
		r.say("\nError: %v\n", err)
	default:
		r.Status.SetText("Finished.")
	}
}

// progress shows done of total tracks; a total of 0 hides the bar. Safe
// from any goroutine.
func (r *Run) progress(done, total int) { r.bar("Tracks: %d of %d", done, total) }

// reading shows how much of a folder has been read.
func (r *Run) reading(done, total int) { r.bar("Reading the folder: %d of %d files", done, total) }

func (r *Run) bar(format string, done, total int) {
	onMain(func() {
		if total <= 0 {
			r.Bar.Hide()
			return
		}
		r.Bar.TextFormatter = func() string { return fmt.Sprintf(format, done, total) }
		r.Bar.Max = float64(total)
		r.Bar.SetValue(float64(done))
		r.Bar.Show()
	})
}

// say adds to the report; safe from any goroutine.
func (r *Run) say(format string, a ...any) {
	r.mu.Lock()
	fmt.Fprintf(&r.text, format, a...)
	text := r.text.String()
	r.mu.Unlock()
	onMain(func() {
		r.Log.SetText(text)
		r.scroll.ScrollToBottom()
	})
}

// Text is the report so far.
func (r *Run) Text() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.text.String()
}

// ask shows a question built by show (on the app's goroutine) and waits for
// its answer, or for the task to be stopped, which takes the question away
// (show returns how).
func ask[T any](ctx context.Context, show func(answer func(T)) (hide func())) (T, error) {
	c := make(chan T, 1)
	hidden := make(chan func(), 1)
	onMain(func() { hidden <- show(func(v T) { c <- v }) })
	select {
	case v := <-c:
		return v, nil
	case <-ctx.Done():
		go func() { hide := <-hidden; onMain(hide) }()
		var zero T
		return zero, ctx.Err()
	}
}

// confirm asks below the report, so the plan can be scrolled through first.
func (r *Run) confirm(ctx context.Context, question string) (bool, error) {
	yes, err := ask(ctx, func(answer func(bool)) func() {
		c := make(chan bool, 1)
		r.answer = c
		r.Question.SetText(question)
		r.showQuestion(true)
		go func() { answer(<-c) }() // false once closed
		return func() {
			r.showQuestion(false)
			r.answer = nil
			close(c)
		}
	})
	if err == nil && !yes {
		r.declined = true
	}
	return yes, err
}

// asker answers MusicBrainz's questions (idfile.Asker) with dialogues.
type asker struct{ r *Run }

func (a asker) ctx() context.Context { return a.r.ctx }

// Pick shows the choices as a list; "None of these" is -1.
func (a asker) Pick(question string, choices []string, def int) (int, error) {
	return ask(a.ctx(), func(answer func(int)) func() {
		none := "None of these"
		radio := widget.NewRadioGroup(append(append([]string{}, choices...), none), nil)
		if def >= 0 && def < len(choices) {
			radio.SetSelected(choices[def])
		}
		text := widget.NewLabel(question)
		text.Wrapping = fyne.TextWrapWord
		d := dialog.NewCustomWithoutButtons("Which is it?", container.NewBorder(text, nil, nil, nil, container.NewVScroll(radio)), a.r.w)
		ok := widget.NewButton("OK", func() {
			d.Hide()
			answer(indexOf(choices, radio.Selected))
		})
		ok.Importance = widget.HighImportance
		d.SetButtons([]fyne.CanvasObject{ok})
		d.Resize(fyne.NewSize(520, 400))
		d.Show()
		return d.Hide
	})
}

func indexOf(choices []string, s string) int {
	for i, c := range choices {
		if c == s {
			return i
		}
	}
	return -1
}

// Name asks for a name, offering def; "" when the user stops.
func (a asker) Name(question, def string) (string, error) {
	return ask(a.ctx(), func(answer func(string)) func() {
		entry := widget.NewEntry()
		entry.SetText(def)
		text := widget.NewLabel(question)
		text.Wrapping = fyne.TextWrapWord
		d := dialog.NewCustomConfirm("Name it", "OK", "Stop", container.NewVBox(text, entry), func(ok bool) {
			if ok {
				answer(entry.Text)
				return
			}
			answer("")
		}, a.r.w)
		d.Resize(fyne.NewSize(480, 200))
		d.Show()
		return d.Hide
	})
}

// Confirm asks a yes-or-no question.
func (a asker) Confirm(question string) (bool, error) {
	return ask(a.ctx(), func(answer func(bool)) func() {
		d := dialog.NewConfirm("Brennan Toolkit", question, answer, a.r.w)
		d.SetConfirmText("Yes")
		d.SetDismissText("No")
		d.Show()
		return d.Hide
	})
}

// terms name the app's choices in the pipeline's messages.
var terms = pipeline.Terms{
	Existing: `"Albums already there"`,
	FFmpeg:   "under Advanced > ffmpeg",
	Out:      `"Put the copies" (a folder of their own)`,
	Deleting: `"Delete each original once its copy is checked"`,
	CopyRest: `"Copy the rest as it is"`,
	Again:    "shrink the folder again",
	Delete:   `shrink the folder again with "Delete each original once its copy is checked" ticked`,
	ReAdd:    `add them again with "Add music to my JB7", choosing "All MP3 (takes less space)" and "Replace them with the new copy"`,
}
