package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/moon127/brennan-toolkit/internal/fix"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/pipeline"
	"github.com/moon127/brennan-toolkit/internal/settings"
	"github.com/moon127/brennan-toolkit/internal/tagwrite"
)

// FixDescription is shown under the home screen's Fix my music button.
const FixDescription = "Find mistakes in your music's tags, such as a missing year or an artist spelt two ways, " +
	"and fix them, with an undo."

// The lookup services, as the settings and Env.Lookup name them.
const (
	lookupMusicBrainz = "musicbrainz"
	lookupDiscogs     = "discogs"
)

// lookupChoices: whether, and where, albums are looked up. The first is the
// default.
var lookupChoices = []choice[string]{
	{"No: just check the tags (recommended)", ""},
	{"On MusicBrainz: free, with no account", lookupMusicBrainz},
	{"On Discogs: needs your Discogs token", lookupDiscogs},
}

// noBackup is what Backup shows when no backup is made.
const noBackup = "No backup"

// tokenFrom names where the app's Discogs token is, for a refused token's
// message.
const tokenFrom = "the Discogs token box"

// fixUndoHint is how to put a run back, said after it.
const fixUndoHint = "To put them back as they were, choose Put back a run on the Fix my music screen."

// Fix is the "Fix my music" screen: it checks a folder's tags, then offers
// the fixes to review.
type Fix struct {
	Folder       *widget.Label
	ChooseFolder *widget.Button
	Lookup       *widget.Select
	Token        *widget.Entry // shown for Discogs only; hidden as a password is
	Backup       *widget.Label
	ChooseBackup *widget.Button
	NoBackup     *widget.Button
	Check        *widget.Button
	PutBack      *widget.Button
	ReviewAgain  *widget.Button // back to the review, once there is one
	Run          *Run           // the last run started
	Review       *Review        // the fixes the last check proposed, if any
	Content      fyne.CanvasObject
	FFmpeg       *widget.Entry // under Advanced: shared with the other screens
	ChooseFFmpeg *widget.Button
	tokenNote    *widget.Label
	backupRow    *fyne.Container // the backup folder and its buttons
	w            fyne.Window
	env          Env
}

// newFix builds the Fix my music screen; back returns to the home screen.
func newFix(w fyne.Window, env Env, back func()) *Fix {
	f := &Fix{w: w, env: env}
	saved := loadSettings(env, w)
	f.FFmpeg = widget.NewEntry()
	f.FFmpeg.SetPlaceHolder("the one that comes with Brennan Toolkit")
	f.FFmpeg.SetText(saved.FFmpeg)
	f.ChooseFFmpeg = chooseFFmpeg(env, w, f.FFmpeg)

	f.Folder = widget.NewLabel(cmpOr(saved.Fix.Folder, "No folder chosen"))
	f.Folder.Wrapping = fyne.TextWrapBreak
	f.ChooseFolder = widget.NewButton("Choose…", func() { choose(env, w, "Choose your music folder", f.Folder, func() {}) })

	f.Token = widget.NewPasswordEntry()
	f.Token.SetPlaceHolder("Paste your Discogs personal access token")
	f.Token.SetText(saved.Fix.DiscogsToken)
	f.Lookup = widget.NewSelect(labels(lookupChoices), func(string) { f.shown() })
	f.Lookup.SetSelected(lookupChoices[0].label)

	f.Backup = widget.NewLabel(cmpOr(saved.Fix.Backup, noBackup))
	f.Backup.Wrapping = fyne.TextWrapBreak
	f.ChooseBackup = widget.NewButton("Choose…", func() { choose(env, w, "Choose a folder for the backup copies", f.Backup, f.shown) })
	f.NoBackup = widget.NewButton("No backup", func() { f.Backup.SetText(noBackup); f.shown() })
	f.backupRow = container.NewBorder(nil, nil, nil, container.NewHBox(f.ChooseBackup, f.NoBackup), f.Backup)
	f.tokenNote = description("Make a Discogs token on discogs.com, under Settings, Developers. It's kept in the settings, and sent only to Discogs.")
	f.shown()

	f.Check = widget.NewButton("Check my music", f.check)
	f.Check.Importance = widget.HighImportance
	f.PutBack = widget.NewButton("Put back a run…", f.putBack)
	f.ReviewAgain = widget.NewButton("Review the fixes", func() { f.w.SetContent(f.Review.Content) })
	f.ReviewAgain.Hide()

	music := widget.NewCard("1. Your music", "The folder you keep your music in: one album, an artist, or your whole library",
		row(f.Folder, f.ChooseFolder))
	lookup := widget.NewCard("2. Look albums up online", "Not sure? Leave it off: looking up takes a few seconds an album",
		container.NewVBox(f.Lookup, f.Token, f.tokenNote))
	backup := widget.NewCard("3. Backup", "Before a file is changed, a copy of it as it was can be kept here. Not sure? Choose a new folder on another drive",
		container.NewVBox(f.backupRow,
			widget.NewAccordion(widget.NewAccordionItem("Advanced", widget.NewForm(widget.NewFormItem("ffmpeg",
				container.NewBorder(nil, nil, nil, f.ChooseFFmpeg, f.FFmpeg)))))))
	note := description("Nothing is changed until you've chosen which fixes to make, and every change can be put back.")
	f.Content = container.NewBorder(nil, container.NewBorder(nil, nil, widget.NewButton("Back", back),
		container.NewHBox(f.PutBack, f.ReviewAgain, f.Check)), nil, nil,
		container.NewVScroll(container.NewVBox(music, lookup, backup, note)))
	return f
}

