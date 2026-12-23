package ui

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/pipeline"
	"github.com/moon127/brennan-toolkit/internal/settings"
	"github.com/moon127/brennan-toolkit/internal/shrink"
)

// Choices shown in the Shrink screen. The first is the default.
var (
	formatChoices = []choice[encode.Format]{
		{"FLAC: keeps every bit of the sound (recommended)", encode.FLAC},
		{"AAC: smaller, loses a little", encode.AAC},
		{"MP3: smaller, loses a little, plays anywhere", encode.MP3},
	}
	fromChoices = []choice[shrink.From]{
		{"Lossless ones: WAV, AIFF, Apple Lossless… (recommended)", shrink.FromLossless},
		{"AAC ones", shrink.FromAAC},
		{"Both", shrink.FromAll},
	}
	// The names settings keep them by, as brennan shrink's --as and --from.
	formatNames = map[encode.Format]string{encode.FLAC: "flac", encode.AAC: "aac", encode.MP3: "mp3"}
	fromNames   = map[shrink.From]string{shrink.FromLossless: "lossless", shrink.FromAAC: "aac", shrink.FromAll: "all"}
)

// besideOriginals is what Out shows when copies go beside their originals.
const besideOriginals = "Beside the originals"

// Shrink is the "Shrink music" screen: it converts a folder on the computer
// to take less space.
type Shrink struct {
	Folder       *widget.Label
	ChooseFolder *widget.Button
	As           *widget.Select
	From         *widget.Select
	Bitrate      *widget.Select
	Out          *widget.Label
	ChooseOut    *widget.Button
	Beside       *widget.Button // puts the copies back beside the originals
	Delete       *widget.Check  // never remembered: chosen afresh each time
	CopyRest     *widget.Check  // only with the copies in a folder of their own
	Go           *widget.Button
	Run          *Run // the last run started
	Content      fyne.CanvasObject
	FFmpeg       *widget.Entry // under Advanced: shared with the Add screen
	ChooseFFmpeg *widget.Button
	format       encode.Format // the format Quality was last set for
	w            fyne.Window
	env          Env
}

// newShrink builds the Shrink screen; back returns to the home screen.
func newShrink(w fyne.Window, env Env, back func()) *Shrink {
	s := &Shrink{w: w, env: env}
	saved := loadSettings(env, w)
	s.FFmpeg = widget.NewEntry()
	s.FFmpeg.SetPlaceHolder("the one that comes with Brennan Toolkit")
	s.FFmpeg.SetText(saved.FFmpeg)
	s.ChooseFFmpeg = chooseFFmpeg(env, w, s.FFmpeg)

	s.Folder = widget.NewLabel(cmpOr(saved.Shrink.Folder, "No folder chosen"))
	s.Folder.Wrapping = fyne.TextWrapBreak
	s.ChooseFolder = widget.NewButton("Choose…", func() { choose(s.env, w, "Choose the folder to shrink", s.Folder, func() {}) })

	s.As = widget.NewSelect(labels(formatChoices), func(string) { s.shown() })
	s.As.SetSelected(labelOf(formatChoices, formatOf(saved.Shrink.As)))
	s.From = widget.NewSelect(labels(fromChoices), nil)
	s.From.SetSelected(labelOf(fromChoices, fromOf(saved.Shrink.From)))
	var rates []string
	for _, n := range encode.Bitrates {
		rates = append(rates, strconv.Itoa(n)+"k")
	}
	s.Bitrate = widget.NewSelect(rates, nil)
	s.Bitrate.PlaceHolder = "Only for AAC and MP3"
	s.Bitrate.SetSelected(saved.Shrink.Bitrate)

	s.Out = widget.NewLabel(cmpOr(saved.Shrink.Out, besideOriginals))
	s.Out.Wrapping = fyne.TextWrapBreak
	s.ChooseOut = widget.NewButton("Choose…", func() { choose(s.env, w, "Choose a folder for the copies", s.Out, s.shown) })
	s.Beside = widget.NewButton("Put them back", func() { s.Out.SetText(besideOriginals); s.shown() })
	s.Delete = widget.NewCheck("Delete each original once its copy is checked", nil)
	s.CopyRest = widget.NewCheck("Copy the rest as it is (a complete library)", nil)
	s.CopyRest.SetChecked(saved.Shrink.CopyRest)
	s.shown()

	s.Go = widget.NewButton("Shrink", s.start)
	s.Go.Importance = widget.HighImportance

	music := widget.NewCard("1. Your music", "The folder to shrink: one album, an artist, or your whole library",
		row(s.Folder, s.ChooseFolder))
	copiesCard := widget.NewCard("2. Copies", "", widget.NewForm(
		widget.NewFormItem("Tracks become", s.As),
		widget.NewFormItem("Convert", s.From),
		widget.NewFormItem("Quality", s.Bitrate),
	))
	where := widget.NewCard("3. Where", "Not sure? Keep the copies beside the originals, and keep the originals",
		container.NewVBox(widget.NewForm(widget.NewFormItem("Put the copies",
			container.NewBorder(nil, nil, nil, container.NewHBox(s.ChooseOut, s.Beside), s.Out))), s.CopyRest, s.Delete,
			widget.NewAccordion(widget.NewAccordionItem("Advanced", widget.NewForm(widget.NewFormItem("ffmpeg",
				container.NewBorder(nil, nil, nil, s.ChooseFFmpeg, s.FFmpeg)))))))
	s.Content = container.NewBorder(nil, container.NewBorder(nil, nil, widget.NewButton("Back", back), s.Go), nil, nil,
		container.NewVScroll(container.NewVBox(music, copiesCard, where)))
	return s
}

