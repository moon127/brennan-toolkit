package ui

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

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
	Close  *widget.Button // shown when the task has finished
	Save   *widget.Button // saves the whole report to a file
	// pick asks for a folder (Env.PickFolder); without it, there's no Save.
	pick func(title, start string) (string, error)
	Bar  *widget.ProgressBar // tracks done of all, once the task says
	Done chan struct{}       // closed when the task has finished
	// The task's question to go ahead, below the report so it can be read
	// first: Question, then Yes and No.
	Question *widget.Label
	Yes, No  *widget.Button

	w      fyne.Window
	scroll *container.Scroll
	mu     sync.Mutex
	text   strings.Builder

	// Updates waiting for the app's goroutine: each is drawn once, with the
	// latest text or count, however many came meanwhile (a long run sends
	// thousands faster than a window can lay them out); the report at most
	// every drawEvery.
	logQueued bool
	follow    bool // the report keeps to its end: the user hasn't scrolled up from it
	behind    bool // not drawn while the user was scrolled up reading it
	ended     bool // the task has finished: the report is always drawn
	drawn     time.Time
	bars      latest
	ctx       context.Context
	cancel    context.CancelFunc
	answer    chan bool
	declined  bool   // the user said no: nothing was done
	closing   func() // asks before closing the window mid-task
	notes     runNotes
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

// shareNotes are addNotes for a player's network share, which isn't ejected.
var shareNotes = runNotes{
	stopping: "Stopping… (the album being written is removed, so the share holds only whole albums)",
	stopped:  "Stopped. On the player, run Scan Disk to see the albums added.",
	closing:  "The album being written is removed, so the share holds only whole albums.",
	declined: addNotes.declined,
	partly:   addNotes.partly,
}

// newRun builds the run screen. back is called by Close.
func newRun(w fyne.Window, title string, notes runNotes, back func()) (*Run, fyne.CanvasObject) {
	r := &Run{w: w, notes: notes, Log: widget.NewLabel(""), Status: widget.NewLabel("Working…"), Done: make(chan struct{}), follow: true}
	r.Log.Wrapping = fyne.TextWrapWord
	r.Log.TextStyle = fyne.TextStyle{Monospace: true}
	r.scroll = container.NewVScroll(r.Log)
	// Following is the user's choice, made by scrolling: not the window's
	// shape, which a resize or a question appearing below can change.
	r.scroll.OnScrolled = func(fyne.Position) {
		follow := r.atEnd()
		r.mu.Lock()
		r.follow = follow
		behind := r.behind
		r.mu.Unlock()
		if behind && follow {
			r.say("")
		}
	}
	r.Bar = widget.NewProgressBar()
	r.Bar.Hide()
	r.Stop = widget.NewButton("Stop", r.stop)
	r.Close = widget.NewButton("Done", func() {
		w.SetCloseIntercept(nil)
		back()
	})
	r.Close.Importance = widget.HighImportance
	r.Close.Hide()
	r.Save = widget.NewButton("Save report…", r.save)
	r.Save.Hide()
	r.Question = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	r.Question.Wrapping = fyne.TextWrapWord
	r.Yes = widget.NewButton("Yes", func() { r.reply(true) })
	r.Yes.Importance = widget.HighImportance
	r.No = widget.NewButton("No", func() { r.reply(false) })
	r.showQuestion(false)
	head := widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	foot := container.NewBorder(nil, nil, container.NewHBox(r.Stop, r.Save), container.NewHBox(r.No, r.Yes, r.Close), r.Question)
	return r, container.NewBorder(container.NewVBox(head, r.Status, r.Bar), foot, nil, nil, r.scroll)
}

// saveTo lets the report be saved, asking for a folder with pick.
func (r *Run) saveTo(pick func(title, start string) (string, error)) {
	r.pick = pick
	r.Save.Show()
}

// save writes the whole report, as it is so far, to a new file in a folder
// the user chooses: the window shows only its latest lines.
func (r *Run) save() {
	text := r.Text()
	go func() {
		dir, err := r.pick("Choose where to save the report", "")
		if err != nil || dir == "" {
			if err != nil {
				onMain(func() { showError(err, r.w) })
			}
			return
		}
		path, err := writeReport(dir, text, time.Now())
		onMain(func() {
			if err != nil {
				showError(fmt.Errorf("couldn't save the report: %w", err), r.w)
				return
			}
			dialog.ShowInformation("Report saved", "Saved as "+path, r.w)
		})
	}()
}

