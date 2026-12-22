package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/drive"
	"github.com/moon127/brennan-toolkit/internal/layout"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/transfer"
)

type addFlags struct {
	to       string
	dryRun   bool
	yes      bool
	existing string
	pause    time.Duration
	numbered bool
	kind     string
	ffmpeg   string
}

// addEnv is what add touches outside the process, replaceable in tests.
var addEnv = struct {
	openDrive func(path string, p device.Profile) (*drive.Drive, error)
	// interactive: stdin is a terminal, so add can ask before writing.
	interactive func(io.Reader) bool
}{
	openDrive: drive.Open,
	interactive: func(r io.Reader) bool {
		f, ok := r.(*os.File)
		if !ok {
			return false
		}
		st, err := f.Stat()
		if err != nil || st.Mode()&os.ModeCharDevice == 0 {
			return false
		}
		null, err := os.Stat(os.DevNull) // a character device, but no one to ask
		return err != nil || !os.SameFile(st, null)
	},
}

// pause is --pause: a duration ("500ms", "1s"), or a number of seconds ("0.5").
type pause time.Duration

func (p *pause) String() string { return time.Duration(*p).String() }
func (p *pause) Type() string   { return "DURATION" }
func (p *pause) Set(s string) error {
	d, err := time.ParseDuration(s)
	if err != nil {
		secs, ferr := strconv.ParseFloat(s, 64)
		if ferr != nil {
			return fmt.Errorf("use a time such as 0.5s, 500ms or 0.5: %w", err)
		}
		d = time.Duration(secs * float64(time.Second))
	}
	if d < 0 {
		return errors.New("use 0 or more")
	}
	*p = pause(d)
	return nil
}

var existingModes = map[string]drive.Existing{"skip": drive.Skip, "replace": drive.Replace, "stop": drive.Stop}

