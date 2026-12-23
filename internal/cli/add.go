package cli

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/drive"
	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/idfile"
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
	as       string
	bitrate  string
	idFiles  string
	eject    bool
	suffix   string
	// bitrateSet: --bitrate was given, not left at its default.
	bitrateSet bool
}

// addEnv is what add touches outside the process, replaceable in tests.
var addEnv = struct {
	openDrive func(path string, p device.Profile) (*drive.Drive, error)
	// interactive: stdin is a terminal, so add can ask before writing.
	interactive func(io.Reader) bool
	// converter converts with ffmpeg, checking results with the prober.
	converter func(ffmpegPath string, p library.Prober) converter
	// staging makes a folder on the computer for an album's converted files.
	staging func() (string, error)
	// freeSpace is the space free on the disk holding path.
	freeSpace func(path string) (uint64, error)
	// eject ejects a drive (add --eject, brennan eject).
	eject func(ctx context.Context, d *drive.Drive) error
	// driveFree is the space free on the drive, read again once it's locked.
	driveFree func(d *drive.Drive) (uint64, error)
	// lock keeps other runs off the drive until unlock.
	lock func(d *drive.Drive) (unlock func(), err error)
}{
	openDrive: drive.Open,
	lock:      (*drive.Drive).Lock,
	driveFree: func(d *drive.Drive) (uint64, error) { return drive.FreeSpace(d.Music) },
	eject:     drive.Ejector{}.Eject,
	converter: func(ff string, p library.Prober) converter { return encode.Encoder{FFmpeg: ff, Probe: p} },
	staging:   newStaging,
	freeSpace: drive.FreeSpace,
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

// converter converts files (encode.Encoder is the real one).
type converter interface {
	All(ctx context.Context, jobs []encode.Job, workers int, done func(i int, size int64)) ([]int64, error)
	Check(ctx context.Context, targets []encode.Target) error
}

// stagingPrefix names the temporary folders converted files are made in.
const stagingPrefix = "brennan-converting-"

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

var asModes = map[string]transfer.As{"auto": transfer.AsAuto, "mp3": transfer.AsMP3, "wav": transfer.AsWAV}

// parseBitrate reads --bitrate: "320k" or "320".
func parseBitrate(s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSuffix(strings.ToLower(s), "k"))
	if err != nil || !slices.Contains(encode.Bitrates, n) {
		return 0, fmt.Errorf("--bitrate %q: use one of %s", s, bitrateNames())
	}
	return n, nil
}

func bitrateNames() string {
	names := make([]string, len(encode.Bitrates))
	for i, n := range encode.Bitrates {
		names[i] = strconv.Itoa(n) + "k"
	}
	return strings.Join(names, ", ")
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
			"MP3s and CD-quality WAVs are copied as they are. Everything else (FLAC, Apple Lossless, AAC and\n" +
			"others) is converted on the way, to MP3 320k unless --as or --bitrate say otherwise. The music\n" +
			"on your computer is never changed.\n\n" +
			"Add shows what it will do and asks before writing anything. Then use the JB7's\n" +
			"Restore Music to load the albums.",
		Example: "  brennan add ~/Music/VinylStudio --to /Volumes/JB7STICK --dry-run\n" +
			"  brennan add ~/Music/VinylStudio/\"Dido   No Angel\" --to /Volumes/JB7STICK\n" +
			"      (Windows: brennan add \"C:\\Users\\sam\\Music\\Dido   No Angel\" --to E:\\)",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			f.bitrateSet = cmd.Flags().Changed("bitrate")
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
	fl.StringVar(&f.as, "as", "auto", "what tracks become: `FORMAT` = auto (MP3s and CD-quality WAVs as they are, tagged WAVs rewritten, "+
		"the rest MP3), mp3 (everything MP3) or wav (MP3s and CD-quality WAVs as they are, the rest CD-quality WAV)")
	fl.StringVar(&f.bitrate, "bitrate", "320k", "the `RATE` of converted MP3s: "+bitrateNames())
	fl.StringVar(&f.suffix, "suffix", "", "add `TEXT` in square brackets to the end of each album folder's name, such as "+
		"\"[DL]\" for downloads (albums whose source folder name already ends in [...] keep theirs)")
	fl.BoolVar(&f.eject, "eject", false, "eject the drive when the albums are added, so it can be unplugged")
	fl.StringVar(&f.idFiles, "id-files", "tags", "where each album's id file comes from: `SOURCE` = tags, musicbrainz or none "+
		"(with tags or musicbrainz, an id file already in the album's folder is used)")
	return cmd
}

