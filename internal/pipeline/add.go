package pipeline

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/moon127/brennan-toolkit/internal/art"
	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/drive"
	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/idfile"
	"github.com/moon127/brennan-toolkit/internal/layout"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/musicbrainz"
	"github.com/moon127/brennan-toolkit/internal/tagwrite"
	"github.com/moon127/brennan-toolkit/internal/transfer"
)

// Converter converts files (encode.Encoder is the real one).
type Converter interface {
	All(ctx context.Context, jobs []encode.Job, workers int, done func(i int, size int64)) ([]int64, error)
	Check(ctx context.Context, targets []encode.Target) error
}

// newStaging makes a temporary folder for an album's converted files, first
// removing any over a day old: left by a run that was killed, so nothing is
// using them.
func newStaging() (string, error) {
	old, _ := filepath.Glob(filepath.Join(os.TempDir(), stagingPrefix+"*"))
	for _, dir := range old {
		if st, err := os.Stat(dir); err == nil && st.IsDir() && time.Since(st.ModTime()) > 24*time.Hour {
			_ = os.RemoveAll(dir)
		}
	}
	return os.MkdirTemp("", stagingPrefix)
}

// maxListed is how many things tidy lists that it couldn't remove: a drive
// gone read-only after an error would otherwise list every one.
const maxListed = 5

// lockDrive keeps other runs off the drive. A lock that can't be made is a
// warning, not an error: it's a guard against two runs at once, nothing more.
func lockDrive(warn func(string, ...any), d *drive.Drive) (unlock func(), err error) {
	unlock, err = Env.Lock(d)
	switch {
	case errors.Is(err, drive.ErrBusy):
		return nil, err
	case err != nil:
		warn("Warning: %v. Going on without it: don't add to or eject this drive from anywhere else meanwhile.\n", err)
		return func() {}, nil
	}
	return unlock, nil
}

// tidy removes the files computers leave on a drive (SY-7), and says so.
// ejecting: the drive is about to be ejected, so the Trash advice says to plug
// it in again.
func tidy(say func(string, ...any), d *drive.Drive, ejecting bool) {
	c := d.Clean()
	if n := len(c.Removed); n > 0 {
		say("Tidied up: removed %s your computer left on the drive (such as .DS_Store and ._ files).\n",
			Plural(n, "hidden item"))
	}
	for i, f := range c.Failed {
		if i == maxListed {
			say("  and %d more\n", len(c.Failed)-maxListed)
			break
		}
		say("  couldn't remove %s (harmless: the %s ignores it)\n", f, d.Profile.Name)
	}
	switch {
	case c.TrashFiles > 0 && ejecting:
		say("The drive's Trash holds %s, taking up space on it. To free it, plug the drive in again, "+
			"empty the Trash, and eject it.\n", Plural(c.TrashFiles, "deleted file"))
	case c.TrashFiles > 0:
		say("The drive's Trash holds %s, taking up space on it: empty the Trash before ejecting to free it.\n",
			Plural(c.TrashFiles, "deleted file"))
	}
}

// ejectDrive ejects the drive, saying so.
func ejectDrive(ctx context.Context, say func(string, ...any), d *drive.Drive) error {
	say("Ejecting %s...\n", d.Root)
	if err := Env.Eject(ctx, d); err != nil {
		return fmt.Errorf("couldn't eject %s: %w. Close any window or program using it and try again, "+
			"or eject it the usual way", d.Root, err)
	}
	say("Ejected: you can unplug the drive.\n")
	return nil
}

// growing sums the lossy tracks whose MP3 will be bigger than they are (AAC at
// 256k made MP3 at 320k), and the target they're made.
// Lossless made WAV or FLAC is left out: bigger by choice, for the sound.
func growing(items []transfer.Item) (g growth, t encode.Target) {
	for _, it := range items {
		for _, c := range it.Convert {
			if c.Target.Format == encode.MP3 && !c.Track.Info.Lossless() && g.add(c.Track.Info, c.Track.Size, it.Album.Files[c.File].Size) {
				t = c.Target
			}
		}
	}
	return g, t
}

