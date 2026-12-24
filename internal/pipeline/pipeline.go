// Package pipeline runs the app's tasks from start to finish, for both the
// command line and the GUI: adding albums to a drive (open and lock the drive,
// plan, convert, write in order, id files, tidy up, eject). It reports by
// lines of text and asks through the caller's UI, so it knows nothing of
// terminals or windows.
package pipeline

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/drive"
	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/ffmpeg"
	"github.com/moon127/brennan-toolkit/internal/idfile"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/musicbrainz"
	"github.com/moon127/brennan-toolkit/internal/transfer"
)

// Env is what the pipeline touches outside the process, replaceable in tests.
var Env = struct {
	OpenDrive func(path string, p device.Profile) (*drive.Drive, error)
	// Converter converts with ffmpeg, checking results with the prober.
	Converter func(ffmpegPath string, p library.Prober) Converter
	// Staging makes a folder on the computer for an album's converted files.
	Staging func() (string, error)
	// FreeSpace is the space free on the disk holding path.
	FreeSpace func(path string) (uint64, error)
	// Eject ejects a drive.
	Eject func(ctx context.Context, d *drive.Drive) error
	// DriveFree is the space free on the drive, read again once it's locked.
	DriveFree func(d *drive.Drive) (uint64, error)
	// Lock keeps other runs off the drive until unlock.
	Lock func(d *drive.Drive) (unlock func(), err error)
	// Check checks ffmpeg or ffprobe runs (see CheckTool).
	Check func(ctx context.Context, path string) error
	// Now is the time, for how long a run took.
	Now func() time.Time
	// ShrinkConverter makes and checks shrink's copies.
	ShrinkConverter func(ffmpegPath string, p library.Prober) ShrinkConverter
	// Workers is how many tracks shrink converts at once.
	Workers func() int
}{
	ShrinkConverter: func(ff string, p library.Prober) ShrinkConverter {
		return encode.Encoder{FFmpeg: ff, Probe: p, Strict: true}
	},
	Workers:   encode.Workers,
	OpenDrive: drive.Open,
	Lock:      (*drive.Drive).Lock,
	DriveFree: func(d *drive.Drive) (uint64, error) { return drive.FreeSpace(d.Anchor()) },
	Eject:     drive.Ejector{}.Eject,
	Converter: func(ff string, p library.Prober) Converter { return encode.Encoder{FFmpeg: ff, Probe: p} },
	Staging:   newStaging,
	FreeSpace: drive.FreeSpace,
	Now:       time.Now,
	Check: func(ctx context.Context, path string) error {
		_, err := ffmpeg.Version(ctx, ffmpeg.Exec{}, path)
		return err
	},
}

// UI is how a task reports and asks. Its functions may be called from a
// goroutine other than the task's caller (one at a time): a GUI must hand them
// to its own goroutine. A question must return promptly with ctx's error once
// ctx is done, so stopping a task never waits on an open dialog.
type UI struct {
	// Say shows a message: text ending in "\n" completes a line. nil shows nothing.
	Say func(format string, a ...any)
	// Confirm asks whether to go ahead; nil goes ahead without asking.
	Confirm func(ctx context.Context, question string) (bool, error)
	// Asker answers MusicBrainz's questions; nil asks none (albums without a
	// clear match keep their tags).
	Asker idfile.Asker
	// Terms names the front end's choices in messages; zero is the CLI's.
	Terms Terms
	// Progress says how far a task has got: done of total tracks (added, or
	// converted by shrink). nil shows nothing.
	Progress func(done, total int)
}

