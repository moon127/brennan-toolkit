// Package ui is Brennan Toolkit's Fyne GUI. It talks to the engine only through
// the pipeline and library packages, never to the filesystem or ffmpeg directly.
package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/moon127/brennan-toolkit/internal/version"
)

// AppID identifies the app to the OS (preferences location, notifications).
const AppID = "io.github.moon127.brennantoolkit"

// Descriptions shown under the home screen's buttons, in plain words for beginners.
const (
	AddDescription    = "Copy albums from your computer to a USB drive for your Brennan, converted and in the right order."
	ShrinkDescription = "Make the music on your computer take less space: as FLAC, which sounds exactly the same, or as AAC or MP3."
)

// Home is the first screen: the things a user comes to do.
type Home struct {
	Window       fyne.Window
	AddButton    *widget.Button
	ShrinkButton *widget.Button
	FixButton    *widget.Button
	Add          *Add    // the Add screen, once opened
	Shrink       *Shrink // the Shrink screen, once opened
	Fix          *Fix    // the Fix my music screen, once opened
	content      fyne.CanvasObject
}

// NewHome builds the main window on a, using env for what's outside the app.
func NewHome(a fyne.App, env Env) *Home {
	a.SetIcon(Icon)
	w := a.NewWindow("Brennan Toolkit")
	h := &Home{Window: w}
	home := func() {
		h.AddButton.SetText(addLabel(env)) // the player may have changed
		w.SetContent(h.content)
		w.Resize(fyne.NewSize(460, 400))
	}

	intro := widget.NewLabelWithStyle("What would you like to do?", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})

	h.AddButton = widget.NewButtonWithIcon(addLabel(env), theme.ContentAddIcon(), func() {
		h.Add = newAdd(w, env, home)
		w.SetContent(h.Add.Content)
		w.Resize(fyne.NewSize(1100, 720))
	})
	h.AddButton.Importance = widget.HighImportance
	h.ShrinkButton = widget.NewButtonWithIcon("Shrink music", theme.DownloadIcon(), func() {
		h.Shrink = newShrink(w, env, home)
		w.SetContent(h.Shrink.Content)
		w.Resize(fyne.NewSize(760, 600))
	})

	h.FixButton = widget.NewButtonWithIcon("Fix my music", theme.DocumentCreateIcon(), func() {
		h.Fix = newFix(w, env, home)
		w.SetContent(h.Fix.Content)
		w.Resize(fyne.NewSize(860, 680))
	})

	footer := widget.NewLabelWithStyle("Version "+version.String()+"\n"+version.Disclaimer, fyne.TextAlignCenter, fyne.TextStyle{Italic: true})

	h.content = container.NewPadded(container.NewVBox(
		intro,
		h.AddButton, description(AddDescription),
		h.ShrinkButton, description(ShrinkDescription),
		h.FixButton, description(FixDescription),
		footer,
	))
	w.SetContent(h.content)
	w.Resize(fyne.NewSize(460, 400))
	w.CenterOnScreen()
	return h
}

// addLabel is the Add button's name, for the player last added to.
func addLabel(env Env) string {
	if env.Settings != nil {
		if saved, err := env.Settings.Load(); err == nil && saved.Add.Device != "" && saved.Add.Device != "jb7" {
			return "Add music to my B2, B3, B3+ or BB1"
		}
	}
	return "Add music to my JB7"
}

func description(text string) *widget.Label {
	l := widget.NewLabel(text)
	l.Wrapping = fyne.TextWrapWord
	l.Alignment = fyne.TextAlignCenter
	return l
}
