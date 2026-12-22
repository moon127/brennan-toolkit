package ui

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/moon127/brennan-toolkit/internal/version"
)

func TestHomeHasTitleAndButtons(t *testing.T) {
	a := test.NewTempApp(t)
	h := NewHome(a)

	if got := h.Window.Title(); got != "Brennan Toolkit" {
		t.Errorf("title = %q", got)
	}
	if h.AddButton.Text != "Add music to my JB7" || h.ShrinkButton.Text != "Shrink music" {
		t.Errorf("buttons = %q, %q", h.AddButton.Text, h.ShrinkButton.Text)
	}
	footer := "Version " + version.String() + "\n" + version.Disclaimer
	for _, want := range []string{AddDescription, ShrinkDescription, footer} {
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

func TestButtonsShowComingSoon(t *testing.T) {
	for name, pick := range map[string]func(*Home) func(){
		"add":    func(h *Home) func() { return h.AddButton.OnTapped },
		"shrink": func(h *Home) func() { return h.ShrinkButton.OnTapped },
	} {
		t.Run(name, func(t *testing.T) {
			a := test.NewTempApp(t)
			h := NewHome(a)
			h.Window.Show()
			if h.Window.Canvas().Overlays().Top() != nil {
				t.Fatal("dialog open before tapping")
			}
			pick(h)()
			if h.Window.Canvas().Overlays().Top() == nil {
				t.Error("expected the coming-soon dialog")
			}
		})
	}
}