// Terms name a front end's choices, for messages that say what to change.
type Terms struct {
	Existing string // the choice of what happens to albums already there: "--existing"
	FFmpeg   string // where to choose ffmpeg: "with --ffmpeg"
	Out      string // shrink's folder for copies: "--out"
	Again    string // doing it again: "run the same command again"
	Delete   string // doing it again, deleting originals: "run the same command with --delete-originals"
	ReAdd    string // changing albums on a drive: "add them again with brennan add …"
	Deleting string // the choice to delete originals: "--delete-originals"
	CopyRest string // the choice to copy the rest as it is: "--copy-the-rest"
	Details  string // the player's album information file: "id file"
	Bitrate  string // Add's MP3 quality: "--bitrate"
	Quality  string // Shrink's quality: "--bitrate"
	Lossless string // Shrink's choice of lossless tracks only: "--from lossless"
}

func (t Terms) existing() string { return cmp.Or(t.Existing, "--existing") }
func (t Terms) ffmpeg() string   { return cmp.Or(t.FFmpeg, "with --ffmpeg") }
func (t Terms) out() string      { return cmp.Or(t.Out, "--out") }
func (t Terms) bitrate() string  { return cmp.Or(t.Bitrate, "--bitrate") }
func (t Terms) quality() string  { return cmp.Or(t.Quality, "--bitrate") }
func (t Terms) lossless() string { return cmp.Or(t.Lossless, "--from lossless") }
func (t Terms) deleting() string { return cmp.Or(t.Deleting, "--delete-originals") }
func (t Terms) copyRest() string { return cmp.Or(t.CopyRest, "--copy-the-rest") }
func (t Terms) again() string    { return cmp.Or(t.Again, "run the same command again") }
func (t Terms) details(file string) string {
	return cmp.Or(t.Details, file+" file")
}
func (t Terms) delete() string {
	return cmp.Or(t.Delete, "run the same command with\n--delete-originals")
}
func (t Terms) reAdd() string {
	return cmp.Or(t.ReAdd, "add them again with brennan add --as mp3 --existing replace")
}

// progress is ui.Progress, or nothing.
func (ui UI) progress() func(done, total int) {
	if ui.Progress == nil {
		return func(int, int) {}
	}
	return ui.Progress
}

// say is ui.Say, or nothing.
func (ui UI) say() func(string, ...any) {
	if ui.Say == nil {
		return func(string, ...any) {}
	}
	return ui.Say
}

// Session is a drive opened for a task, and locked against other runs
// unless it's only being looked at. Close it when done.
type Session struct {
	Drive  *drive.Drive
	locked bool
	unlock func()
	once   sync.Once
}

// Open opens the drive at path, for profile p. lock: keep other runs off it
// until Close (not needed for a dry run). A lock that can't be made is a
// warning (through warn, which may be nil), not an error, unless another run
// holds it.
func Open(path string, p device.Profile, lock bool, warn func(string, ...any)) (*Session, error) {
	if warn == nil {
		warn = func(string, ...any) {}
	}
	d, err := Env.OpenDrive(path, p)
	if err != nil {
		return nil, driveError(path, p, err)
	}
	s := &Session{Drive: d, unlock: func() {}}
	if !lock {
		return s, nil
	}
	if s.unlock, err = lockDrive(warn, d); err != nil {
		return nil, err
	}
	s.locked = true
	s.refresh()
	return s, nil
}

// refresh reads the drive's free space again: another run, or this session's
// last task, may have written since.
func (s *Session) refresh() {
	if free, err := Env.DriveFree(s.Drive); err == nil {
		s.Drive.Free = free
	}
}

// Close lets other runs use the drive. Safe to call twice, or on nil.
func (s *Session) Close() {
	if s != nil {
		s.once.Do(s.unlock)
	}
}

// Holds reports whether path is the drive's music folder, inside it, or holds
// it: a library there would add the drive's albums to itself.
func (s *Session) Holds(path string) bool {
	return Within(path, s.Drive.Music) || Within(s.Drive.Music, path)
}

// IDFilesReadable reports whether the player can read an album information
// file (a JB7 "id" file) written to d from this computer: one that needs a
// long name (LongNamesOnly) gets none on macOS or Windows (D55).
func IDFilesReadable(d *drive.Drive) bool {
	return d.Profile.IDFile != "" && (!d.Profile.LongNamesOnly || d.ShortNamesLong)
}

