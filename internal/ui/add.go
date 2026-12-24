package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/drive"
	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/pipeline"
	"github.com/moon127/brennan-toolkit/internal/settings"
	"github.com/moon127/brennan-toolkit/internal/transfer"
)

// Choices shown in the Add screen, with what they mean. The first is the default.
var (
	kindChoices = []choice[library.Kind]{
		{"Work it out for me", library.KindAuto},
		{"Apple Music or iTunes", library.KindITunes},
		{"VinylStudio, or a JB7 backup", library.KindVinylStudio},
		{"Any folders (names from the tags)", library.KindFolder},
	}
	asChoices = []choice[transfer.As]{
		{"MP3 where needed (recommended)", transfer.AsAuto},
		{"Best sound: lossless as WAV", transfer.AsBest},
		{"Smallest: everything MP3", transfer.AsMP3},
	}
	// b2AsChoices are a B2-family player's: it plays FLAC, so Best sound,
	// keeping lossless music lossless, is the default.
	b2AsChoices = []choice[transfer.As]{
		{"Best sound: keep lossless as it is (recommended)", transfer.AsBest},
		{"Smallest: everything MP3", transfer.AsMP3},
	}
	playerChoices = []choice[string]{
		{"Brennan JB7", "jb7"},
		{"Brennan B2, B3, B3+ or BB1: USB drive (tested on the BB1)", "b2"},
		{"Brennan B2, B3, B3+ or BB1: over the network (new, not yet tested)", "b2-share"},
	}
	idChoices = []choice[pipeline.IDFiles]{
		{"From the music's tags (recommended)", pipeline.IDFromTags},
		{"Look them up on MusicBrainz", pipeline.IDFromMusicBrainz},
		{"None", pipeline.IDNone},
	}
	existingChoices = []choice[drive.Existing]{
		{"Leave them as they are (recommended)", drive.Skip},
		{"Replace them with the new copy", drive.Replace},
	}
)

type choice[T comparable] struct {
	label string
	value T
}

func labels[T comparable](cs []choice[T]) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.label
	}
	return out
}

// pick is the choice labelled s; the first if none is.
func pick[T comparable](cs []choice[T], s string) T {
	for _, c := range cs {
		if c.label == s {
			return c.value
		}
	}
	return cs[0].value
}

// labelOf is v's label; the first if none.
func labelOf[T comparable](cs []choice[T], v T) string {
	for _, c := range cs {
		if c.value == v {
			return c.label
		}
	}
	return cs[0].label
}

// defaultPause is the pause between tracks when none is chosen (as brennan add).
const defaultPause = 500 * time.Millisecond

// Add is the "Add music to my JB7" screen (or a B2-family player's).
type Add struct {
	asItem     *widget.FormItem // Tracks become, whose hint follows the choice
	form       *widget.Form     // the options, refreshed when that hint changes
	advanced   *widget.Form     // the Advanced options
	drvCard    *widget.Card     // the drive's card, named for the player
	remembered settings.Add     // what was remembered, with each player's Tracks become as last shown
	shown      string           // the player the screen is set up for
	paths      map[bool]string  // the USB drive (false) and network share (true) chosen, kept apart
	ffmpegRow  fyne.CanvasObject

	Player     *widget.Select // which Brennan the drive is for
	PlayerNote *widget.Label  // said when its rules haven't been tried on every player it names

	Source, Drive   *widget.Label
	DriveInfo       *widget.Label // its free space, once checked
	ChooseSource    *widget.Button
	ChooseDrive     *widget.Button
	Kind            *widget.Select
	Look            *widget.Button // scans the source
	Albums          *widget.List
	Picked          map[*library.Album]bool
	Count           *widget.Label
	All, None       *widget.Button
	As, Bitrate     *widget.Select
	IDFiles         *widget.Select
	Existing        *widget.Select
	Suffix          *widget.Entry
	Numbered, Eject *widget.Check
	Pause           *widget.Entry // seconds
	FFmpeg          *widget.Entry
	ChooseFFmpeg    *widget.Button
	Go              *widget.Button
	Progress        *widget.ProgressBar
	Run             *Run // the last run started
	Content         fyne.CanvasObject
	library         *library.Library
	prober          library.Prober
	tools           string // ffmpeg's path
	scannedFF       string // the ffmpeg setting the scan used
	scanning        context.CancelFunc
	w               fyne.Window
	env             Env
	back            func()
}

