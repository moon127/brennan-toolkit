package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/drive"
	"github.com/moon127/brennan-toolkit/internal/pipeline"
	"github.com/moon127/brennan-toolkit/internal/settings"
	"github.com/moon127/brennan-toolkit/internal/transfer"
)

// Choosing a B2-family player: its names and choices, no JB7-only options,
// albums written in its layout, and the choice remembered.
func TestAddForB2(t *testing.T) {
	f := newFakes(t)
	if err := os.RemoveAll(filepath.Join(f.drive, "hardfi")); err != nil {
		t.Fatal(err)
	}
	pipeline.Env.OpenDrive = func(path string, p device.Profile) (*drive.Drive, error) {
		if path != f.drive {
			return nil, fmt.Errorf("can't find %s: %w", path, os.ErrNotExist)
		}
		if p.ID != "b2" {
			return nil, drive.ErrNoMusicDir
		}
		_, err := os.Stat(p.MusicPath(path))
		return &drive.Drive{Root: path, Music: p.MusicPath(path), Format: "msdos", Free: 1 << 30, Profile: p,
			MakeMusic: err != nil}, nil
	}
	h, m := openAdd(t, f)
	s := h.Add
	if s.Go.Text != "Add to my JB7" || s.PlayerNote.Visible() || s.drvCard.Title != "4. Your JB7 drive" ||
		len(s.advanced.Items) != 3 {
		t.Fatalf("JB7: %q %v %q %d", s.Go.Text, s.PlayerNote.Visible(), s.drvCard.Title, len(s.advanced.Items))
	}
	s.As.SetSelected(labelOf(asChoices, transfer.AsMP3))
	s.Player.SetSelected(labelOf(playerChoices, "b2"))
	if s.Go.Text != "Add to my player" || !s.PlayerNote.Visible() || s.drvCard.Title != "4. Your player's drive" ||
		s.PlayerNote.Text != "Tested on a BB1. On a B2, B3 or B3+, add one album first, and check it on the player before adding the rest." {
		t.Errorf("B2: %q %v %q", s.Go.Text, s.PlayerNote.Visible(), s.drvCard.Title)
	}
	if pick(s.choices(), s.As.Selected) != transfer.AsBest || len(s.As.Options) != 2 ||
		!strings.Contains(s.asItem.HintText, "FLAC, M4A and WAV") {
		t.Errorf("tracks become %q of %q: %q", s.As.Selected, s.As.Options, s.asItem.HintText)
	}
	for _, it := range append(s.form.Items, s.advanced.Items...) {
		if it.Text == "Pause between tracks (seconds)" || it.Text == "Album details" || it.Widget == s.Numbered {
			t.Errorf("a JB7 option for a B2: %q", it.Text)
		}
	}
	// The choice is remembered at once, before anything is added.
	if saved, err := f.store.Load(); err != nil || saved.Add.Device != "b2" {
		t.Errorf("not remembered: %+v %v", saved.Add, err)
	}
	// A pause that isn't a number doesn't matter here: it isn't asked.
	s.Pause.SetText("soon")
	test.Tap(s.ChooseSource)
	m.until(t, "the scan", func() bool { return s.albumCount() == 2 })
	test.Tap(s.ChooseDrive)
	m.until(t, "the drive check", func() bool { return s.DriveInfo.Text == "1.1 GB free" })
	test.Tap(s.Go)
	run := s.Run
	if run == nil {
		t.Fatal("not started")
	}
	m.until(t, "the question", run.Yes.Visible)
	test.Tap(run.Yes)
	m.until(t, "the end", run.Close.Visible)
	for _, want := range []string{"not yet on a B2, B3 or B3+", "Browse USB A"} {
		if !strings.Contains(run.Text(), want) {
			t.Errorf("no %q in:\n%s", want, run.Text())
		}
	}
	if _, err := os.Stat(filepath.Join(f.drive, "b2Export", "music", "Moby", "Play", "02 Two.mp3")); err != nil {
		t.Errorf("not written: %v\n%s", err, run.Text())
	}
	saved, err := f.store.Load()
	// Each player keeps its own Tracks become: the JB7's MP3 too.
	if err != nil || saved.Add.Device != "b2" || saved.Add.B2As != "best" || saved.Add.As != "mp3" || *saved.Add.PauseMS != 500 {
		t.Errorf("saved %+v %v", saved.Add, err)
	}
	// Home again: the button names the player; the screen opens for it.
	test.Tap(run.Close)
	test.Tap(button(s.Content, "Back"))
	if h.AddButton.Text != "Add music to my B2, B3, B3+ or BB1" {
		t.Errorf("home: %q", h.AddButton.Text)
	}
	test.Tap(h.AddButton)
	if h.Add.profile().ID != "b2" || h.Add.Go.Text != "Add to my player" {
		t.Errorf("reopened for %q", h.Add.profile().ID)
	}
	// Back to the JB7: its own choice and options again; then the B2's.
	h.Add.As.SetSelected(labelOf(b2AsChoices, transfer.AsMP3))
	h.Add.Player.SetSelected(labelOf(playerChoices, "jb7"))
	if pick(h.Add.choices(), h.Add.As.Selected) != transfer.AsMP3 || len(h.Add.advanced.Items) != 3 {
		t.Errorf("JB7 again: %q", h.Add.As.Selected)
	}
	h.Add.As.SetSelected(labelOf(asChoices, transfer.AsAuto))
	h.Add.Player.SetSelected(labelOf(playerChoices, "b2"))
	if pick(h.Add.choices(), h.Add.As.Selected) != transfer.AsMP3 {
		t.Errorf("B2 again: %q", h.Add.As.Selected)
	}
	h.Add.Player.SetSelected(labelOf(playerChoices, "jb7"))
	if pick(h.Add.choices(), h.Add.As.Selected) != transfer.AsAuto {
		t.Errorf("JB7 a third time: %q", h.Add.As.Selected)
	}
	m.until(t, "the drive check", func() bool { return strings.HasPrefix(h.Add.DriveInfo.Text, "Can't use") })
}