// IDFiles says where albums' id files come from.
type IDFiles string

// Where id files come from.
const (
	IDFromTags        IDFiles = "tags"        // the music's tags
	IDFromMusicBrainz IDFiles = "musicbrainz" // MusicBrainz, asking when unsure
	IDNone            IDFiles = "none"        // no id files
)

// AddOptions are add's choices.
type AddOptions struct {
	Plan     transfer.Options // naming and converting (its NoInfo follows IDFiles)
	Existing drive.Existing
	Pause    time.Duration // between tracks
	IDFiles  IDFiles       // "" is IDFromTags
	Eject    bool          // tidy up and eject when done
	DryRun   bool          // say what would happen, and change nothing

	FFmpeg      string         // ffmpeg's path, for converting
	Prober      library.Prober // checks converted files
	MusicBrainz idfile.Finder  // for IDFromMusicBrainz; nil is musicbrainz.New()
}

// ErrNotConverted: some albums couldn't be converted, so they weren't added;
// the rest were, and the drive is complete (it's ejected if asked).
var ErrNotConverted = errors.New("some albums couldn't be converted")

// ErrNotShrunk: some tracks couldn't be converted or checked, or some
// originals couldn't be deleted; the rest were done.
var ErrNotShrunk = errors.New("some tracks couldn't be shrunk")

// ErrNotEnoughSpace: the albums don't fit on the drive.
var ErrNotEnoughSpace = errors.New("not enough space on the drive")