// convertNote says what an item converts: "converted to MP3 320k" when every
// track is, else "2 tracks converted to MP3 320k, 1 to CD-quality WAV".
func convertNote(it transfer.Item) string {
	order, count := byTarget(it)
	if len(order) == 1 && count[order[0]] == len(it.Album.Files) {
		return "converted to " + order[0].String()
	}
	return convertCounts(it, " converted")
}

// byTarget counts an item's conversions by target, in first-seen order.
func byTarget(it transfer.Item) ([]encode.Target, map[encode.Target]int) {
	var order []encode.Target
	count := map[encode.Target]int{}
	for _, c := range it.Convert {
		if count[c.Target] == 0 {
			order = append(order, c.Target)
		}
		count[c.Target]++
	}
	return order, count
}

// convertCounts: "2 tracks<verb> to MP3 320k, 1 to CD-quality WAV".
func convertCounts(it transfer.Item, verb string) string {
	order, count := byTarget(it)
	parts := make([]string, len(order))
	for i, t := range order {
		if i == 0 {
			parts[i] = fmt.Sprintf("%s%s to %s", Plural(count[t], "track"), verb, t)
		} else {
			parts[i] = fmt.Sprintf("%d to %s", count[t], t)
		}
	}
	return strings.Join(parts, ", ")
}

// targets are the formats the items convert to.
func targets(items []transfer.Item) []encode.Target {
	var ts []encode.Target
	for _, it := range items {
		for _, c := range it.Convert {
			if !slices.Contains(ts, c.Target) {
				ts = append(ts, c.Target)
			}
		}
	}
	return ts
}

// converts is how many tracks the items convert.
func converts(items []transfer.Item) int {
	n := 0
	for _, it := range items {
		n += len(it.Convert)
	}
	return n
}

// about is "about " when sizes are estimates, because tracks are converted.
func about(items []transfer.Item) string {
	if converts(items) > 0 {
		return "about "
	}
	return ""
}