func runAdd(ctx context.Context, sources []string, f addFlags, stdin io.Reader, stdout, stderr io.Writer) error {
	if f.to == "" {
		return errors.New("say which drive to add to, with --to (for example --to /Volumes/JB7STICK, or --to E:\\ on Windows)")
	}
	f.existing = cmp.Or(f.existing, "skip")
	f.kind = cmp.Or(f.kind, string(library.KindAuto))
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
	f.as = cmp.Or(f.as, "auto")
	f.bitrate = cmp.Or(f.bitrate, "320k")
	as, ok := asModes[f.as]
	if !ok {
		return fmt.Errorf("--as %q: use auto, mp3 or wav", f.as)
	}
	bitrate, err := parseBitrate(f.bitrate)
	if err != nil {
		return err
	}
	f.idFiles = cmp.Or(f.idFiles, "tags")
	if f.idFiles != "tags" && f.idFiles != "musicbrainz" && f.idFiles != "none" {
		return fmt.Errorf("--id-files %q: use tags, musicbrainz or none", f.idFiles)
	}
	if f.bitrateSet && as == transfer.AsWAV {
		return errors.New("--bitrate is for MP3s: with --as wav, tracks are converted to CD-quality WAV")
	}
	p := device.JB7()
	suffix, err := folderSuffix(p, f.suffix)
	if err != nil {
		return err
	}
	d, err := addEnv.openDrive(f.to, p)
	if err != nil {
		return driveError(f.to, p, err)
	}
	if !f.dryRun {
		unlock, err := lockDrive(stderr, d)
		if err != nil {
			return err
		}
		defer unlock()
		if free, err := addEnv.driveFree(d); err == nil {
			d.Free = free // another run may have written since the drive was opened
		}
	}
	for _, src := range sources {
		if err := checkFolder(src); err != nil {
			return err
		}
		if within(src, d.Music) || within(d.Music, src) {
			return fmt.Errorf("%s is on the drive you're adding to, or holds its albums: add from your music library instead", src)
		}
	}
	prober, tools, err := startProber(ctx, f.ffmpeg)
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
	plan := transfer.Make(albums, p, transfer.Options{Numbered: f.numbered, As: as, Bitrate: bitrate,
		NoInfo: f.idFiles == "none", Suffix: suffix})
	placeOnDrive(d, plan.Items)

	say := func(format string, a ...any) { _, _ = fmt.Fprintf(stdout, format, a...) }
	todo, need, there := showPlan(say, d, plan, existing)
	if existing == drive.Stop && there > 0 {
		return fmt.Errorf("%s already on the drive (--existing stop): nothing was written", plural(there, "album folder is"))
	}
	if len(todo) == 0 {
		say("\nNothing to add.\n")
		if f.eject && !f.dryRun {
			tidy(say, d, true)
			return ejectDrive(ctx, say, d)
		}
		return nil
	}
	if uint64(need) > d.Free { //nolint:gosec // sizes are positive
		return fmt.Errorf("not enough space on the drive: the albums need %s%s, and %s is free",
			about(todo), size(need), size(int64(d.Free))) //nolint:gosec // free space fits
	}
	var conv converter
	if converts(todo) > 0 {
		if err := checkTool(ctx, tools.FFmpeg); err != nil {
			return err
		}
		conv = addEnv.converter(tools.FFmpeg, prober)
		if err := checkConverter(ctx, conv.Check, targets(todo), tools.FFmpeg); err != nil {
			return err
		}
	}
	if f.dryRun {
		if f.idFiles == "musicbrainz" {
			say("\nThe albums' id files are looked up on MusicBrainz when they're added.")
		}
		if f.eject {
			say("\nA dry run doesn't eject the drive.")
		}
		say("\nDry run: nothing was written. Run again without --dry-run to add them.\n")
		return nil
	}
	in := newLines(stdin)
	if !f.yes {
		if !addEnv.interactive(stdin) {
			return errors.New("add --yes to write without being asked (no one is at the keyboard to say yes)")
		}
		say("\nWrite %s to %s? [y/N] ", plural(len(todo), "album folder"), d.Root)
		answer, err := in.ask(ctx)
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
			say("Nothing was written.\n")
			return nil
		}
	}
	if f.idFiles == "musicbrainz" {
		var asker idfile.Asker // --yes: no questions, so albums without a clear match keep their tags
		if !f.yes && addEnv.interactive(stdin) {
			asker = prompter{ctx, say, in}
		}
		say("\n")
		if err := lookUpIDFiles(ctx, say, idfileEnv.finder(), asker, p, plan.Items, todo); err != nil {
			return err
		}
	}
	n, err := write(ctx, say, d, todo, existing, f.pause, conv)
	var skipped notConverted
	eject := f.eject && (err == nil || errors.As(err, &skipped)) // the drive is complete
	tidy(say, d, eject)
	restore := func() {
		if n > 0 {
			say("Then, on the %s: USB Functions > Restore Music.\n", d.Profile.Name)
		}
	}
	switch {
	case eject:
		if err := ejectDrive(ctx, say, d); err != nil {
			restore()
			return err
		}
		restore()
	case f.eject:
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

// maxListed is how many things tidy lists that it couldn't remove: a drive
// gone read-only after an error would otherwise list every one.
const maxListed = 5

// folderSuffix is --suffix as it goes on folder names: in square brackets
// ("DL" becomes "[DL]"), so it's read back as a suffix, not as part of the
// album's title or a disc number ("CD3"). "" for none.
func folderSuffix(p device.Profile, text string) (string, error) {
	inner := strings.TrimSpace(strings.NewReplacer("[", " ", "]", " ").Replace(text))
	if inner == "" {
		return "", nil
	}
	if p.AlbumDir(device.Album{Artist: "A", Title: "B", Suffix: inner}) == p.AlbumDir(device.Album{Artist: "A", Title: "B"}) {
		return "", fmt.Errorf("--suffix %q: has nothing the %s can show in a folder name: use plain letters (A to Z) or digits",
			text, p.Name)
	}
	s := strings.TrimSpace(text)
	if !bracketed.MatchString(s) {
		s = "[" + inner + "]"
	}
	return s, nil
}

var bracketed = regexp.MustCompile(`^(?:\[[^\[\]]*\]\s*)+$`)

// lockDrive keeps other runs off the drive. A lock that can't be made is a
// warning, not an error: it's a guard against two runs at once, nothing more.
func lockDrive(stderr io.Writer, d *drive.Drive) (unlock func(), err error) {
	unlock, err = addEnv.lock(d)
	switch {
	case errors.Is(err, drive.ErrBusy):
		return nil, err
	case err != nil:
		_, _ = fmt.Fprintf(stderr, "Warning: %v. Going on without it: don't add to or eject this drive from anywhere else meanwhile.\n", err)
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
			plural(n, "hidden item"))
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
			"empty the Trash, and eject it.\n", plural(c.TrashFiles, "deleted file"))
	case c.TrashFiles > 0:
		say("The drive's Trash holds %s, taking up space on it: empty the Trash before ejecting to free it.\n",
			plural(c.TrashFiles, "deleted file"))
	}
}