func formatOf(s string) encode.Format {
	for f, name := range formatNames {
		if name == s {
			return f
		}
	}
	return encode.FLAC
}

func fromOf(s string) shrink.From {
	for f, name := range fromNames {
		if name == s {
			return f
		}
	}
	return shrink.FromLossless
}

// shown enables the choices that apply: a quality for AAC and MP3 only, and
// deleting originals only with copies beside them.
func (s *Shrink) shown() {
	if s.Delete == nil {
		return
	}
	format := pick(formatChoices, s.As.Selected)
	switch format {
	case encode.FLAC:
		s.Bitrate.ClearSelected()
		s.Bitrate.Disable()
	default:
		s.Bitrate.Enable()
		// A format's own default replaces none, or the last format's default
		// (AAC's 256k isn't MP3's): a rate chosen by hand is kept.
		if was := s.Bitrate.Selected; was == "" || format != s.format && s.format != encode.FLAC &&
			was == strconv.Itoa(pipeline.ShrinkBitrate(s.format))+"k" {
			s.Bitrate.SetSelected(strconv.Itoa(pipeline.ShrinkBitrate(format)) + "k")
		}
	}
	s.format = format
	if s.Out.Text == besideOriginals {
		s.Beside.Hide()
		s.CopyRest.Hide()
		s.Delete.Enable()
	} else {
		s.Beside.Show()
		s.CopyRest.Show()
		s.Delete.SetChecked(false)
		s.Delete.Disable()
	}
}

// options reads the screen's choices; an error says which one is wrong.
func (s *Shrink) options() (shrink.Options, error) {
	t := encode.Target{Format: pick(formatChoices, s.As.Selected)}
	if t.Format != encode.FLAC {
		t.Bitrate, _ = strconv.Atoi(strings.TrimSuffix(s.Bitrate.Selected, "k"))
	}
	o := shrink.Options{Root: s.Folder.Text, From: pick(fromChoices, s.From.Selected), Target: t, Delete: s.Delete.Checked}
	if s.Out.Text != besideOriginals {
		o.Out = s.Out.Text
		o.CopyRest = s.CopyRest.Checked
	}
	return o, pipeline.CheckShrink(o, terms)
}

// save remembers the screen's choices (except deleting originals) for next time.
func (s *Shrink) save(o shrink.Options) {
	if s.env.Settings == nil {
		return
	}
	saved, _ := s.env.Settings.Load()
	bitrate := s.Bitrate.Selected
	if bitrate == "" {
		bitrate = saved.Shrink.Bitrate // FLAC has none: the AAC or MP3 rate stays for next time
	}
	saved.Shrink = settings.Shrink{Folder: o.Root, As: formatNames[o.Target.Format], From: fromNames[o.From],
		Bitrate: bitrate, Out: o.Out, CopyRest: o.CopyRest}
	saved.FFmpeg = strings.TrimSpace(s.FFmpeg.Text)
	if err := s.env.Settings.Save(saved); err != nil {
		showError(err, s.w)
	}
}

// start checks the choices, then shrinks the folder on the run screen.
func (s *Shrink) start() {
	if !filepath.IsAbs(s.Folder.Text) {
		dialog.ShowInformation("Choose your music", "Choose the folder to shrink first.", s.w)
		return
	}
	if st, err := os.Stat(s.Folder.Text); err != nil || !st.IsDir() {
		dialog.ShowInformation("Choose your music", "Can't open "+s.Folder.Text+": choose the folder to shrink again "+
			"(if it's on a drive, plug the drive in).", s.w)
		return
	}
	o, err := s.options()
	if err != nil {
		showError(err, s.w)
		return
	}
	s.save(o)
	s.Delete.SetChecked(false) // deleting is chosen afresh for each run
	env, ff := s.env, strings.TrimSpace(s.FFmpeg.Text)
	run, content := newRun(s.w, "Shrinking "+o.Root, shrinkNotes, func() { s.w.SetContent(s.Content) })
	s.Run = run
	run.saveTo(s.env.PickFolder)
	s.w.SetContent(content)
	run.start(func(ctx context.Context, ui pipeline.UI) error {
		tools, prober, err := env.Tools(ctx, ff)
		if err != nil {
			return err
		}
		ui.Say("Reading the music in %s…\n", o.Root)
		lib, err := env.Scan(ctx, o.Root, library.Options{Kind: library.KindAuto, Prober: prober,
			Progress: func(p library.Progress) { run.reading(p.Done, p.Total) }})
		run.reading(0, 0) // read: the bar is for converting now
		if err != nil {
			return fmt.Errorf("couldn't read %s: %w", o.Root, err)
		}
		for _, sk := range lib.Skipped {
			ui.Say("Couldn't open %s, so its music is left as it is: %v\n", sk.Path, plainError(sk.Err))
		}
		ui.Say("\n")
		return pipeline.Shrink(ctx, lib.Albums, o, pipeline.ShrinkRun{FFmpeg: tools.FFmpeg, Prober: prober}, ui)
	})
}

// shrinkNotes say what stopping a shrink leaves.
var shrinkNotes = runNotes{
	stopping: "Stopping… (a copy being made is removed; no original goes without its checked copy)",
	stopped:  "Stopped. Shrink the folder again to go on: tracks already converted are skipped.",
	closing:  "A copy being made is removed, and no original goes without its checked copy.",
	declined: "Nothing was changed.",
	partly:   "Finished, but some tracks couldn't be done: see the end of the report.",
}

// plainError is err without the path it names (shown beside it already).
func plainError(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}
