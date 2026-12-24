package ui

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"github.com/moon127/brennan-toolkit/internal/drive"
)

// TestScreenshots draws the app's screens into docs/images for the user docs,
// when run with BRENNAN_SCREENSHOTS set to that folder (make screenshots).
func TestScreenshots(t *testing.T) {
	dir := os.Getenv("BRENNAN_SCREENSHOTS")
	if dir == "" {
		t.Skip("set BRENNAN_SCREENSHOTS to a folder to make them")
	}
	// The shots show a Mac, which offers no Album details (D55).
	drive.ShortNamesGetLongEntries = false
	t.Cleanup(func() { drive.ShortNamesGetLongEntries = true })
	shot := func(w fyne.Window, name string) {
		t.Helper()
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, w.Canvas().Capture())
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	f := newFakes(t)
	m := fakeMain(t)
	a := test.NewTempApp(t)
	a.Settings().SetTheme(theme.LightTheme()) //nolint:staticcheck // a fixed look for the docs
	h := NewHome(a, f.env)
	h.Window.Show()
	test.Tap(h.AddButton)
	s := h.Add
	test.Tap(s.ChooseSource)
	m.until(t, "the scan", func() bool { return s.albumCount() == 2 })
	s.albums()[1].Small = true // to show a note
	s.Albums.Refresh()
	s.Source.SetText("/Users/sam/Music/iTunes/iTunes Media/Music")
	s.Drive.SetText("/Volumes/JB7STICK")
	s.DriveInfo.SetText("14.2 GB free")
	h.Window.Resize(fyne.NewSize(1100, 720))
	shot(h.Window, "app-add.png")
	s.Player.OnChanged = nil // no drive check: the drive here is made up
	s.Player.SetSelected(labelOf(playerChoices, "b2"))
	s.forPlayer()
	s.Drive.SetText("/Volumes/STICK")
	h.Window.Resize(fyne.NewSize(1100, 800)) // to show the drive's card whole
	shot(h.Window, "app-add-b2.png")
	s.Player.SetSelected(labelOf(playerChoices, "b2-share"))
	s.forPlayer()
	s.Drive.SetText("/Volumes/music")
	s.DriveInfo.SetText("21.4 GB free")
	shot(h.Window, "app-add-b2-share.png")

	test.Tap(button(s.Content, "Back"))
	test.Tap(h.ShrinkButton)
	h.Shrink.Folder.SetText("/Users/sam/Music/VinylStudio")
	h.Window.Resize(fyne.NewSize(760, 600))
	shot(h.Window, "app-shrink.png")

	// Fix my music, with a check made, and its review with a fix ticked.
	ff, _ := fixFakes(t)
	h = NewHome(a, ff.env)
	h.Window.Show()
	test.Tap(h.FixButton)
	x := h.Fix
	x.Folder.SetText("/Users/sam/Music/VinylStudio")
	x.Backup.SetText("/Volumes/Spare/Before fix")
	x.shown()
	h.Window.Resize(fyne.NewSize(860, 680))
	shot(h.Window, "app-fix.png") // as it is before a check: no Review the fixes yet
	x.Folder.SetText(ff.music)
	test.Tap(x.Check)
	m.until(t, "the check", x.Run.Close.Visible)
	test.Tap(x.Run.Close)
	x.Review.Kinds[0].SetChecked(true)
	h.Window.SetContent(x.Review.Content)
	h.Window.Resize(fyne.NewSize(860, 681))
	h.Window.Resize(fyne.NewSize(860, 680))
	shot(h.Window, "app-fix-review.png")
}