func newAddCmd() *cobra.Command {
	var f addFlags
	cmd := &cobra.Command{
		Use:   "add FOLDER... --to DRIVE",
		Short: "Add albums to a JB7 drive, in play order",
		Long: "Add copies the albums in each FOLDER onto a JB7 drive: a USB drive the JB7 has backed up to,\n" +
			"so it already holds the JB7's own hardfi/music folder. Each album is written whole, one track\n" +
			"at a time in play order, because the JB7 plays tracks in the order they were written.\n\n" +
			"Albums whose tracks are all MP3, or WAV at CD quality, are added as they are. Albums that need\n" +
			"converting (FLAC, Apple Lossless, AAC and others) are listed and left out, for now.\n\n" +
			"Add shows what it will do and asks before writing anything. Then use the JB7's\n" +
			"Restore Music to load the albums.",
		Example: "  brennan add ~/Music/VinylStudio --to /Volumes/JB7STICK --dry-run\n" +
			"  brennan add ~/Music/VinylStudio/\"Dido   No Angel\" --to /Volumes/JB7STICK\n" +
			"      (Windows: brennan add \"C:\\Users\\sam\\Music\\Dido   No Angel\" --to E:\\)",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAdd(cmd.Context(), args, f, cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&f.to, "to", "", "the JB7 `DRIVE` (its top folder, or its hardfi or hardfi/music folder)")
	fl.BoolVar(&f.dryRun, "dry-run", false, "show what would be added, and change nothing")
	fl.BoolVarP(&f.yes, "yes", "y", false, "don't ask before writing")
	fl.StringVar(&f.existing, "existing", "skip", "for an album already on the drive: `WHAT` = skip, replace (write it again, then put it in the old copy's place) or stop (write nothing)")
	f.pause = 500 * time.Millisecond
	fl.Var((*pause)(&f.pause), "pause", "wait this long between tracks (0.5s, 500ms, or 0.5 for seconds)")
	fl.BoolVar(&f.numbered, "numbered", false, "start track names with their number (\"01 Title.mp3\")")
	fl.StringVar(&f.kind, "kind", string(library.KindAuto), "`KIND` of layout: "+kindNames())
	fl.StringVar(&f.ffmpeg, "ffmpeg", "", "use the ffmpeg and ffprobe at `LOCATION` (their folder, or the ffmpeg program)")
	return cmd
}

func runAdd(ctx context.Context, sources []string, f addFlags, stdin io.Reader, stdout, stderr io.Writer) error {
	if f.to == "" {
		return errors.New("say which drive to add to, with --to (for example --to /Volumes/JB7STICK, or --to E:\\ on Windows)")
	}
	existing, ok := existingModes[f.existing]
	if !ok {
		return fmt.Errorf("--existing %q: use skip, replace or stop", f.existing)
	}
	kind := library.Kind(f.kind)
	if !slices.Contains(library.Kinds(), kind) {
		return fmt.Errorf("--kind %q: use one of %s", f.kind, kindNames())
	}
	if f.pause < 0 {
		return fmt.Errorf("--pause %s: use 0 or more", f.pause)
	}
	p := device.JB7()
	d, err := addEnv.openDrive(f.to, p)
	if err != nil {
		return driveError(f.to, p, err)
	}
	for _, src := range sources {
		if err := checkFolder(src); err != nil {
			return err
		}
		if within(src, d.Music) || within(d.Music, src) {
			return fmt.Errorf("%s is on the drive you're adding to, or holds its albums: add from your music library instead", src)
		}
	}
	prober, err := startProber(ctx, f.ffmpeg)
	if err != nil {
		return err
	}
	var albums []*library.Album
	for _, src := range sources {
		lib, err := scanFolder(ctx, src, prober, library.Options{Kind: kind}, stderr)
		if err != nil {
			return err
		}
		albums = append(albums, lib.Albums...)
	}
	plan := transfer.Make(albums, p, transfer.Options{Numbered: f.numbered})
	placeOnDrive(d, plan.Items)

	say := func(format string, a ...any) { _, _ = fmt.Fprintf(stdout, format, a...) }
	todo, need, there := showPlan(say, d, plan, existing)
	if existing == drive.Stop && there > 0 {
		return fmt.Errorf("%s already on the drive (--existing stop): nothing was written", plural(there, "album folder is"))
	}
	if len(todo) == 0 {
		say("\nNothing to add.\n")
		return nil
	}
	if uint64(need) > d.Free { //nolint:gosec // sizes are positive
		return fmt.Errorf("not enough space on the drive: the albums need %s, and %s is free", size(need), size(int64(d.Free))) //nolint:gosec // free space fits
	}
	if f.dryRun {
		say("\nDry run: nothing was written. Run again without --dry-run to add them.\n")
		return nil
	}
	if !f.yes {
		if !addEnv.interactive(stdin) {
			return errors.New("add --yes to write without being asked (no one is at the keyboard to say yes)")
		}
		say("\nWrite %s to %s? [y/N] ", plural(len(todo), "album folder"), d.Root)
		answer, err := ask(ctx, stdin)
		if err != nil {
			return err
		}
		if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
			say("Nothing was written.\n")
			return nil
		}
	}
	return write(ctx, say, d, todo, existing, f.pause)
}

// driveError explains why a drive can't be used, and what to do.
func driveError(path string, p device.Profile, err error) error {
	music := strings.Join(p.MusicDir, "/")
	switch {
	case errors.Is(err, drive.ErrNoMusicDir):
		return fmt.Errorf("%s has no %s folder made by the %s.\n"+
			"The %s must make that folder itself: it can't use one a computer made. To get one, plug the\n"+
			"drive into the %s and start USB Functions > Backup Music; once it has started copying the\n"+
			"first album, hold Stop. Then try again", path, music, p.Name, p.Name, p.Name)
	case errors.Is(err, drive.ErrNotFAT):
		return fmt.Errorf("%w.\nThe %s needs a drive formatted as FAT32 (on a Mac, \"MS-DOS (FAT)\")", err, p.Name)
	case errors.Is(err, drive.ErrUnknownFormat):
		return fmt.Errorf("%w.\nThis happens when the drive is shared into a virtual machine, WSL or a Chromebook's Linux.\n"+
			"Run brennan on the computer the drive is plugged into", err)
	case errors.Is(err, drive.ErrInsideMusic):
		return err
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("can't find %s: is the drive plugged in? (On a Mac, drives are in /Volumes; on Windows, use its letter, such as E:\\)", path)
	}
	return fmt.Errorf("can't use %s: %w", path, err)
}