// driveError explains why a drive can't be used, and what to do.
func driveError(path string, p device.Profile, err error) error {
	music := strings.Join(p.MusicDir, "/")
	switch {
	case errors.Is(err, drive.ErrNoMusicDir) && p.MakeMusicDir:
		return fmt.Errorf("%w.\nGive the drive itself, as a folder on the USB drive (not a link to another drive)", err)
	case errors.Is(err, drive.ErrNoMusicDir) && hasFolder(path, "b2Export"):
		return fmt.Errorf("%s has no %s folder, but holds a b2Export folder: it's a drive for a Brennan B2, B3, B3+ or BB1.\n"+
			"To add albums for one of those, choose it as Your player in the app, or add --device b2 on the command line.\n"+
			"For the %s, use another drive", path, music, p.Name)
	case errors.Is(err, drive.ErrNoMusicDir):
		return fmt.Errorf("%s has no %s folder made by the %s.\n"+
			"The %s must make that folder itself: it can't use one a computer made. To get one, plug the\n"+
			"drive into the %s and start USB Functions > Backup Music; once it has started copying the\n"+
			"first album, hold Stop. Then try again", path, music, p.Name, p.Name, p.Name)
	case errors.Is(err, drive.ErrNotShare):
		return fmt.Errorf("%w.\nOn the %s, turn on NAS mode (Start NAS, under Settings & Tools > Maintenance;\n"+
			"on a B2, Settings > Maintenance), and connect to it, using its "+
			"network address (a BB1 shows it at the bottom left of its display), the name root and the password brennan: on a Mac, in\n"+
			"Finder choose Go > Connect to Server and enter smb:// then the address, then /music; on Windows, type \\\\ then\n"+
			"the address, then \\music in File Explorer's address bar; on Linux, in Files choose Other Locations and enter\n"+
			"smb:// then the address, then /music. Then give the share, such as /Volumes/music on a Mac", err, p.Name)
	case errors.Is(err, drive.ErrOtherShare):
		return fmt.Errorf("%w.\nThe %s's share is called music: connect to it (Start NAS on the player, under Settings & Tools >\n"+
			"Maintenance; on a B2, Settings > Maintenance), "+
			"and choose that. Another computer's share, or a NAS's, isn't written to", err, p.Name)
	case errors.Is(err, fs.ErrNotExist) && p.Share:
		return fmt.Errorf("can't find %s: is the %s's music share connected? Turn on its NAS mode (Start NAS, under Settings &\n"+
			"Tools > Maintenance; on a B2, Settings > Maintenance), connect to it again, then choose it", path, p.Name)
	case errors.Is(err, drive.ErrShareFolder):
		return fmt.Errorf("%w.\nThe %s lists the folders at the top of its share as artists", err, p.Name)
	case errors.Is(err, drive.ErrIsShare):
		return fmt.Errorf("%w.\nTo write to the player over the network, choose the player \"over the network\" in the app, "+
			"or use --device b2-share on the command line", err)
	case errors.Is(err, drive.ErrNotFAT):
		return fmt.Errorf("%w.\nThe %s needs a drive formatted as FAT32 (on a Mac, \"MS-DOS (FAT)\")", err, p.Name)
	case errors.Is(err, drive.ErrUnknownFormat):
		return fmt.Errorf("%w.\nThis happens when the drive is shared into a virtual machine, WSL or a Chromebook's Linux.\n"+
			"Run Brennan Toolkit on the computer the drive is plugged into", err)
	case errors.Is(err, drive.ErrInsideMusic):
		return err
	case errors.Is(err, drive.ErrNotTop):
		return fmt.Errorf("%w.\nGive the drive itself, such as /Volumes/STICK on a Mac, E:\\ on Windows or "+
			"/media/you/STICK on Linux: the %s looks for its %s folder at the top of the drive", err, p.Name, music)
	case errors.Is(err, drive.ErrInTheWay):
		return fmt.Errorf("%w.\nRename or move that file, then try again", err)
	case errors.Is(err, drive.ErrOtherPlayer):
		return fmt.Errorf("%w.\nBrennan advise against mixing JB7 backups and %s music on one drive: "+
			"use another drive, or one the %s has formatted", err, p.Name, p.Name)
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("can't find %s: is the drive plugged in? (On a Mac, drives are in /Volumes; on Windows, use its letter, such as E:\\)", path)
	}
	return fmt.Errorf("can't use %s: %w", path, err)
}

// hasFolder: dir holds a folder of this name.
func hasFolder(dir, name string) bool {
	st, err := os.Stat(filepath.Join(dir, name))
	return err == nil && st.IsDir()
}