func TestAddLabel(t *testing.T) {
	if got := addLabel(Env{}); got != "Add music to my JB7" {
		t.Error(got)
	}
	st := settings.Store{Dir: t.TempDir()}
	if err := st.Save(settings.Settings{Add: settings.Add{Device: "b2"}}); err != nil {
		t.Fatal(err)
	}
	if got := addLabel(Env{Settings: &st}); got != "Add music to my B2, B3, B3+ or BB1" {
		t.Error(got)
	}
	if err := st.Save(settings.Settings{Add: settings.Add{Device: "b2-share"}}); err != nil {
		t.Fatal(err)
	}
	if got := addLabel(Env{Settings: &st}); got != "Add music to my B2, B3, B3+ or BB1" {
		t.Error(got)
	}
}

// Choosing the player over the network: the drive card asks for its share,
// there's no eject (the USB drive's choice is kept for later), the albums go
// to the share's top, and the run ends by saying to scan.
func TestAddForShare(t *testing.T) {
	f := newFakes(t)
	if err := os.RemoveAll(filepath.Join(f.drive, "hardfi")); err != nil {
		t.Fatal(err)
	}
	pipeline.Env.OpenDrive = func(path string, p device.Profile) (*drive.Drive, error) {
		if path != f.drive || !p.Share {
			return nil, fmt.Errorf("%s: %w", path, drive.ErrNotShare)
		}
		return &drive.Drive{Root: path, Music: path, Format: "smbfs", Free: 1 << 30, Profile: p}, nil
	}
	h, m := openAdd(t, f)
	s := h.Add
	s.Player.SetSelected(labelOf(playerChoices, "b2-share"))
	if s.PlayerNote.Text != "New: not yet tried on a player. Add one album first, and check it on the player before adding the rest." {
		t.Errorf("note %q", s.PlayerNote.Text)
	}
	if s.drvCard.Title != "4. Your player's network share" || s.Eject.Visible() || !s.Eject.Checked || s.Go.Text != "Add to my player" {
		t.Errorf("share: %q eject %v %v, %q", s.drvCard.Title, s.Eject.Visible(), s.Eject.Checked, s.Go.Text)
	}
	test.Tap(s.ChooseSource)
	m.until(t, "the scan", func() bool { return s.albumCount() == 2 })
	test.Tap(s.ChooseDrive)
	m.until(t, "the drive check", func() bool { return s.DriveInfo.Text == "1.1 GB free" })
	test.Tap(s.Go)
	run := s.Run
	if run == nil {
		t.Fatal("not started")
	}
	m.until(t, "the question", run.Yes.Visible)
	test.Tap(run.Yes)
	m.until(t, "the end", run.Close.Visible)
	if !strings.Contains(run.Text(), "Scan Disk, under Settings & Tools > Maintenance") || strings.Contains(run.Text(), "Eject") {
		t.Errorf("end:\n%s", run.Text())
	}
	if _, err := os.Stat(filepath.Join(f.drive, "Moby", "Play", "02 Two.mp3")); err != nil {
		t.Errorf("not on the share: %v\n%s", err, run.Text())
	}
	saved, err := f.store.Load()
	if err != nil || saved.Add.Device != "b2-share" || saved.Add.Eject == nil || !*saved.Add.Eject {
		t.Errorf("saved %+v %v", saved.Add, err)
	}
	if run.notes.stopped != shareNotes.stopped {
		t.Errorf("notes %+v", run.notes)
	}
	test.Tap(run.Close)
	// Back to the USB drive: its card and eject again.
	s.Player.SetSelected(labelOf(playerChoices, "b2"))
	if s.drvCard.Title != "4. Your player's drive" || !s.Eject.Visible() {
		t.Errorf("USB again: %q %v", s.drvCard.Title, s.Eject.Visible())
	}
	m.until(t, "the drive check", func() bool { return strings.HasPrefix(s.DriveInfo.Text, "Can't use") })
}