// shown shows the token box for Discogs only, and the No backup button only
// with a backup folder chosen.
func (f *Fix) shown() {
	if f.backupRow == nil {
		return
	}
	if pick(lookupChoices, f.Lookup.Selected) == lookupDiscogs {
		f.Token.Show()
		f.tokenNote.Show()
	} else {
		f.Token.Hide()
		f.tokenNote.Hide()
	}
	if f.Backup.Text == noBackup {
		f.NoBackup.Hide()
	} else {
		f.NoBackup.Show()
	}
	f.backupRow.Refresh() // laid out again for the button shown or hidden
}

// setReview keeps the review r (nil: none), offering to go back to it.
func (f *Fix) setReview(r *Review) {
	f.Review = r
	if r == nil {
		f.ReviewAgain.Hide()
	} else {
		f.ReviewAgain.Show()
	}
	if c, ok := f.Content.(*fyne.Container); ok {
		c.Refresh()
	}
}

// back goes from the review to the Fix screen.
func (f *Fix) back() { f.w.SetContent(f.Content) }

// backupFolder is the backup folder chosen, or "".
func (f *Fix) backupFolder() string {
	if f.Backup.Text == noBackup {
		return ""
	}
	return f.Backup.Text
}

// logDir is where runs are logged: the settings folder's "Fix log".
func (f *Fix) logDir() (string, error) {
	if f.env.Settings == nil {
		return "", errors.New("can't find the settings folder, where the record of changes is kept, so nothing can be changed")
	}
	return fix.LogDir(f.env.Settings.Dir), nil
}

// fixNotes say what stopping a fix leaves.
var fixNotes = runNotes{
	stopping: "Stopping… (a file being changed is finished or left as it was)",
	stopped:  "Stopped. The files already changed stay changed, and can be put back like any other run.",
	closing:  "A file being changed is finished or left as it was, never half-changed.",
	declined: "Nothing was changed.",
	partly:   "Finished, but some files couldn't be changed: see the end of the report.",
}

// checkNotes say what stopping a check leaves: nothing changed.
var checkNotes = runNotes{
	stopping: "Stopping…",
	stopped:  "Stopped. Nothing was changed.",
	closing:  "Nothing has been changed.",
	declined: "Nothing was changed.",
	partly:   "Finished.",
}