// Add adds albums to the drive: shows the plan, asks (ui.Confirm), looks up
// id files, writes each album whole and in order, tidies up and ejects.
func (s *Session) Add(ctx context.Context, albums []*library.Album, o AddOptions, ui UI) error {
	d, say := s.Drive, ui.say()
	switch o.IDFiles {
	case "":
		o.IDFiles = IDFromTags
	case IDFromTags, IDNone:
	case IDFromMusicBrainz:
		if o.MusicBrainz == nil {
			o.MusicBrainz = musicbrainz.New()
		}
	default:
		return fmt.Errorf("id files from %q: use tags, musicbrainz or none", o.IDFiles)
	}
	if s.locked {
		s.refresh()
	}
	unreadable := !IDFilesReadable(d)
	o.Plan.NoInfo = o.IDFiles == IDNone
	plan := transfer.Make(albums, d.Profile, o.Plan)
	if unreadable { // made, to find the album on the drive by, but not written
		for i := range plan.Items {
			a := &plan.Items[i].Album
			a.Match, a.Info = a.Info, nil
		}
	}
	placeOnDrive(d, plan.Items)

	todo, need, there := showPlan(say, d, plan, o.Existing, ui.Terms)
	if o.Existing == drive.Stop && there > 0 {
		return fmt.Errorf("%s %s already on the drive (%s stop): nothing was written", Plural(there, "album folder"),
			map[bool]string{true: "is", false: "are"}[there == 1], ui.Terms.existing())
	}
	if unreadable && d.Profile.IDFile != "" && o.IDFiles != IDNone && len(todo) > 0 {
		say("\nNo %ss: the %s can't read one written from this computer (it would show as an extra first "+
			"track it can't play), so it names the albums from the music's tags and the folder and file names.\n",
			ui.Terms.details(d.Profile.IDFile), d.Profile.Name)
	}
	if len(todo) == 0 {
		say("\nNothing to add.\n")
		if o.Eject && !o.DryRun {
			tidy(say, d, true)
			return ejectDrive(ctx, say, d)
		}
		return nil
	}
	if uint64(need) > d.Free { //nolint:gosec // sizes are positive
		return fmt.Errorf("%w: the albums need %s%s, and %s is free",
			ErrNotEnoughSpace, about(todo), Size(need), Size(int64(d.Free))) //nolint:gosec // free space fits
	}
	var conv Converter
	if converts(todo) > 0 {
		if err := CheckTool(ctx, o.FFmpeg); err != nil {
			return err
		}
		conv = Env.Converter(o.FFmpeg, o.Prober)
		if err := CheckConverter(ctx, conv.Check, targets(todo), o.FFmpeg, ui.Terms.ffmpeg()); err != nil {
			return err
		}
	}
	if o.DryRun {
		if o.IDFiles == IDFromMusicBrainz && !unreadable {
			say("\nThe albums' id files are looked up on MusicBrainz when they're added.")
		}
		if o.Eject {
			say("\nA dry run doesn't eject the drive.")
		}
		say("\nDry run: nothing was written. Run again without --dry-run to add them.\n")
		return nil
	}
	if ui.Confirm != nil {
		q := ""
		for _, w := range d.Warnings { // said again, first: the plan's top may have scrolled out of sight
			q += fmt.Sprintf("Warning: %s. ", w)
		}
		q += fmt.Sprintf("Write %s to %s?", Plural(len(todo), "album folder"), d.Root)
		ok, err := ui.Confirm(ctx, q)
		if err != nil {
			return err
		}
		if !ok {
			say("Nothing was written.\n")
			return nil
		}
	}
	if o.IDFiles == IDFromMusicBrainz && !unreadable {
		say("\n")
		if err := lookUpIDFiles(ctx, say, o.MusicBrainz, ui.Asker, d.Profile, plan.Items, todo); err != nil {
			return err
		}
	}
	pause := o.Pause
	if !d.Profile.Paced { // the player orders tracks by name, not by when they were written
		pause = 0
	}
	n, err := write(ctx, say, ui.progress(), d, todo, o.Existing, pause, conv, ui.Terms)
	var skipped notConverted
	eject := o.Eject && !d.Profile.Share && (err == nil || errors.As(err, &skipped)) // the drive is complete; a share isn't ejected
	tidy(say, d, eject)
	restore := func() {
		if n > 0 {
			say("Then, on the %s: %s.\n", d.Profile.Name, d.Profile.Load)
		}
	}
	switch {
	case eject:
		if err := ejectDrive(ctx, say, d); err != nil {
			restore()
			return err
		}
		restore()
	case d.Profile.Share:
		restore() // nothing to unplug: the player reads its share once it scans
	case o.Eject:
		say("Not ejected, because of the error below.\n")
		if n > 0 {
			say("Eject the drive before unplugging it. ")
			restore()
		}
	case n > 0:
		say("Eject the drive before unplugging it. ")
		restore()
	}
	return err
}

// Eject tidies up the drive and ejects it. say may be nil.
func (s *Session) Eject(ctx context.Context, say func(string, ...any)) error {
	say = UI{Say: say}.say()
	tidy(say, s.Drive, true)
	return ejectDrive(ctx, say, s.Drive)
}

// CheckTool checks ffmpeg or ffprobe runs. Before a scan, ffprobe is run once:
// one that starts but can't work (the wrong architecture, blocked by
// antivirus) would otherwise fail every file, which looks like damaged or
// protected music.
func CheckTool(ctx context.Context, path string) error {
	if err := Env.Check(ctx, path); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%s (%s) won't run: %w", strings.TrimSuffix(filepath.Base(path), ".exe"), path, err)
	}
	return nil
}

// CheckConverter tries ffmpeg on each target before anything is written,
// explaining what to do when it can't make one. choose says where another
// ffmpeg can be chosen ("with --ffmpeg").
func CheckConverter(ctx context.Context, check func(context.Context, []encode.Target) error, ts []encode.Target, ff, choose string) error {
	if err := check(ctx, ts); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w.\nThe ffmpeg used is %s. Use the ffmpeg that comes with Brennan Toolkit (keep it in the same\n"+
			"folder as Brennan Toolkit), or give a newer one (version 5.1 or later, with LAME) %s", err, ff, choose)
	}
	return nil
}