// ejectDrive ejects the drive, saying so.
func ejectDrive(ctx context.Context, say func(string, ...any), d *drive.Drive) error {
	say("Ejecting %s...\n", d.Root)
	if err := addEnv.eject(ctx, d); err != nil {
		return fmt.Errorf("couldn't eject %s: %w. Close any window or program using it and try again, "+
			"or eject it the usual way", d.Root, err)
	}
	say("Ejected: you can unplug the drive.\n")
	return nil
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
			parts[i] = fmt.Sprintf("%s%s to %s", plural(count[t], "track"), verb, t)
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

// lines reads answers from stdin one line at a time, for any number of
// questions, and stops waiting on Ctrl-C.
type lines struct {
	once sync.Once
	in   io.Reader
	c    chan string
}

func newLines(stdin io.Reader) *lines { return &lines{in: stdin, c: make(chan string)} }

// ask reads the next line; at the end of the input, "" and io.EOF.
func (l *lines) ask(ctx context.Context) (string, error) {
	l.once.Do(func() {
		go func() {
			r := bufio.NewReader(l.in)
			for {
				s, err := r.ReadString('\n')
				if s != "" {
					l.c <- s
				}
				if err != nil {
					close(l.c)
					return
				}
			}
		}()
	})
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case s, ok := <-l.c:
		if !ok {
			return "", io.EOF
		}
		return s, nil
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
		say("\nTo add: %s, %s, %s%s\n", plural(len(todo), "album folder"), plural(tracks, "track"), about(todo), size(need))
		for _, it := range todo {
			var notes []string
			if d.Has(it.Album.Dir) {
				notes = append(notes, "replaces the copy on the drive")
			}
			if len(it.Convert) > 0 {
				notes = append(notes, convertNote(it))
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

// write adds the albums one after another, reporting each track, and returns
// how many it added or replaced. While one album is written, the next is
// converted (D37). An album
// whose tracks can't be converted is passed over (nothing of it is written),
// and the rest go on; the error at the end lists how many. A problem writing
// to the drive stops the run.
func write(ctx context.Context, say func(string, ...any), d *drive.Drive, todo []transfer.Item,
	existing drive.Existing, pause time.Duration, conv converter) (int, error) {
	start := env.now()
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
		if err == nil && i+1 < len(todo) && len(todo[i+1].Convert) > 0 {
			next = prepare(ctx, conv, todo[i+1])
		}
		res, err := addOne(ctx, say, d, album, stage, err, existing, pause, int64(d.Free)-written) //nolint:gosec // free space fits
		var convErr *convertError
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
			failed = append(failed, it.Album.Dir)
			continue
		case errors.Is(err, drive.ErrExists):
			return added + replaced, fmt.Errorf("%s is already on the drive (--existing stop)", it.Album.Dir)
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
	say("\nDone: %s added", plural(added, "album folder"))
	if replaced > 0 {
		say(", %d replaced", replaced)
	}
	if skipped > 0 {
		say(", %d already there", skipped)
	}
	say(" (%s, %s) in %s.\n", plural(tracks, "track"), size(written), duration(env.now().Sub(start)))
	if len(failed) > 0 {
		say("Not added, because a track couldn't be converted (see above):\n")
		for _, dir := range failed {
			say("  %s\n", dir)
		}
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
	return plural(int(n), "album folder") + " couldn't be converted"
}

// convertError is an album whose tracks couldn't be converted: nothing of it
// was written, and the next album can still go.
type convertError struct{ err error }

func (e *convertError) Error() string { return e.err.Error() }
func (e *convertError) Unwrap() error { return e.err }

// addOne writes an album, converted (into stage, removed afterwards) unless
// convErr says it couldn't be.
func addOne(ctx context.Context, say func(string, ...any), d *drive.Drive, album drive.Album, stage string, convErr error,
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
		return 0, fmt.Errorf("not enough space on the drive once converted: it needs %s, and %s is left", size(need), size(free))
	}
	res, err := d.WriteAlbum(ctx, album, drive.Options{Existing: existing, Pause: pause,
		Progress: func(p drive.Progress) {
			if p.Copied {
				say("  %d/%d  %s\n", p.Index, p.Total, p.File)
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
func prepare(ctx context.Context, conv converter, it transfer.Item) *preparing {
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
func convert(ctx context.Context, say func(string, ...any), conv converter, it transfer.Item) (drive.Album, string, error) {
	if len(it.Convert) == 0 {
		return it.Album, "", nil
	}
	stage, err := addEnv.staging()
	if err != nil {
		return drive.Album{}, "", fmt.Errorf("can't make a folder to convert in: %w", err)
	}
	var need int64
	for _, c := range it.Convert {
		need += it.Album.Files[c.File].Size
	}
	if free, err := addEnv.freeSpace(stage); err == nil && uint64(need) > free { //nolint:gosec // sizes are positive
		_ = os.RemoveAll(stage)
		return drive.Album{}, "", fmt.Errorf("the temporary folder %s has %s free, and converting this album needs about %s: "+
			"free some space on your computer, or set TMPDIR (TEMP on Windows) to a folder on a disk with more",
			filepath.Dir(stage), size(int64(free)), size(need)) //nolint:gosec // free space fits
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
	album := it.Album
	album.Files = slices.Clone(it.Album.Files)
	for i, c := range it.Convert {
		album.Files[c.File].Source = jobs[i].Out
		album.Files[c.File].Size = sizes[i]
	}
	return album, stage, nil
}