// check checks the choices, then reads and checks the folder on the run
// screen. When there are fixes that can be made, the run's last button opens
// the review.
func (f *Fix) check() {
	root := f.Folder.Text
	if !filepath.IsAbs(root) {
		dialog.ShowInformation("Choose your music", "Choose your music folder first.", f.w)
		return
	}
	if st, err := os.Stat(root); err != nil || !st.IsDir() {
		dialog.ShowInformation("Choose your music", "Can't open "+root+": choose the folder again "+
			"(if it's on a drive, plug the drive in).", f.w)
		return
	}
	if _, err := f.logDir(); err != nil {
		showError(err, f.w)
		return
	}
	source := pick(lookupChoices, f.Lookup.Selected)
	token := strings.TrimSpace(f.Token.Text)
	if source == lookupDiscogs && (token == "" || !settings.ValidToken(token)) {
		dialog.ShowInformation("Your Discogs token", "Paste your Discogs personal access token into the box under "+
			"Look albums up online: only letters and digits, with no spaces. Make one on discogs.com, under Settings, Developers.", f.w)
		return
	}
	saveSettings(f.env, f.w, func(s *settings.Settings) {
		// The token only when it's used: the box may be empty only because
		// the settings couldn't be read when the screen opened.
		if source == lookupDiscogs {
			s.Fix.DiscogsToken = token
		}
		s.Fix.Folder, s.Fix.Backup = root, f.backupFolder()
		s.FFmpeg = strings.TrimSpace(f.FFmpeg.Text)
	})
	f.setReview(nil)
	env, ff := f.env, strings.TrimSpace(f.FFmpeg.Text)
	covers := filepath.Join(env.Settings.Dir, "Fix covers")
	run, content := newRun(f.w, "Checking "+root, checkNotes, func() {
		if f.Review != nil {
			f.w.SetContent(f.Review.Content)
			return
		}
		f.w.SetContent(f.Content)
	})
	f.Run = run
	run.saveTo(env.PickFolder)
	f.w.SetContent(content)
	run.start(func(ctx context.Context, ui pipeline.UI) error {
		tools, prober, err := env.Tools(ctx, ff)
		if err != nil {
			return err
		}
		ui.Say("Reading the music in %s…\n", root)
		lib, err := env.Scan(ctx, root, library.Options{Kind: library.KindAuto, Prober: prober,
			Progress: func(p library.Progress) { run.reading(p.Done, p.Total) }})
		run.reading(0, 0)
		if err != nil {
			return fmt.Errorf("couldn't read %s: %w", root, err)
		}
		for _, sk := range lib.Skipped {
			ui.Say("Couldn't open %s, so its music isn't checked: %v\n", sk.Path, plainError(sk.Err))
		}
		ui.Say("\n")
		ps := fix.Check(lib)
		props := fix.Propose(lib, ps)
		refused := pipeline.RefuseFix(lib)
		var looked pipeline.LookupResult
		if source != "" && refused == nil {
			albums := slices.DeleteFunc(pipeline.WithProblems(ps), func(a *library.Album) bool {
				return !slices.ContainsFunc(a.Tracks, func(t *library.Track) bool { return t.Err == nil && tagwrite.Supported(t.Path, t.Info) == "" })
			})
			lk := pipeline.LookupService{Service: env.Lookup(source, token), Covers: covers, TokenFrom: tokenFrom}
			if looked, err = pipeline.LookUp(ctx, lk, albums, true, ui.Say); err != nil && !errors.Is(err, context.Canceled) {
				return err
			}
			props = fix.PreferOwnCovers(fix.Limit(append(props, looked.Props...), nil))
			ui.Say("\n")
		} else if source != "" {
			ui.Say("The albums aren't looked up: %v.\n\n", refused)
		}
		if len(lib.Albums) == 0 {
			ui.Say("No albums found in %s.\n", root)
			return nil
		}
		listed := pipeline.FixReport(ui.Say, lib, ps, props, looked.Notes, false)
		if n := unreadTracks(lib); n > 0 {
			ui.Say("%s couldn't be read, so %s checked.\n", pipeline.Plural(n, "track"),
				map[bool]string{true: "it wasn't", false: "they weren't"}[n == 1])
		}
		if looked.Stopped != "" {
			ui.Say("Lookups stopped: %s.\n", looked.Stopped)
		}
		if ctx.Err() != nil {
			return ctx.Err() // stopped: what was found is listed, and nothing more
		}
		if !listed {
			return nil
		}
		if refused != nil {
			if len(props) > 0 {
				ui.Say("\nThe fixes can't be made here: %v.\n", refused)
			} else {
				ui.Say("\nNo fixes can be made here: %v.\n", refused)
			}
			return nil
		}
		keep, left := pipeline.FixWritable(props)
		if len(left) > 0 {
			ui.Say("\n")
			for _, why := range sortedKeys(left) {
				ui.Say("%s can't be changed here: %s.\n", pipeline.Plural(left[why], "file"), why)
			}
		}
		if len(keep) == 0 {
			ui.Say("\nNothing was changed. Fix the tags in the program you keep your music in, then add the albums again.\n")
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		ui.Say("\nNothing has been changed yet. Choose Review the fixes to choose which to make.\n")
		fixed := map[*library.Album]bool{}
		for _, p := range keep {
			fixed[p.Album] = true
		}
		if slices.ContainsFunc(pipeline.WithProblems(ps), func(a *library.Album) bool { return !fixed[a] }) {
			ui.Say("Albums with no fix to choose need fixing in the program you keep your music in.\n")
		}
		onMain(func() {
			f.setReview(newReview(f, lib, keep, prober, tools.FFmpeg))
			run.Close.SetText("Review the fixes")
		})
		return nil
	})
}

// unreadTracks counts the tracks that couldn't be read, which aren't checked.
func unreadTracks(lib *library.Library) int {
	n := 0
	for _, a := range lib.Albums {
		for _, t := range a.Tracks {
			if t.Err != nil {
				n++
			}
		}
	}
	return n
}

func sortedKeys(m map[string]int) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// Review is the review of the proposed fixes: each fix, and each part of it,
// ticked to make it. Nothing is ticked at first.
type Review struct {
	Kinds   []*widget.Check // one per kind of fix: ticks or unticks them all
	Items   []*ReviewItem
	Count   *widget.Label // how many files the ticked fixes change
	Go      *widget.Button
	Content fyne.CanvasObject
	f       *Fix
	lib     *library.Library
	prober  library.Prober
	ffmpeg  string
	bulk    bool // ticking a whole kind: counted once, at the end
}

// ReviewItem is one proposed fix: ticked to make it, and its parts (a
// field's changes, or the cover art), unticked to leave that part out.
type ReviewItem struct {
	Proposal fix.Proposal
	On       *widget.Check
	Parts    []*widget.Check
	Lines    []*widget.Label  // each part's changes, beside its box (wrapped: a check's own label can't be)
	fields   []tagwrite.Field // the parts' fields; "" for the cover art
}

// newReview builds the review of props, the fixes that can be made in lib.
func newReview(f *Fix, lib *library.Library, props []fix.Proposal, prober library.Prober, ffmpeg string) *Review {
	r := &Review{f: f, lib: lib, prober: prober, ffmpeg: ffmpeg}
	r.Count = widget.NewLabel("")
	r.Go = widget.NewButton("Make the changes…", r.confirm)
	r.Go.Importance = widget.HighImportance

	byKind := map[fix.Kind][]*ReviewItem{}
	var kinds []fix.Kind
	list := container.NewVBox()
	for _, p := range props {
		it := &ReviewItem{Proposal: p}
		// A check's label is one line: the album, then the fix beside it in words.
		it.On = widget.NewCheck(pipeline.AlbumName(p.Album, lib.Root), nil)
		what := p.What
		switch {
		case p.Unsure: // it says so already
		case p.Replaces:
			what += ". This changes tags that are set already: check each one"
		}
		parts := container.NewVBox(description(what))
		parts.Objects[0].(*widget.Label).Alignment = fyne.TextAlignLeading
		for _, part := range pipeline.FixParts(p) {
			c := widget.NewCheck("", func(bool) { r.counted() })
			c.SetChecked(true)
			c.Disable()
			l := widget.NewLabel(strings.Join(part.Lines, "\n"))
			l.Wrapping = fyne.TextWrapWord
			it.Parts = append(it.Parts, c)
			it.Lines = append(it.Lines, l)
			it.fields = append(it.fields, part.Field)
			parts.Add(container.NewBorder(nil, nil, c, nil, l))
		}
		it.On.OnChanged = func(on bool) {
			for _, c := range it.Parts {
				if on {
					c.Enable()
				} else {
					c.Disable()
				}
			}
			r.counted()
		}
		if len(byKind[p.Kind]) == 0 {
			kinds = append(kinds, p.Kind)
		}
		byKind[p.Kind] = append(byKind[p.Kind], it)
		r.Items = append(r.Items, it)
		list.Add(widget.NewCard("", "", container.NewVBox(it.On, container.NewPadded(parts))))
	}
	all := container.NewVBox()
	for _, k := range kinds {
		items := byKind[k]
		// Fixes from a release that may not be the album are ticked one by
		// one, after a look: not by a kind's box.
		items = slices.DeleteFunc(slices.Clone(items), func(it *ReviewItem) bool { return it.Proposal.Unsure })
		if len(items) == 0 {
			continue
		}
		c := widget.NewCheck(fmt.Sprintf("%s (%s)", k.Label(), pipeline.Plural(len(items), "fix")), func(on bool) {
			r.bulk = true
			for _, it := range items {
				it.On.SetChecked(on)
			}
			r.bulk = false
			r.counted()
		})
		r.Kinds = append(r.Kinds, c)
		all.Add(c)
	}
	intro := description("Tick the fixes to make. Read each one first: the left of the arrow is what the tag says now, " +
		"the right is what it will say, and (none) means the tag is removed. A fix that guesses from file names or from " +
		"your other albums can be wrong. Untick a line to leave that part out.")
	intro.Alignment = fyne.TextAlignLeading
	r.counted()
	r.Content = container.NewBorder(intro, container.NewBorder(nil, nil, widget.NewButton("Back", f.back),
		r.Go, r.Count), nil, nil, container.NewVScroll(container.NewVBox(widget.NewCard("", "Tick a whole kind at once", all), list)))
	return r
}

// Chosen is the ticked fixes, with only their ticked parts.
func (r *Review) Chosen() []fix.Proposal {
	var out []fix.Proposal
	for _, it := range r.Items {
		if !it.On.Checked {
			continue
		}
		p := it.Proposal
		on := map[tagwrite.Field]bool{}
		cover := false
		for i, c := range it.Parts {
			switch {
			case !c.Checked:
			case it.fields[i] == "":
				cover = true
			default:
				on[it.fields[i]] = true
			}
		}
		p.Changes = slices.DeleteFunc(slices.Clone(p.Changes), func(c fix.TrackChange) bool { return !on[c.Field] })
		if !cover {
			p.Cover = ""
		}
		if len(p.Changes) > 0 || p.Cover != "" {
			out = append(out, p)
		}
	}
	return out
}

// counted shows how many files the ticked fixes change.
func (r *Review) counted() {
	if r.Count == nil || r.bulk {
		return
	}
	n := len(fix.Accepted(r.Chosen(), nil))
	if n == 0 {
		r.Count.SetText("Nothing ticked")
		r.Go.Disable()
		return
	}
	r.Count.SetText(pipeline.Plural(n, "file") + " to change")
	r.Go.Enable()
}

// confirm asks once more, saying what's about to happen, then makes the
// changes.
func (r *Review) confirm() {
	chosen := r.Chosen()
	changes := fix.Accepted(chosen, nil)
	if len(changes) == 0 {
		return
	}
	// The backup folder is checked (and made) now, so a wrong one is said
	// while the ticks are still here to go back to.
	backup, err := pipeline.CheckFix(r.lib.Root, r.f.backupFolder())
	if err != nil {
		showError(err, r.f.w)
		return
	}
	text := fmt.Sprintf("Change the tags of %s, as you ticked?", pipeline.Plural(len(changes), "file"))
	if n := fix.Overridden(chosen); n > 0 {
		text += fmt.Sprintf("\n\n%s set by two of the fixes you ticked: the later one's value is used.", pipeline.Plural(n, "tag"))
	}
	if backup != "" {
		text += "\n\nEach file is copied to " + backup + " first."
	} else {
		text += "\n\nNo backup copies are made. You can still put the changes back."
	}
	d := dialog.NewConfirm("Make the changes?", text, func(ok bool) {
		if ok {
			r.apply(changes, backup)
		}
	}, r.f.w)
	d.SetConfirmText("Make the changes")
	d.SetDismissText("Not now")
	d.Show()
}

// apply makes the changes on the run screen.
func (r *Review) apply(changes []fix.FileChange, backup string) {
	f, root := r.f, r.lib.Root
	logDir, err := f.logDir()
	if err != nil {
		showError(err, f.w)
		return
	}
	run, content := newRun(f.w, "Fixing "+root, fixNotes, func() {
		f.setReview(nil) // the files have changed: check again for more
		f.w.SetContent(f.Content)
	})
	f.Run = run
	run.saveTo(f.env.PickFolder)
	f.w.SetContent(content)
	fr := pipeline.FixRun{Writer: f.env.FixWriter(r.prober, r.ffmpeg), Probe: r.prober, LogDir: logDir, UndoHint: fixUndoHint}
	run.start(func(ctx context.Context, ui pipeline.UI) error {
		_, err := pipeline.ApplyFixes(ctx, root, changes, backup, fr, ui.Say)
		return err
	})
}

// putBack lists the runs that can be put back, and puts back the one chosen.
func (f *Fix) putBack() {
	dir, err := f.logDir()
	if err != nil {
		showError(err, f.w)
		return
	}
	logs, bad, err := fix.Logs(dir)
	if err != nil {
		showError(err, f.w)
		return
	}
	logs = slices.DeleteFunc(logs, func(l *fix.Log) bool { return len(l.Albums()) == 0 })
	unreadable := ""
	if len(bad) > 0 {
		unreadable = fmt.Sprintf(" The record of %s in %s can't be read, so %s not listed.", pipeline.Plural(len(bad), "run"), dir,
			map[bool]string{true: "it's", false: "they're"}[len(bad) == 1])
	}
	if len(logs) == 0 {
		dialog.ShowInformation("Put back a run", "There's nothing to put back: no fixes have been made, or they've all been put back."+
			unreadable, f.w)
		return
	}
	var names []string
	for _, l := range logs {
		names = append(names, runLabel(l))
	}
	runs := widget.NewRadioGroup(names, nil)
	runs.SetSelected(names[0])
	// Runs pile up: a list that scrolls, in a dialog of its own size.
	d := dialog.NewCustomConfirm("Put back a run", "Put it back", "Not now", container.NewBorder(
		description("Choose the run to put back, newest first. Its files' tags go back to how they were before it."+unreadable),
		nil, nil, nil, container.NewVScroll(runs)),
		func(ok bool) {
			if i := slices.Index(names, runs.Selected); ok && i >= 0 {
				f.undo(logs[i])
			}
		}, f.w)
	d.Resize(fyne.NewSize(600, 420))
	d.Show()
}

// runLabel is a run as listed: when, where, and how much it changed.
func runLabel(l *fix.Log) string {
	files := 0
	for _, lf := range l.Files {
		if lf.Undoable() {
			files++
		}
	}
	root := []rune(l.Root)
	if len(root) > 40 {
		root = append([]rune("…"), root[len(root)-39:]...)
	}
	return fmt.Sprintf("%s, %s: %s in %s", l.Started.Local().Format("2 Jan 2006 15:04:05"), string(root),
		pipeline.Plural(files, "file"), pipeline.Plural(len(l.Albums()), "album"))
}

// undo puts the run l back, on the run screen.
func (f *Fix) undo(l *fix.Log) {
	dir, err := f.logDir()
	if err != nil {
		showError(err, f.w)
		return
	}
	env, ff := f.env, strings.TrimSpace(f.FFmpeg.Text)
	run, content := newRun(f.w, "Putting back the run of "+l.Started.Local().Format("2 Jan 2006 15:04:05"), undoNotes,
		func() { f.w.SetContent(f.Content) })
	f.Run = run
	run.saveTo(env.PickFolder)
	f.w.SetContent(content)
	run.start(func(ctx context.Context, ui pipeline.UI) error {
		tools, prober, err := env.Tools(ctx, ff)
		if err != nil {
			return err
		}
		err = pipeline.UndoFixes(ctx, l, pipeline.FixRun{Writer: env.FixWriter(prober, tools.FFmpeg), Probe: prober, LogDir: dir,
			RetryHint: "choose Put back a run again to try them again"}, ui.Say)
		if err == nil {
			ui.Say("If you added these albums to your player, add them again (with Albums already there set to " +
				"Replace them with the new copy) so it matches. On a B2, B3, B3+ or BB1, delete them on the player too, " +
				"then import them again.\n")
		}
		return err
	})
}

// undoNotes say what stopping a putting back leaves.
var undoNotes = runNotes{
	stopping: "Stopping… (a file being put back is finished or left as it was)",
	stopped:  "Stopped. Put the run back again to put back the rest.",
	closing:  "A file being put back is finished or left as it was, never half-changed.",
	declined: "Nothing was changed.",
	partly:   "Finished, but some files couldn't be put back: see the end of the report.",
}