// within: path is dir or inside it (ignoring case, as FAT does).
func within(path, dir string) bool {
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

// ask reads one line from stdin, or stops on Ctrl-C.
func ask(ctx context.Context, stdin io.Reader) (string, error) {
	line := make(chan string, 1)
	go func() {
		answer, _ := bufio.NewReader(stdin).ReadString('\n')
		line <- answer
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case answer := <-line:
		return answer, nil
	}
}

// placeOnDrive points each item at the folder on the drive that already holds
// its album, if any ("Album (2)" when its name was taken before). When the
// folder of that name holds a different album (two untagged albums are both
// "Unknown Artist   Unknown Album"), the item gets a fresh name, so it's neither
// skipped as there already nor written over the other.
func placeOnDrive(d *drive.Drive, items []transfer.Item) {
	taken := make(layout.Taken)
	if entries, err := os.ReadDir(d.Music); err == nil {
		for _, e := range entries {
			taken.Add(e.Name())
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

// showPlan prints what add will do, and returns what it will write, the bytes
// that needs, and how many of the albums are already on the drive.
func showPlan(say func(string, ...any), d *drive.Drive, plan transfer.Plan, existing drive.Existing) ([]transfer.Item, int64, int) {
	say("Drive: %s (%s free)\n", d.Root, size(int64(d.Free))) //nolint:gosec // free space fits
	for _, w := range d.Warnings {
		say("Warning: %s. If the %s doesn't find the albums, see \"If something goes wrong\" in the guide "+
			"\"Add albums to your JB7\".\n", w, d.Profile.Name)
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
		say("\nTo add: %s, %s, %s\n", plural(len(todo), "album folder"), plural(tracks, "track"), size(need))
		for _, it := range todo {
			var notes []string
			if d.Has(it.Album.Dir) {
				notes = append(notes, "replaces the copy on the drive")
			}
			if it.Source.OrderUnknown() && !it.Source.FolderOrder {
				notes = append(notes, "track order guessed: some tracks have no numbers")
			}
			if n := len(it.Left); n > 0 {
				notes = append(notes, fmt.Sprintf("%s left out: %s", plural(n, "track"), it.Left[0].Reason))
			}
			note := ""
			if len(notes) > 0 {
				note = "  (" + strings.Join(notes, "; ") + ")"
			}
			say("  %s  (%s)%s\n", it.Album.Dir, plural(len(it.Album.Files), "track"), note)
		}
	}
	if len(there) > 0 {
		verb := map[drive.Existing]string{drive.Skip: "left as they are", drive.Replace: "replaced",
			drive.Stop: "so nothing will be written"}[existing]
		say("\nAlready on the drive (%s; see --existing):\n", verb)
		for _, dir := range there {
			say("  %s\n", dir)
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

// write adds the albums one after another, reporting each track.
func write(ctx context.Context, say func(string, ...any), d *drive.Drive, todo []transfer.Item,
	existing drive.Existing, pause time.Duration) error {
	start := env.now()
	var added, replaced, skipped, tracks int
	var bytes int64
	for i, it := range todo {
		if ctx.Err() != nil {
			say("Stopped. Albums added before this are complete.\n")
			return ctx.Err()
		}
		say("\n[%d/%d] %s\n", i+1, len(todo), it.Album.Dir)
		res, err := d.WriteAlbum(ctx, it.Album, drive.Options{Existing: existing, Pause: pause,
			Progress: func(p drive.Progress) {
				if p.Copied {
					say("  %d/%d  %s\n", p.Index, p.Total, p.File)
				}
			}})
		if err != nil {
			if errors.Is(err, context.Canceled) {
				say("Stopped: the album being written was removed, and any copy of it already on the drive is as it was.\n" +
					"Albums added before it are complete.\n")
				return err
			}
			if errors.Is(err, drive.ErrExists) {
				return fmt.Errorf("%s is already on the drive (--existing stop)", it.Album.Dir)
			}
			if errors.Is(err, drive.ErrSwap) {
				return fmt.Errorf("couldn't finish adding %s: %w", it.Album.Dir, err)
			}
			return fmt.Errorf("couldn't add %s (the drive is as it was before this album): %w", it.Album.Dir, err)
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
		tracks += len(it.Album.Files)
		bytes += it.Album.Size()
	}
	say("\nDone: %s added", plural(added, "album folder"))
	if replaced > 0 {
		say(", %d replaced", replaced)
	}
	if skipped > 0 {
		say(", %d already there", skipped)
	}
	say(" (%s, %s) in %s.\n", plural(tracks, "track"), size(bytes), duration(env.now().Sub(start)))
	say("Eject the drive before unplugging it. Then, on the %s: USB Functions > Restore Music.\n", d.Profile.Name)
	return nil
}
