package ui

import (
	"bytes"
	"image/png"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/moon127/brennan-toolkit/internal/version"
)

func TestHomeHasTitleAndButtons(t *testing.T) {
	a := &iconApp{App: test.NewTempApp(t)}
	h := NewHome(a, Env{})

	if got := h.Window.Title(); got != "Brennan Toolkit" {
		t.Errorf("title = %q", got)
	}
	// The app's icon is a square PNG, on the app and so on its windows.
	if a.icon != Icon || !bytes.HasPrefix(Icon.Content(), []byte("\x89PNG")) {
		t.Error("no icon")
	}
	img, err := png.Decode(bytes.NewReader(Icon.Content()))
	if err != nil || img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
		t.Fatalf("icon %v %v", img, err)
	}
	// Its corners are see-through (the tile is rounded); its middle isn't.
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Errorf("icon corner alpha %d", a)
	}
	if _, _, _, a := img.At(128, 8).RGBA(); a != 0xffff {
		t.Errorf("icon edge alpha %d: the tile should fill the square", a)
	}
	if h.AddButton.Text != "Add music to my JB7" || h.ShrinkButton.Text != "Shrink music" || h.FixButton.Text != "Fix my music" {
		t.Errorf("buttons = %q, %q, %q", h.AddButton.Text, h.ShrinkButton.Text, h.FixButton.Text)
	}
	footer := "Version " + version.String() + "\n" + version.Disclaimer
	for _, want := range []string{AddDescription, ShrinkDescription, FixDescription, footer} {
		if !containsLabel(h.Window.Content(), want) {
			t.Errorf("home screen is missing the description %q", want)
		}
	}
}

func containsLabel(o fyne.CanvasObject, text string) bool {
	switch v := o.(type) {
	case *widget.Label:
		return v.Text == text
	case *fyne.Container:
		for _, c := range v.Objects {
			if containsLabel(c, text) {
				return true
			}
		}
	}
	return false
}

// iconApp keeps the icon it's given: Fyne's test app drops it.
type iconApp struct {
	fyne.App
	icon fyne.Resource
}

func (a *iconApp) SetIcon(r fyne.Resource) { a.icon = r }