// writeReport writes text to a new file in dir, named by the time, and
// returns its path. An existing file is never replaced.
func writeReport(dir, text string, at time.Time) (string, error) {
	base := "Brennan Toolkit report " + at.Format("2006-01-02 15.04.05")
	for i := 1; ; i++ {
		name := base + ".txt"
		if i > 1 {
			name = fmt.Sprintf("%s (%d).txt", base, i)
		}
		path := filepath.Join(dir, name)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) && i < 100 {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.WriteString(text)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			_ = os.Remove(path)
			return "", err
		}
		return path, nil
	}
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
	r.mu.Lock()
	r.ended = true
	r.mu.Unlock()
	defer r.say("") // the whole report drawn, even if the user is scrolled up
	r.w.SetCloseIntercept(nil)
	r.Stop.Hide()
	r.showQuestion(false)
	r.Close.Show()
	switch {
	case errors.Is(err, context.Canceled):
		r.Status.SetText(r.notes.stopped)
	case errors.Is(err, pipeline.ErrNotConverted) || errors.Is(err, pipeline.ErrNotShrunk) || errors.Is(err, pipeline.ErrNotFixed):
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
	set := func() {
		if total <= 0 {
			r.Bar.Hide()
			return
		}
		r.Bar.TextFormatter = func() string { return fmt.Sprintf(format, done, total) }
		r.Bar.Max = float64(total)
		r.Bar.SetValue(float64(done))
		r.Bar.Show()
	}
	r.bars.do(set)
}

// latest runs, on the app's goroutine, only the latest of the updates given
// it meanwhile: a count that changes thousands of times a second is drawn
// once each time the app gets to it.
type latest struct {
	mu     sync.Mutex
	queued bool
	f      func()
}

// do runs f, unless a later update replaces it first. Safe from any goroutine.
func (l *latest) do(f func()) {
	l.mu.Lock()
	l.f = f
	queued := l.queued
	l.queued = true
	l.mu.Unlock()
	if queued {
		return // the update already waiting runs this one
	}
	onMain(func() {
		l.mu.Lock()
		f := l.f
		l.queued = false
		l.mu.Unlock()
		f()
	})
}

// shownLines is how much of the report the window shows: the latest lines.
// The whole report is kept (Text).
const shownLines = 200

// drawEvery is how often, at most, the report is drawn again: laying it out
// takes the app's goroutine away from clicks and drawing.
const drawEvery = 200 * time.Millisecond

// say adds to the report; safe from any goroutine.
func (r *Run) say(format string, a ...any) {
	r.mu.Lock()
	fmt.Fprintf(&r.text, format, a...)
	queued := r.logQueued
	r.logQueued = true
	wait := time.Until(r.drawn.Add(drawEvery))
	r.mu.Unlock()
	if queued {
		return // the update already waiting shows this too
	}
	draw := func() {
		// Kept still while the user is scrolled up reading it: laying the
		// report out again under them makes scrolling stutter. Scrolling back
		// to the end catches up (OnScrolled), and so does the task ending.
		r.mu.Lock()
		r.logQueued = false
		follow := r.follow
		r.behind = !follow && !r.ended
		behind := r.behind
		r.drawn = time.Now()
		text := ""
		if !behind {
			text = shown(r.text.String())
		}
		r.mu.Unlock()
		if behind {
			return
		}
		r.Log.SetText(text)
		if !follow {
			return // the end is drawn, but the reader stays where they are
		}
		// The scroll still has the report's old size until it's next laid
		// out, so ScrollToBottom alone would stop short of the new end.
		r.Log.Resize(fyne.NewSize(r.Log.Size().Width, r.Log.MinSize().Height))
		r.scroll.ScrollToBottom()
	}
	if wait <= 0 {
		onMain(draw)
		return
	}
	time.AfterFunc(wait, func() { onMain(draw) })
}

// atEnd reports whether the report is scrolled to its end (or not on screen
// yet, or short enough to be seen whole). On the app's goroutine.
func (r *Run) atEnd() bool {
	view := r.scroll.Size().Height
	// Exact, give or take rounding: the report is sized before scrolling to
	// its end, and a Mac's wheel moves it only 10 points a notch.
	return view == 0 || r.scroll.Offset.Y+view >= r.Log.Size().Height-0.5
}

// shown is the end of a report, as the window shows it.
func shown(text string) string {
	n := strings.Count(text, "\n")
	if n <= shownLines {
		return text
	}
	i := 0
	for range n - shownLines {
		i += strings.IndexByte(text[i:], '\n') + 1
	}
	return fmt.Sprintf("(%d earlier lines not shown: Save report keeps them all)\n", n-shownLines) + text[i:]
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
	ReAdd:    `add them again with Add music (your player chosen at the top), choosing "Smallest: everything MP3" and "Replace them with the new copy"`,
	Details:  "album details file",
	Bitrate:  `"MP3 quality"`,
	Quality:  `"Quality"`,
	Lossless: `"Convert: Lossless ones"`,
}