// newAdd builds the Add screen; back returns to the home screen.
func newAdd(w fyne.Window, env Env, back func()) *Add {
	s := &Add{w: w, env: env, back: back, Picked: map[*library.Album]bool{}}
	saved := loadSettings(env, w)
	s.remembered = saved.Add

	s.Source = widget.NewLabel(cmpOr(saved.Add.Library, "No folder chosen"))
	s.Source.Wrapping = fyne.TextWrapBreak
	s.ChooseSource = widget.NewButton("Choose…", func() { s.choose("Choose your music folder", s.Source, s.scan) })
	s.Kind = widget.NewSelect(labels(kindChoices), nil)
	s.Kind.SetSelected(labelOf(kindChoices, library.Kind(saved.Add.Kind)))
	s.Look = widget.NewButton("Look at the music", s.scan)
	s.Progress = widget.NewProgressBar()
	s.Progress.Hide()

	s.Count = widget.NewLabel("")
	s.Albums = widget.NewList(func() int { return s.albumCount() },
		func() fyne.CanvasObject { return widget.NewCheck("", nil) },
		func(i widget.ListItemID, o fyne.CanvasObject) { s.showAlbum(i, o.(*widget.Check)) })
	s.All = widget.NewButton("Select all", func() { s.selectAll(true) })
	s.None = widget.NewButton("Select none", func() { s.selectAll(false) })

	// Every choice may make MP3s, so the quality always applies. The hint under
	// the choice says what it costs, which its short label can't.
	s.asItem = widget.NewFormItem("Tracks become", nil)
	s.As = widget.NewSelect(nil, func(string) { s.asHint() })
	s.asItem.Widget = s.As
	var rates []string
	for _, n := range encode.Bitrates {
		rates = append(rates, strconv.Itoa(n)+"k")
	}
	s.Bitrate = widget.NewSelect(rates, nil)
	s.Bitrate.SetSelected(cmpOr(saved.Add.Bitrate, "320k"))
	s.IDFiles = widget.NewSelect(labels(idChoices), nil)
	s.IDFiles.SetSelected(labelOf(idChoices, pipeline.IDFiles(saved.Add.IDFiles)))
	s.Existing = widget.NewSelect(labels(existingChoices), nil)
	s.Existing.SetSelected(labelOf(existingChoices, existingOf(saved.Add.Existing)))
	s.Suffix = widget.NewEntry()
	s.Suffix.SetPlaceHolder("such as DL, to mark downloads")
	s.Suffix.SetText(saved.Add.Suffix)
	s.Eject = widget.NewCheck("Eject the drive when done", nil)
	s.Eject.SetChecked(saved.Add.Eject == nil || *saved.Add.Eject)
	s.Numbered = widget.NewCheck("Start track names with their number (\"01 Hunter.mp3\")", nil)
	s.Numbered.SetChecked(saved.Add.Numbered != nil && *saved.Add.Numbered)
	s.Pause = widget.NewEntry()
	s.Pause.SetText(seconds(defaultPause))
	if saved.Add.PauseMS != nil {
		s.Pause.SetText(seconds(time.Duration(*saved.Add.PauseMS) * time.Millisecond))
	}
	s.FFmpeg = widget.NewEntry()
	s.FFmpeg.SetPlaceHolder("the one that comes with Brennan Toolkit")
	s.FFmpeg.SetText(saved.FFmpeg)
	s.ChooseFFmpeg = chooseFFmpeg(env, w, s.FFmpeg)

	s.paths = map[bool]string{false: saved.Add.Drive, true: saved.Add.Share}
	if !saved.Add.Apart && saved.Add.Device == device.B2Share().ID { // remembered before the two were kept apart
		s.paths = map[bool]string{true: saved.Add.Drive}
	}
	s.Drive = widget.NewLabel("")
	s.Drive.Wrapping = fyne.TextWrapBreak
	s.DriveInfo = widget.NewLabel("")
	s.ChooseDrive = widget.NewButton("Choose…", func() {
		what := "USB drive"
		if s.profile().Share {
			what = "network share"
		}
		s.choose("Choose your "+s.shortName()+"'s "+what, s.Drive, func() {
			s.savePlayer()
			s.checkDrive(false)
		})
	})
	s.Go = widget.NewButton("", s.start)
	s.Go.Importance = widget.HighImportance
	s.PlayerNote = widget.NewLabel("")
	s.PlayerNote.Wrapping = fyne.TextWrapWord
	s.Player = widget.NewSelect(labels(playerChoices), nil)
	s.Player.SetSelected(labelOf(playerChoices, saved.Add.Device))

	music := widget.NewCard("1. Your music", "The folder your albums are in",
		container.NewVBox(row(s.Source, s.ChooseSource), widget.NewForm(widget.NewFormItem("Its folders are", s.Kind)), s.Look, s.Progress))
	albums := widget.NewCard("2. Albums", "Tick the albums to add",
		container.NewBorder(container.NewVBox(container.NewHBox(s.All, s.None), s.Count), nil, nil, nil, s.Albums))
	s.advanced = widget.NewForm()
	advanced := widget.NewAccordion(widget.NewAccordionItem("Advanced", s.advanced))
	s.form = widget.NewForm()
	options := widget.NewCard("3. Options", "", container.NewVBox(s.form, advanced))
	s.drvCard = widget.NewCard("", "", container.NewVBox(row(s.Drive, s.ChooseDrive), s.DriveInfo))
	player := container.NewVBox(widget.NewForm(widget.NewFormItem("Your player", s.Player)), s.PlayerNote)
	s.ffmpegRow = container.NewBorder(nil, nil, nil, s.ChooseFFmpeg, s.FFmpeg)
	s.forPlayer()
	s.Player.OnChanged = func(string) {
		s.forPlayer()
		s.savePlayer()
		if filepath.IsAbs(s.Drive.Text) {
			s.checkDrive(true) // is it still usable, for this player?
		}
	}
	left := container.NewVScroll(container.NewVBox(player, music, options, s.drvCard))
	backButton := widget.NewButton("Back", func() {
		if s.scanning != nil {
			s.scanning() // no need to finish reading the music
		}
		back()
	})
	split := container.NewHSplit(left, albums)
	split.Offset = 0.6
	s.Content = container.NewBorder(nil, container.NewBorder(nil, nil, backButton, container.NewHBox(s.Eject, s.Go)),
		nil, nil, split)
	s.showCount()
	// A remembered drive is checked again, quietly: its free space, and that
	// it's still a JB7's (another stick may have its name now).
	if filepath.IsAbs(s.Drive.Text) {
		s.checkDrive(true)
	}
	// A remembered folder is read again at once, as if just chosen.
	if dir := s.Source.Text; strings.ContainsAny(dir, `/\`) {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			s.scan()
		}
	}
	return s
}

func row(l *widget.Label, b *widget.Button) fyne.CanvasObject {
	return container.NewBorder(nil, nil, nil, b, l)
}

func cmpOr(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func seconds(d time.Duration) string {
	return strconv.FormatFloat(d.Seconds(), 'f', -1, 64)
}

func existingOf(s string) drive.Existing {
	if s == "replace" {
		return drive.Replace
	}
	return drive.Skip
}

// loadSettings is what was remembered; a damaged file is said, and the
// defaults used.
func loadSettings(env Env, w fyne.Window) settings.Settings {
	if env.Settings == nil {
		return settings.Settings{}
	}
	saved, err := env.Settings.Load()
	if err != nil {
		onMain(func() { showError(err, w) })
	}
	return saved
}

func (s *Add) choose(title string, label *widget.Label, then func()) {
	choose(s.env, s.w, title, label, then)
}

// choose asks for a folder into label, then calls then.
func choose(env Env, w fyne.Window, title string, label *widget.Label, then func()) {
	start := label.Text
	if !strings.ContainsAny(start, `/\`) {
		start = ""
	}
	go func() {
		path, err := env.PickFolder(title, start)
		onMain(func() {
			switch {
			case err != nil:
				showError(err, w)
			case path != "":
				label.SetText(path)
				then()
			}
		})
	}()
}

// asHints say what each choice of what tracks become means and costs.
var asHints = map[transfer.As]string{
	transfer.AsAuto: "Anything the JB7 can't play becomes MP3: quickest for the JB7 to copy in.",
	transfer.AsBest: "Lossless music, such as FLAC, at full CD quality: 4× the space, slower to copy in.",
	transfer.AsMP3:  "CD-quality WAVs become MP3 too: the least space.",
}

// b2AsHints are a B2-family player's.
var b2AsHints = map[transfer.As]string{
	transfer.AsBest: "Lossless stays lossless: FLAC, M4A and WAV as they are, other lossless as FLAC.",
	transfer.AsMP3:  "Everything that isn't MP3 becomes MP3: the least space, for a small drive.",
}

// profile is the player chosen.
func (s *Add) profile() device.Profile {
	if p, ok := device.ByID(pick(playerChoices, s.Player.Selected)); ok {
		return p
	}
	return device.JB7()
}

// shortName is the player as the screen's buttons name it.
func (s *Add) shortName() string {
	if s.profile().ID == "jb7" {
		return "JB7"
	}
	return "player"
}

// choices are the Tracks become choices for the player chosen.
func (s *Add) choices() []choice[transfer.As] {
	if s.profile().Lossless == string(encode.FLAC) {
		return b2AsChoices
	}
	return asChoices
}

// savePlayer remembers the player, drive and share at once, as they're
// chosen, unless the settings file can't be read (that's said as the screen
// opens).
func (s *Add) savePlayer() {
	if s.env.Settings == nil {
		return
	}
	if _, err := s.env.Settings.Load(); err != nil {
		return
	}
	s.keepPath(s.profile().Share)
	id, usb, share := s.profile().ID, s.paths[false], s.paths[true]
	saveSettings(s.env, s.w, func(saved *settings.Settings) {
		saved.Add.Device, saved.Add.Drive, saved.Add.Share, saved.Add.Apart = id, usb, share, true
	})
}

// keepPath keeps the path shown as the USB drive's or the network share's
// (share), when one has been chosen.
func (s *Add) keepPath(share bool) {
	if filepath.IsAbs(s.Drive.Text) {
		s.paths[share] = s.Drive.Text
	}
}

// forPlayer sets the screen up for the player chosen: its names, its choices
// for Tracks become (its own, as remembered or last shown, else its default),
// and only the options it has (the JB7's pause and album details).
func (s *Add) forPlayer() {
	p := s.profile()
	s.keepAs()
	if was, ok := device.ByID(s.shown); !ok || was.Share != p.Share { // first shown, or USB drive ↔ network share
		if ok {
			s.keepPath(was.Share)
		}
		s.Drive.SetText(cmpOr(s.paths[p.Share], map[bool]string{false: "No drive chosen", true: "No network share chosen"}[p.Share]))
		s.DriveInfo.SetText("") // the other's; checked again for this one, if chosen
	}
	s.shown = p.ID
	cs := s.choices()
	// Each player's own choice, as remembered (or as chosen on this screen
	// before switching away); its default when there's none.
	as := transfer.As(s.remembered.As)
	if p.ID != "jb7" {
		as = transfer.As(s.remembered.B2As)
	}
	if as == transfer.AsWAV { // the app's old "All CD-quality WAV": the nearest is Best sound
		as = transfer.AsBest
	}
	s.As.Options = labels(cs)
	s.As.SetSelected(labelOf(cs, as))
	s.form.Items = []*widget.FormItem{s.asItem, widget.NewFormItem("MP3 quality", s.Bitrate)}
	// Album details are the JB7's id files, which it can't read when written
	// from macOS or Windows (D55): no choice to offer there.
	if pipeline.IDFilesReadable(&drive.Drive{Profile: p, ShortNamesLong: drive.ShortNamesGetLongEntries}) {
		s.form.Items = append(s.form.Items, widget.NewFormItem("Album details", s.IDFiles))
	}
	s.form.Items = append(s.form.Items, widget.NewFormItem("Albums already there", s.Existing),
		widget.NewFormItem("Folder name ending", s.Suffix))
	s.advanced.Items = nil
	if p.Paced {
		s.advanced.Items = append(s.advanced.Items, widget.NewFormItem("Pause between tracks (seconds)", s.Pause))
	}
	if !p.Numbered {
		s.advanced.Items = append(s.advanced.Items, widget.NewFormItem("", s.Numbered))
	}
	s.advanced.Items = append(s.advanced.Items, widget.NewFormItem("ffmpeg", s.ffmpegRow))
	s.advanced.Refresh()
	switch {
	case p.Untried != "" && p.Tested == "":
		s.PlayerNote.SetText("New: not yet tried on a player. Add one album first, and check it on the player before adding the rest.")
		s.PlayerNote.Show()
	case p.Untried != "":
		s.PlayerNote.SetText("Tested on a " + p.Tested + ". On a " + p.Untried + ", add one album first, " +
			"and check it on the player before adding the rest.")
		s.PlayerNote.Show()
	default:
		s.PlayerNote.Hide()
	}
	switch {
	case p.ID == "jb7":
		s.drvCard.SetTitle("4. Your JB7 drive")
		s.drvCard.SetSubTitle("The USB drive the JB7 made a music folder on")
	case p.Share:
		s.drvCard.SetTitle("4. Your player's network share")
		s.drvCard.SetSubTitle("Its music share: turn on the player's NAS mode, connect to it in Finder or File Explorer, then choose it here")
	default:
		s.drvCard.SetTitle("4. Your player's drive")
		s.drvCard.SetSubTitle("A FAT32 USB drive for the player to import from")
	}
	if p.Share { // a share isn't ejected: the player reads it once it scans
		s.Eject.Hide()
	} else {
		s.Eject.Show()
	}
	s.Go.SetText("Add to my " + s.shortName())
	s.asHint()
	if s.Content != nil { // laid out again: the note, the options and the button have changed
		s.Content.Refresh()
	}
}

// keepAs remembers the Tracks become shown for the player the screen was set
// up for, so switching back shows it again, and saving keeps it.
func (s *Add) keepAs() {
	if s.shown == "" || s.As.Selected == "" {
		return
	}
	cs := asChoices
	if s.shown != "jb7" {
		cs = b2AsChoices
	}
	as := asName(pick(cs, s.As.Selected))
	if s.shown == "jb7" {
		s.remembered.As = as
	} else {
		s.remembered.B2As = as
	}
}

// asName is the settings' name for a Tracks become choice.
func asName(as transfer.As) string {
	return map[transfer.As]string{transfer.AsAuto: "auto", transfer.AsBest: "best", transfer.AsMP3: "mp3", transfer.AsWAV: "wav"}[as]
}

// asHint shows the hint for the chosen Tracks become.
func (s *Add) asHint() {
	if s.asItem == nil || s.Player == nil {
		return
	}
	hints := asHints
	if s.profile().Lossless == string(encode.FLAC) {
		hints = b2AsHints
	}
	s.asItem.HintText = hints[pick(s.choices(), s.As.Selected)]
	if s.form != nil {
		s.form.Refresh()
	}
}

func (s *Add) albums() []*library.Album {
	if s.library == nil {
		return nil
	}
	return s.library.Albums
}

func (s *Add) albumCount() int { return len(s.albums()) }

// unaddable: every track is copy-protected, so nothing of it can be added.
// (An album with only some protected tracks is added without them.)
func unaddable(a *library.Album) bool {
	for _, t := range a.Tracks {
		if !t.Protected {
			return false
		}
	}
	return len(a.Tracks) > 0
}

// AlbumLabel is how an album shows in the list, with what's worth knowing.
func AlbumLabel(a *library.Album) string {
	text := a.Artist + " — " + a.Title
	if a.Disc > 0 {
		text += fmt.Sprintf(" (disc %d)", a.Disc)
	}
	var notes []string
	switch n := protected(a); {
	case unaddable(a):
		notes = append(notes, "copy-protected: can't be added")
	case n > 0:
		notes = append(notes, pipeline.Plural(n, "copy-protected track")+" left out")
	}
	if a.OrderUnknown() {
		notes = append(notes, "track order unknown")
	}
	if a.Small {
		notes = append(notes, pipeline.Plural(len(a.Tracks), "track"))
	}
	if len(notes) > 0 {
		text += "  (" + strings.Join(notes, "; ") + ")"
	}
	return text
}

func (s *Add) showAlbum(i int, c *widget.Check) {
	albums := s.albums()
	if i >= len(albums) {
		return
	}
	a := albums[i]
	c.OnChanged = nil
	c.Text = AlbumLabel(a)
	c.SetChecked(s.Picked[a])
	if unaddable(a) {
		c.Disable()
	} else {
		c.Enable()
	}
	c.OnChanged = func(on bool) {
		s.Picked[a] = on
		s.showCount()
	}
	c.Refresh()
}

func (s *Add) selectAll(on bool) {
	for _, a := range s.albums() {
		s.Picked[a] = on && !unaddable(a)
	}
	s.Albums.Refresh()
	s.showCount()
}

// Chosen are the ticked albums, in the library's order.
func (s *Add) Chosen() []*library.Album {
	var out []*library.Album
	for _, a := range s.albums() {
		if s.Picked[a] {
			out = append(out, a)
		}
	}
	return out
}

func (s *Add) showCount() {
	switch {
	case s.scanning != nil:
		s.Count.SetText("Reading your music…")
		return
	case s.library == nil && strings.ContainsAny(s.Source.Text, `/\`):
		s.Count.SetText("Click \"Look at the music\" to list its albums.")
		return
	case s.library == nil:
		s.Count.SetText("Choose your music folder first.")
		return
	}
	s.Count.SetText(fmt.Sprintf("%s of %d chosen", pipeline.Plural(len(s.Chosen()), "album"), s.albumCount()))
}

// scan reads the music folder, showing progress, then lists its albums.
func (s *Add) scan() {
	dir := s.Source.Text
	if !strings.ContainsAny(dir, `/\`) {
		dialog.ShowInformation("Choose your music", "Choose the folder your albums are in first.", s.w)
		return
	}
	if s.scanning != nil {
		s.scanning()
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.scanning = cancel
	kind := pick(kindChoices, s.Kind.Selected)
	ff := strings.TrimSpace(s.FFmpeg.Text)
	// The old list goes: it's another folder's, or about to be read again.
	s.library = nil
	s.Picked = map[*library.Album]bool{}
	s.Albums.Refresh()
	s.Look.Disable()
	s.Go.Disable()
	s.Progress.SetValue(0)
	s.Progress.Show()
	s.showCount()
	go func() {
		tools, prober, err := s.env.Tools(ctx, ff)
		var lib *library.Library
		if err == nil {
			var bar latest
			lib, err = s.env.Scan(ctx, dir, library.Options{Kind: kind, Prober: prober, Progress: func(p library.Progress) {
				if p.Total > 0 {
					bar.do(func() {
						if ctx.Err() == nil {
							s.Progress.SetValue(float64(p.Done) / float64(p.Total))
						}
					})
				}
			}})
			if err != nil {
				err = fmt.Errorf("couldn't read %s: %w", dir, err)
			}
		}
		onMain(func() {
			if ctx.Err() != nil {
				return // stopped: a newer scan, or Back, has the screen
			}
			s.scanning = nil
			s.Look.Enable()
			s.Go.Enable()
			s.Progress.Hide()
			defer s.showCount()
			if err != nil {
				showError(err, s.w)
				return
			}
			s.library, s.prober, s.tools, s.scannedFF = lib, prober, tools.FFmpeg, ff
			s.selectAll(true)
			switch {
			case len(lib.Albums) == 0:
				dialog.ShowInformation("No albums", "No albums were found in "+dir+".", s.w)
			case len(lib.Skipped) > 0:
				dialog.ShowInformation("Some folders couldn't be read", skippedText(lib.Skipped), s.w)
			}
		})
	}()
}

// skippedText lists folders a scan couldn't open: their albums aren't listed.
func skippedText(skipped []library.Skipped) string {
	var b strings.Builder
	b.WriteString("These couldn't be opened, so any albums in them aren't listed:\n")
	for i, sk := range skipped {
		if i == maxListed {
			fmt.Fprintf(&b, "and %d more\n", len(skipped)-maxListed)
			break
		}
		fmt.Fprintf(&b, "%s\n", sk.Path)
	}
	b.WriteString("On a Mac, the app may need permission to read them (System Settings > Privacy & Security).")
	return b.String()
}

// maxListed is how many skipped folders are listed.
const maxListed = 5

// checkDrive opens the chosen drive to say now, not after a long wait, if
// it can't be used.
//
// quiet, for a remembered drive checked as the screen opens, puts what's
// wrong beside the drive rather than in a dialogue the user didn't ask for.
func (s *Add) checkDrive(quiet bool) {
	path, p := s.Drive.Text, s.profile() // read here, on the app's goroutine
	s.DriveInfo.SetText("Checking the drive…")
	go func() { // a drive can be slow to answer: not on the app's goroutine
		var statErr error
		if quiet {
			_, statErr = os.Stat(path) // not plugged in: nothing to say why
		}
		var sess *pipeline.Session
		err := statErr
		if err == nil {
			sess, err = pipeline.Open(path, p, false, nil)
		}
		onMain(func() {
			if sess != nil {
				defer sess.Close()
			}
			if s.Drive.Text != path || s.profile().ID != p.ID || s.w.Content() != s.Content {
				return // another drive or player was chosen meanwhile, or the screen left
			}
			switch {
			case quiet && statErr != nil && p.Share:
				s.DriveInfo.SetText("Not connected: turn on the player's NAS mode and connect to its music share, or choose it again.")
				return
			case quiet && statErr != nil:
				s.DriveInfo.SetText("Not plugged in: plug it in, or choose the drive again.")
				return
			case quiet && err != nil:
				s.DriveInfo.SetText("Can't use this drive now: choose it again to see why.")
				return
			case err != nil:
				s.DriveInfo.SetText("")
				showError(err, s.w)
				return
			}
			s.DriveInfo.SetText(pipeline.Size(int64(sess.Drive.Free)) + " free") //nolint:gosec // free space fits
			if w, dp := sess.Drive.Warnings, sess.Drive.Profile; len(w) > 0 && quiet {
				s.DriveInfo.SetText(s.DriveInfo.Text + ", with a warning: choose it again to see it.")
			} else if len(w) > 0 {
				dialog.ShowInformation("About this drive", "Warning: "+strings.Join(w, ".\nWarning: ")+
					fmt.Sprintf(".\nIf the %s doesn't find the albums, see \"If something goes wrong\" in the guide \"%s\".",
						dp.Name, dp.Guide), s.w)
			}
		})
	}()
}

// options reads the screen's choices; an error says which one is wrong.
func (s *Add) options() (pipeline.AddOptions, string, error) {
	var o pipeline.AddOptions
	p := s.profile()
	suffix, err := pipeline.FolderSuffix(p, s.Suffix.Text)
	if err != nil {
		return o, "", fmt.Errorf("the folder name ending %q %w", s.Suffix.Text, err)
	}
	secs, err := strconv.ParseFloat(strings.TrimSpace(strings.ReplaceAll(s.Pause.Text, ",", ".")), 64)
	if !p.Paced && (err != nil || !(secs >= 0 && secs <= settings.MaxPause.Seconds())) {
		secs, err = defaultPause.Seconds(), nil // not asked for this player: the JB7's is kept, if it's good
	}
	if err != nil || !(secs >= 0 && secs <= settings.MaxPause.Seconds()) { // NaN too
		return o, "", fmt.Errorf("the pause between tracks %q: give a number of seconds from 0 to %g, such as 0.5",
			s.Pause.Text, settings.MaxPause.Seconds())
	}
	bitrate, _ := strconv.Atoi(strings.TrimSuffix(s.Bitrate.Selected, "k"))
	o = pipeline.AddOptions{
		Plan: transfer.Options{Numbered: s.Numbered.Checked, As: pick(s.choices(), s.As.Selected), Bitrate: bitrate,
			Suffix: suffix},
		Existing: pick(existingChoices, s.Existing.Selected),
		Pause:    time.Duration(secs * float64(time.Second)),
		IDFiles:  pick(idChoices, s.IDFiles.Selected), // a player with no id files has none written
		Eject:    s.Eject.Checked && !s.profile().Share,
		FFmpeg:   s.tools,
		Prober:   s.prober,
	}
	if o.IDFiles == pipeline.IDFromMusicBrainz {
		o.MusicBrainz = s.env.MusicBrainz()
	}
	return o, suffix, nil
}

// save remembers the screen's choices for next time.
func (s *Add) save(o pipeline.AddOptions) {
	saveSettings(s.env, s.w, func(saved *settings.Settings) {
		s.saved(saved, o)
	})
}

// saved puts the screen's choices (except deleting originals) into saved.
func (s *Add) saved(saved *settings.Settings, o pipeline.AddOptions) {
	pause := int(o.Pause / time.Millisecond)
	numbered, eject := o.Plan.Numbered, s.Eject.Checked // kept for the USB drive while writing to a share
	s.keepAs()
	s.keepPath(s.profile().Share)
	saved.Add = settings.Add{
		Device:  s.profile().ID,
		B2As:    s.remembered.B2As,
		Library: s.Source.Text, Drive: s.paths[false], Share: s.paths[true], Apart: true, Kind: string(pick(kindChoices, s.Kind.Selected)),
		As:      s.remembered.As,
		Bitrate: s.Bitrate.Selected, IDFiles: string(o.IDFiles),
		Existing: map[drive.Existing]string{drive.Skip: "skip", drive.Replace: "replace"}[o.Existing],
		Suffix:   strings.TrimSpace(s.Suffix.Text), Numbered: &numbered, Eject: &eject, PauseMS: &pause,
	}
	saved.FFmpeg = strings.TrimSpace(s.FFmpeg.Text)
}

// saveSettings changes the remembered settings with change, and saves them.
// A settings file that couldn't be read (rather than a damaged one) is left
// as it is, so what's in it, such as a Discogs token, isn't lost.
func saveSettings(env Env, w fyne.Window, change func(*settings.Settings)) {
	if env.Settings == nil {
		return
	}
	saved, err := env.Settings.Load()
	if err != nil && !errors.Is(err, settings.ErrDamaged) {
		showError(fmt.Errorf("%w, so your choices weren't saved", err), w)
		return
	}
	change(&saved)
	if err := env.Settings.Save(saved); err != nil {
		showError(err, w)
	}
}

// start checks the choices, then adds the albums on the run screen.
func (s *Add) start() {
	albums := s.Chosen()
	switch {
	case s.library == nil && strings.ContainsAny(s.Source.Text, `/\`):
		dialog.ShowInformation("Look at the music", "Click \"Look at the music\" first, so its albums are listed.", s.w)
		return
	case s.library == nil:
		dialog.ShowInformation("Choose your music", "Choose your music folder first.", s.w)
		return
	case len(albums) == 0:
		dialog.ShowInformation("Choose albums", "Tick the albums to add.", s.w)
		return
	case !strings.ContainsAny(s.Drive.Text, `/\`):
		if s.profile().Share {
			dialog.ShowInformation("Choose your player's network share", "Connect to the player's music share, then choose it.", s.w)
		} else {
			dialog.ShowInformation("Choose your "+s.shortName()+"'s drive", "Choose the USB drive to add the albums to.", s.w)
		}
		return
	}
	o, _, err := s.options()
	if err != nil {
		showError(err, s.w)
		return
	}
	s.save(o)
	path, root, p := s.Drive.Text, s.library.Root, s.profile()
	ff, findTools := strings.TrimSpace(s.FFmpeg.Text), s.env.Tools
	newFF := ff != s.scannedFF // chosen since the music was read
	notes := addNotes
	if s.profile().Share {
		notes = shareNotes
	}
	run, content := newRun(s.w, "Adding albums to "+path, notes, func() { s.w.SetContent(s.Content) })
	s.Run = run
	run.saveTo(s.env.PickFolder)
	s.w.SetContent(content)
	run.start(func(ctx context.Context, ui pipeline.UI) error {
		if newFF {
			tools, prober, err := findTools(ctx, ff)
			if err != nil {
				return err
			}
			o.FFmpeg, o.Prober = tools.FFmpeg, prober
		}
		sess, err := pipeline.Open(path, p, true, ui.Say)
		if err != nil {
			return err
		}
		defer sess.Close()
		if sess.Holds(root) {
			return fmt.Errorf("%s is on the drive you're adding to, or holds its albums: add from your music library instead", root)
		}
		err = sess.Add(ctx, albums, o, ui)
		if errors.Is(err, pipeline.ErrNotEnoughSpace) {
			return fmt.Errorf("%w. Untick some albums so the rest fit, and add the others another time, or use a bigger "+
				"drive. Any albums already added stay, and are skipped next time while \"Albums already there\" is "+
				"\"Leave them as they are\"", err)
		}
		return err
	})
}

// protected counts a's copy-protected tracks.
func protected(a *library.Album) int {
	n := 0
	for _, t := range a.Tracks {
		if t.Protected {
			n++
		}
	}
	return n
}

// chooseFFmpeg is a button that puts a folder holding ffmpeg and ffprobe into
// entry.
func chooseFFmpeg(env Env, w fyne.Window, entry *widget.Entry) *widget.Button {
	return widget.NewButton("Choose…", func() {
		start := strings.TrimSpace(entry.Text) // read here, on the app's goroutine
		if !strings.ContainsAny(start, `/\`) {
			start = ""
		}
		go func() {
			path, err := env.PickFolder("Choose the folder ffmpeg and ffprobe are in", start)
			onMain(func() {
				switch {
				case err != nil:
					showError(err, w)
				case path != "":
					entry.SetText(path)
				}
			})
		}()
	})
}

// showError shows err in a dialogue, its lines (broken for a terminal) joined.
func showError(err error, w fyne.Window) {
	dialog.ShowError(errors.New(strings.ReplaceAll(err.Error(), "\n", " ")), w)
}