// Within: path is dir or inside it (ignoring case, as FAT does).
func Within(path, dir string) bool {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	for _, p := range []*string{&abs, &dir} {
		if real, err := filepath.EvalSymlinks(*p); err == nil {
			*p = real
		}
	}
	rel, err := filepath.Rel(strings.ToLower(dir), strings.ToLower(abs))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// placeOnDrive points each item at the folder on the drive that already holds
// its album, if any ("Album (2)" when its name was taken before). When the
// folder of that name holds a different album (two untagged albums are both
// "Unknown Artist   Unknown Album"), the item gets a fresh name, so it's neither
// skipped as there already nor written over the other.
func placeOnDrive(d *drive.Drive, items []transfer.Item) {
	taken := make(layout.Taken)
	read := map[string]bool{}
	for _, up := range append([]string{""}, parents(items)...) { // a Nested player's artist folders too
		if entries, err := os.ReadDir(filepath.Join(d.Music, up)); err == nil && !read[up] {
			read[up] = true
			for _, e := range entries {
				taken.Add(path.Join(up, e.Name()))
			}
		}
	}
	for _, it := range items {
		taken.Add(it.Album.Dir)
	}
	for i := range items {
		a := &items[i].Album
		if found := d.Find(*a); found != "" {
			a.Dir = found
		} else if d.Has(a.Dir) {
			a.Dir = taken.ClaimDir(a.Dir)
		}
	}
}

// parents lists the artist folders of the items' "Artist/Album" folders.
func parents(items []transfer.Item) []string {
	var up []string
	for _, it := range items {
		if i := strings.LastIndex(it.Album.Dir, "/"); i > 0 {
			up = append(up, it.Album.Dir[:i])
		}
	}
	return up
}

// showPlan prints what add will do, and returns what it will write, the bytes
// that needs, and how many of the albums are already on the drive.
func showPlan(say func(string, ...any), d *drive.Drive, plan transfer.Plan, existing drive.Existing, terms Terms) ([]transfer.Item, int64, int) {
	what := "Drive"
	if d.Profile.Share {
		what = "Share"
	}
	say("%s: %s (%s free)\n", what, d.Root, Size(int64(d.Free))) //nolint:gosec // free space fits
	if p := d.Profile; p.Untried != "" && p.Tested == "" {
		say("Note: adding albums this way hasn't been tried on a player yet: check the first album on the player before adding the rest.\n")
	} else if p.Untried != "" {
		say("Note: adding albums has been tried on a %s but not yet on a %s: on one of those, check the first album on the player before adding the rest.\n",
			d.Profile.Tested, d.Profile.Untried)
	}
	for _, w := range d.Warnings {
		say("Warning: %s. If the %s doesn't find the albums, see \"If something goes wrong\" in the guide "+
			"\"%s\".\n", w, d.Profile.Name, d.Profile.Guide)
	}
	var todo []transfer.Item
	var there []string
	var need int64
	for _, it := range plan.Items {
		if d.Has(it.Album.Dir) {
			there = append(there, it.Album.Dir)
			if existing != drive.Replace {
				continue
			}
		}
		todo = append(todo, it)
		need += it.Album.Size()
	}
	if len(todo) > 0 {
		tracks := 0
		for _, it := range todo {
			tracks += len(it.Album.Files)
		}
		say("\nTo add: %s, %s, %s%s\n", Plural(len(todo), "album folder"), Plural(tracks, "track"), about(todo), Size(need))
		for _, it := range todo {
			var notes []string
			if d.Has(it.Album.Dir) {
				if d.Profile.Share {
					notes = append(notes, "deletes the player's own copy, then writes this one") // it may be a CD the player ripped
				} else {
					notes = append(notes, "replaces the copy on the drive")
				}
			}
			if len(it.Convert) > 0 {
				notes = append(notes, convertNote(it))
			}
			if it.Source.OrderUnknown() && !it.Source.FolderOrder {
				notes = append(notes, "track order guessed: some tracks have no numbers")
			}
			if n := len(it.Left); n > 0 {
				notes = append(notes, fmt.Sprintf("%s left out: %s", Plural(n, "track"), it.Left[0].Reason))
			}
			note := ""
			if len(notes) > 0 {
				note = "  (" + strings.Join(notes, "; ") + ")"
			}
			say("  %s  (%s)%s\n", it.Album.Dir, Plural(len(it.Album.Files), "track"), note)
		}
		if g, t := growing(todo); g.n > 0 {
			advice := ""
			if r := g.rate(t); r > 0 {
				advice = fmt.Sprintf(" With %s %dk they'd stay about the size they are now.", terms.bitrate(), r)
			}
			say("Note: %s will be bigger as %s than they are, and sound no better: %s now, about %s.%s\n",
				Plural(g.n, "lossy track"), t, Size(g.was), Size(g.will), advice)
		}
	}
	if len(there) > 0 {
		verb := map[drive.Existing]string{drive.Skip: "left as they are", drive.Replace: "replaced",
			drive.Stop: "so nothing will be written"}[existing]
		say("\nAlready on the drive (%s; see %s):\n", verb, terms.existing())
		old := false // an id file the player can't read, from an older version
		for _, dir := range there {
			note := ""
			if _, err := os.Lstat(filepath.Join(d.Music, dir, d.Profile.IDFile)); err == nil && d.Profile.IDFile != "" && !IDFilesReadable(d) {
				note, old = "  (has an "+terms.details(d.Profile.IDFile)+")", true
			}
			say("  %s%s\n", dir, note)
		}
		if old && existing != drive.Replace {
			say("An album marked \"has an %s\" was added by an older version from this computer: the %s "+
				"shows the file as an extra first track it can't play. To fix it, add the album again with %s set to replace.\n",
				terms.details(d.Profile.IDFile), d.Profile.Name, terms.existing())
		}
	}
	if len(plan.Refused) > 0 {
		say("\nNot added:\n")
		for _, r := range plan.Refused {
			say("  %s - %s: %s\n", r.Source.Artist, r.Source.Title, r.Reason)
		}
	}
	return todo, need, len(there)
}

// write adds the albums one after another, reporting each track, and returns
// how many it added or replaced. While one album is written, the next is
// converted (D37). An album
// whose tracks can't be converted is passed over (nothing of it is written),
// and the rest go on; the error at the end lists how many. A problem writing
// to the drive stops the run.
func write(ctx context.Context, say func(string, ...any), progress func(done, total int), d *drive.Drive, todo []transfer.Item,
	existing drive.Existing, pause time.Duration, conv Converter, terms Terms) (int, error) {
	start := Env.Now()
	total, before := 0, 0 // tracks in all, and in the albums before this one
	for _, it := range todo {
		total += len(it.Album.Files)
	}
	progress(0, total)
	var added, replaced, skipped, tracks int
	var written int64
	var failed []string
	// The next album is converted while this one is written (its messages
	// held back until its turn); it's stopped, and its folder removed, if the
	// run ends first.
	var next *preparing
	defer func() { next.discard() }()
	for i, it := range todo {
		if ctx.Err() != nil {
			say("Stopped. Albums added before this are complete.\n")
			return added + replaced, ctx.Err()
		}
		say("\n[%d/%d] %s\n", i+1, len(todo), it.Album.Dir)
		progress(before, total)
		at := before
		before += len(it.Album.Files)
		cur, ahead := next, next != nil
		if !ahead {
			cur = prepare(ctx, conv, it)
		}
		next = nil
		cur.show(say)
		album, stage, err := cur.wait()
		if err != nil && ahead && ctx.Err() == nil {
			// Converted alongside the last album's temporary files, it may
			// have run out of room: try once more, now they're gone.
			say("  trying again, now the last album's temporary files are gone\n")
			cur = prepare(ctx, conv, it)
			cur.show(say)
			album, stage, err = cur.wait()
		}
		if err == nil && i+1 < len(todo) && (len(todo[i+1].Convert) > 0 || len(todo[i+1].Covers) > 0) {
			next = prepare(ctx, conv, todo[i+1])
		}
		res, err := addOne(ctx, say, func(n int) { progress(at+n, total) }, d, album, stage, err, existing, pause,
			int64(d.Free)-written) //nolint:gosec // free space fits
		var convErr *convertError
		if err != nil {
			progress(at, total) // nothing of this album is on the drive
		}
		switch {
		case err == nil:
		case ctx.Err() != nil: // Ctrl-C reaches ffmpeg too, which may say so first
			if errors.As(err, &convErr) {
				say("Stopped while converting: nothing of this album was written.\nAlbums added before it are complete.\n")
			} else {
				say("Stopped: the album being written was removed, and any copy of it already on the drive is as it was.\n" +
					"Albums added before it are complete.\n")
			}
			return added + replaced, ctx.Err()
		case errors.As(err, &convErr):
			say("  couldn't convert this album, so nothing of it was written: %v\n", convErr.err)
			failed = append(failed, fmt.Sprintf("%s: %v", it.Album.Dir, convErr.err))
			continue
		case errors.Is(err, drive.ErrExists):
			return added + replaced, fmt.Errorf("%s is already on the drive (%s stop)", it.Album.Dir, terms.existing())
		case errors.Is(err, drive.ErrSwap):
			return added + replaced, fmt.Errorf("couldn't finish adding %s: %w", it.Album.Dir, err)
		default:
			return added + replaced, fmt.Errorf("couldn't add %s (the drive is as it was before this album): %w", it.Album.Dir, err)
		}
		switch res {
		case drive.Skipped:
			skipped++
			say("  already on the drive: left as it is\n")
			continue
		case drive.Replaced:
			replaced++
		default:
			added++
		}
		tracks += len(album.Files)
		written += album.Size()
	}
	progress(total, total)
	say("\nDone: %s added", Plural(added, "album folder"))
	if replaced > 0 {
		say(", %d replaced", replaced)
	}
	if skipped > 0 {
		say(", %d already there", skipped)
	}
	say(" (%s, %s) in %s.\n", Plural(tracks, "track"), Size(written), Duration(Env.Now().Sub(start)))
	if len(failed) > 0 {
		say("Not added, because a track couldn't be converted:\n")
		sayList(say, failed)
	}
	if len(failed) > 0 {
		return added + replaced, notConverted(len(failed))
	}
	return added + replaced, nil
}

// notConverted is write's error when the only problem was albums that couldn't
// be converted: the drive is complete without them, so it can still be ejected.
type notConverted int

func (n notConverted) Error() string {
	return Plural(int(n), "album folder") + " couldn't be converted"
}

// Is makes a notConverted ErrNotConverted.
func (n notConverted) Is(target error) bool { return target == ErrNotConverted }

// convertError is an album whose tracks couldn't be converted: nothing of it
// was written, and the next album can still go.
type convertError struct{ err error }

func (e *convertError) Error() string { return e.err.Error() }

func (e *convertError) Unwrap() error { return e.err }

// addOne writes an album, converted (into stage, removed afterwards) unless
// convErr says it couldn't be.
func addOne(ctx context.Context, say func(string, ...any), copied func(n int), d *drive.Drive, album drive.Album, stage string, convErr error,
	existing drive.Existing, pause time.Duration, free int64) (drive.Result, error) {
	if convErr != nil {
		return 0, &convertError{convErr}
	}
	if stage != "" {
		defer func() {
			// The computer's temporary folder: nothing the user made.
			if err := os.RemoveAll(stage); err != nil {
				say("  Warning: couldn't remove the temporary folder %s: %v\n", stage, err)
			}
		}()
	}
	if need := album.Size(); need > free {
		return 0, fmt.Errorf("%w once converted: it needs %s, and %s is left", ErrNotEnoughSpace, Size(need), Size(free))
	}
	res, err := d.WriteAlbum(ctx, album, drive.Options{Existing: existing, Pause: pause,
		Progress: func(p drive.Progress) {
			if p.Copied {
				say("  %d/%d  %s\n", p.Index, p.Total, p.File)
				copied(p.Index)
			}
		}})
	return res, err
}

// preparing is an album being converted in the background.
type preparing struct {
	mu     sync.Mutex
	held   []string             // messages, until shown
	live   func(string, ...any) // where messages go once shown
	done   chan struct{}        // closed when converted (or failed)
	cancel context.CancelFunc   // stops the conversion
	album  drive.Album
	stage  string
	err    error
}

// prepare starts converting an album's tracks (if any) in the background.
func prepare(ctx context.Context, conv Converter, it transfer.Item) *preparing {
	ctx, cancel := context.WithCancel(ctx)
	p := &preparing{done: make(chan struct{}), cancel: cancel}
	go func() {
		defer close(p.done)
		defer func() {
			// A crash here would end the run partway through writing the
			// album before: it's this album's failure instead.
			if r := recover(); r != nil {
				p.err = fmt.Errorf("converting failed unexpectedly: %v", r)
			}
		}()
		p.album, p.stage, p.err = convert(ctx, p.say, conv, it)
	}()
	return p
}

func (p *preparing) say(format string, a ...any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.live != nil {
		p.live(format, a...)
		return
	}
	p.held = append(p.held, fmt.Sprintf(format, a...))
}

// show prints the messages so far, and from now on prints them as they come.
func (p *preparing) show(say func(string, ...any)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, m := range p.held {
		say("%s", m)
	}
	p.held, p.live = nil, say
}

// wait waits for the conversion to finish.
func (p *preparing) wait() (drive.Album, string, error) {
	<-p.done
	p.cancel()
	return p.album, p.stage, p.err
}

// discard stops a conversion that won't be used, and removes its folder.
func (p *preparing) discard() {
	if p == nil {
		return
	}
	p.cancel()
	<-p.done
	if p.stage != "" {
		_ = os.RemoveAll(p.stage) // the computer's temporary folder: nothing the user made
	}
}

// convert converts an item's tracks into a new staging folder on the computer
// (EN-8), and returns its album with the converted files in place, and the
// folder, which the caller removes once the album is written. An item with
// nothing to convert comes back as it is, with no folder. On an error, nothing
// is left behind.
func convert(ctx context.Context, say func(string, ...any), conv Converter, it transfer.Item) (drive.Album, string, error) {
	album := it.Album
	cover, size, pic, why := pickCover(it) // for a player that shows one
	if why != "" {
		say("  no cover: %s\n", why)
	}
	if pic == nil {
		album.Cover.Source, album.Cover.Size = cover, size // a picture used as it is, or none
	}
	if len(it.Convert) == 0 && pic == nil {
		return album, "", nil
	}
	stage, err := Env.Staging()
	if err != nil {
		return drive.Album{}, "", fmt.Errorf("can't make a folder to convert in: %w", err)
	}
	if pic != nil {
		path := filepath.Join(stage, "cover.jpg")
		if err := os.WriteFile(path, pic, 0o600); err == nil {
			album.Cover = drive.File{Source: path, Name: it.Album.Cover.Name, Size: int64(len(pic))}
		} else { // the album goes without its cover, rather than not at all
			say("  no cover: it can't be kept in %s: %v\n", stage, err)
		}
	}
	if len(it.Convert) == 0 {
		return album, stage, nil
	}
	var need int64
	for _, c := range it.Convert {
		need += it.Album.Files[c.File].Size
	}
	if free, err := Env.FreeSpace(stage); err == nil && uint64(need) > free { //nolint:gosec // sizes are positive
		_ = os.RemoveAll(stage)
		return drive.Album{}, "", fmt.Errorf("the temporary folder %s has %s free, and converting this album needs about %s: "+
			"free some space on your computer, or set TMPDIR (TEMP on Windows) to a folder on a disk with more",
			filepath.Dir(stage), Size(int64(free)), Size(need)) //nolint:gosec // free space fits
	}
	jobs := make([]encode.Job, len(it.Convert))
	for i, c := range it.Convert {
		jobs[i] = encode.Job{Source: c.Track.Path, Info: c.Track.Info, Target: c.Target,
			Out: filepath.Join(stage, fmt.Sprintf("%03d%s", c.File+1, c.Target.Ext()))}
	}
	say("  converting %s\n", convertCounts(it, ""))
	done := 0
	sizes, err := conv.All(ctx, jobs, encode.Workers(), func(i int, _ int64) {
		done++
		say("  converted %d/%d  %s\n", done, len(jobs), filepath.Base(jobs[i].Source))
	})
	if err != nil {
		_ = os.RemoveAll(stage)
		return drive.Album{}, "", err
	}
	album.Files = slices.Clone(it.Album.Files)
	for i, c := range it.Convert {
		album.Files[c.File].Source = jobs[i].Out
		album.Files[c.File].Size = sizes[i]
	}
	return album, stage, nil
}

// pickCover chooses an item's cover: the first of its pictures that can be
// used, made to fit the player. It gives a picture file to copy as it is (one
// that fits already) and its size, or the picture to write; or, when there
// were pictures but none could be used, why the first couldn't.
func pickCover(it transfer.Item) (path string, size int64, pic []byte, why string) {
	for _, c := range it.Covers {
		name := filepath.Base(c.Path)
		var b []byte
		if c.InTags {
			b = tagwrite.CoverPicture(c.Path)
			name = "the picture in " + name
		} else if st, err := os.Stat(c.Path); err == nil && st.Size() <= library.MaxFolderImage {
			b, _ = os.ReadFile(c.Path)
		}
		fitted, err := art.Fit(b, it.CoverSide)
		switch {
		case len(b) == 0 || len(b) > library.MaxFolderImage:
			why = cmp.Or(why, fmt.Sprintf("%s can't be read, or is over %s", name, Size(library.MaxFolderImage)))
		case err != nil:
			why = cmp.Or(why, name+": "+err.Error())
		case !c.InTags && bytes.Equal(fitted, b):
			return c.Path, int64(len(b)), nil, ""
		default:
			return "", 0, fitted, ""
		}
	}
	return "", 0, nil, why
}

// lookUpIDFiles gets MusicBrainz details for the albums about to be added
// (add --id-files musicbrainz). An album keeps its own id file if it has one
// (ID-2), and keeps the details from its tags if MusicBrainz can't be asked or
// nothing is chosen. items is the whole plan, for each album's discs.
func lookUpIDFiles(ctx context.Context, say func(string, ...any), mb idfile.Finder, ask idfile.Asker, p device.Profile,
	items, todo []transfer.Item) error {
	done := map[*library.Album]bool{}
	down := false // MusicBrainz can't be reached: the rest keep their tags
	for _, it := range todo {
		a := it.Source
		if done[a] || it.KeptInfo || it.Album.Info == nil {
			continue
		}
		done[a] = true
		if down {
			continue
		}
		var parts []library.Part
		for _, x := range items {
			if x.Source == a {
				parts = append(parts, x.Part)
			}
		}
		name := filepath.Base(a.Dir)
		r, err := idfile.Lookup(ctx, mb, ask, a, parts, idfile.Options{Shows: p.Shows})
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, ErrNoAnswer) {
				return cmp.Or(ctx.Err(), err)
			}
			if Offline(err) {
				say("%s, so this album and the rest have id files from their tags\n", err)
				down = true
				continue
			}
			say("%s: couldn't look it up on MusicBrainz (%v), so its id file is from its tags\n", name, err)
			continue
		}
		if r.Source == idfile.Skipped {
			say("%s: its id file is from its tags (%s)\n", name, r.Note)
			continue
		}
		say("%s: id file from %s\n", name, Describe(r))
		for i := range todo {
			if todo[i].Source != a {
				continue
			}
			for j, part := range parts {
				if part.Disc == todo[i].Part.Disc {
					todo[i].Album.Info = p.IDText(r.Infos[j])
				}
			}
		}
	}
	return nil
}

// Offline: MusicBrainz can't be asked now, so there's no point asking about
// the next album either.
func Offline(err error) bool {
	return errors.Is(err, musicbrainz.ErrUnreachable) || errors.Is(err, musicbrainz.ErrBusy)
}

// stagingPrefix names the temporary folders converted files are made in.
const stagingPrefix = "brennan-converting-"