// A drive check for one player that ends after another was chosen is ignored.
func TestAddStaleDriveCheck(t *testing.T) {
	f := newFakes(t)
	release := make(chan struct{})
	pipeline.Env.OpenDrive = func(path string, p device.Profile) (*drive.Drive, error) {
		if p.ID == "jb7" {
			<-release
			return &drive.Drive{Root: path, Music: p.MusicPath(path), Format: "msdos", Free: 5 << 30, Profile: p}, nil
		}
		return nil, drive.ErrNoMusicDir
	}
	h, m := openAdd(t, f)
	s := h.Add
	test.Tap(s.ChooseDrive) // the JB7's check, held
	m.until(t, "checking", func() bool { return s.DriveInfo.Text == "Checking the drive…" })
	s.Player.SetSelected(labelOf(playerChoices, "b2"))
	const b2 = "Can't use this drive now: choose it again to see why."
	m.until(t, "the B2's check", func() bool { return s.DriveInfo.Text == b2 })
	close(release)
	deadline := time.Now().Add(200 * time.Millisecond)
	m.until(t, "the JB7's check to end", func() bool { return time.Now().After(deadline) })
	if s.DriveInfo.Text != b2 || h.Window.Canvas().Overlays().Top() != nil {
		t.Errorf("the JB7's check was shown: %q", s.DriveInfo.Text)
	}
}

// Choosing a player is remembered at once, but not over a settings file that
// can't be read.
func TestAddPlayerKeepsADamagedFile(t *testing.T) {
	f := newFakes(t)
	path := filepath.Join(f.store.Dir, "settings.json")
	if err := os.MkdirAll(f.store.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	h, _ := openAdd(t, f)
	h.Add.Player.SetSelected(labelOf(playerChoices, "b2"))
	if b, err := os.ReadFile(path); err != nil || string(b) != "{not json" {
		t.Errorf("rewritten: %q %v", b, err)
	}
}

// A drive warning names the chosen player and its guide.
func TestAddB2DriveWarning(t *testing.T) {
	f := newFakes(t)
	pipeline.Env.OpenDrive = func(path string, p device.Profile) (*drive.Drive, error) {
		return &drive.Drive{Root: path, Music: p.MusicPath(path), Format: "msdos", Free: 5 << 30, Profile: p,
			Warnings: []string{"the drive is set up with the GUID (GPT) scheme"}}, nil
	}
	h, m := openAdd(t, f)
	h.Add.Player.SetSelected(labelOf(playerChoices, "b2"))
	test.Tap(h.Add.ChooseDrive)
	m.until(t, "the warning", func() bool { return h.Window.Canvas().Overlays().Top() != nil })
	got := text(h.Window.Canvas().Overlays().Top())
	if !strings.Contains(got, "GPT") || !strings.Contains(got, `If the Brennan B2, B3, B3+ or BB1 doesn't find the albums`) ||
		!strings.Contains(got, `"Put music on your B2, B3, B3+ or BB1"`) {
		t.Errorf("%q", got)
	}
}
