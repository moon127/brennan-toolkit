package cli

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/drive"
	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/pipeline"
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
	device   string
	// bitrateSet: --bitrate was given, not left at its default; and so on.
	bitrateSet, asSet, pauseSet, idFilesSet bool
}

// addEnv is what add touches outside the process (besides pipeline.Env),
// replaceable in tests.
var addEnv = struct {
	// interactive: stdin is a terminal, so add can ask before writing.
	interactive func(io.Reader) bool
}{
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

var asModes = map[string]transfer.As{"auto": transfer.AsAuto, "best": transfer.AsBest, "mp3": transfer.AsMP3, "wav": transfer.AsWAV}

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
		Short: "Add albums to a JB7 drive in play order, or to a B2, B3, B3+ or BB1 drive",
		Long: "Add copies the albums in each FOLDER onto a JB7 drive: a USB drive the JB7 has backed up to,\n" +
			"so it already holds the JB7's own hardfi/music folder. Each album is written whole, one track\n" +
			"at a time in play order, because the JB7 plays tracks in the order they were written.\n\n" +
			"MP3s and CD-quality WAVs are copied as they are. Everything else (FLAC, Apple Lossless, AAC and\n" +
			"others) is converted on the way, to MP3 320k unless --as or --bitrate say otherwise. The music\n" +
			"on your computer is never changed.\n\n" +
			"Add shows what it will do and asks before writing anything. Then use the JB7's\n" +
			"Restore Music to load the albums.\n\n" +
			"For a Brennan B2, B3, B3+ or BB1, add --device b2 (tested on the BB1). The\n" +
			"albums go in b2Export/music/Artist/Album, made on the drive if needed, as \"01 Title\" files; FLAC,\n" +
			"M4A, MP3 and CD-quality WAV are copied as they are, and other lossless tracks become FLAC. Then\n" +
			"use the player's import from USB. To write straight to the player over the network instead, turn on\n" +
			"its NAS mode, connect to its music share, and give --device b2-share with --to the share; then use\n" +
			"the player's Scan Disk.",
		Example: "  brennan add ~/Music/VinylStudio --to /Volumes/JB7STICK --dry-run\n" +
			"  brennan add ~/Music/iTunes --to /Volumes/B2STICK --device b2\n" +
			"  brennan add ~/Music/iTunes --to /Volumes/music --device b2-share\n" +
			"  brennan add ~/Music/VinylStudio/\"Dido   No Angel\" --to /Volumes/JB7STICK\n" +
			"      (Windows: brennan add \"C:\\Users\\sam\\Music\\Dido   No Angel\" --to E:\\)",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			fl := cmd.Flags()
			f.bitrateSet, f.asSet, f.pauseSet, f.idFilesSet = fl.Changed("bitrate"), fl.Changed("as"), fl.Changed("pause"), fl.Changed("id-files")
			return runAdd(cmd.Context(), args, f, cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&f.to, "to", "", "the player's `DRIVE` (its top folder; for a JB7, or its hardfi or hardfi/music folder)")
	fl.StringVar(&f.device, "device", "jb7", deviceHelp)
	fl.BoolVar(&f.dryRun, "dry-run", false, "show what would be added, and change nothing")
	fl.BoolVarP(&f.yes, "yes", "y", false, "don't ask before writing")
	fl.StringVar(&f.existing, "existing", "skip", "for an album already on the drive: `WHAT` = skip, replace (write it again, then put it in the old copy's place) or stop (write nothing)")
	f.pause = 500 * time.Millisecond
	fl.Var((*pause)(&f.pause), "pause", "wait this long between tracks (0.5s, 500ms, or 0.5 for seconds)")
	fl.BoolVar(&f.numbered, "numbered", false, "start track names with their number (\"01 Title.mp3\")")
	fl.StringVar(&f.kind, "kind", string(library.KindAuto), "`KIND` of layout: "+kindNames())
	fl.StringVar(&f.ffmpeg, "ffmpeg", "", "use the ffmpeg and ffprobe at `LOCATION` (their folder, or the ffmpeg program)")
	fl.StringVar(&f.as, "as", "auto", "what tracks become: `FORMAT` = auto (MP3s and CD-quality WAVs as they are, tagged WAVs rewritten, "+
		"the rest MP3), best (as auto, but lossless tracks such as FLAC become CD-quality WAV), "+
		"mp3 (everything MP3) or wav (MP3s and CD-quality WAVs as they are, the rest CD-quality WAV). "+
		"With --device b2 the default is best, and FLAC and M4A are kept as they are too, with other lossless tracks becoming FLAC")
	fl.StringVar(&f.bitrate, "bitrate", "320k", "the `RATE` of converted MP3s: "+bitrateNames())
	fl.StringVar(&f.suffix, "suffix", "", "add `TEXT` in square brackets to the end of each album folder's name, such as "+
		"\"[DL]\" for downloads (albums whose source folder name already ends in [...] keep theirs)")
	fl.BoolVar(&f.eject, "eject", false, "eject the drive when the albums are added, so it can be unplugged")
	fl.StringVar(&f.idFiles, "id-files", "tags", "on Linux only (from macOS or Windows no id file is written): where each album's id file comes from: `SOURCE` = tags, musicbrainz or none "+
		"(with tags or musicbrainz, an id file already in the album's folder is used)")
	return cmd
}

// deviceHelp is --device's help.
const deviceHelp = "the `PLAYER` the drive is for: jb7, or b2 for a B2, B3, B3+ or BB1 (tested on the BB1), " +
	"or b2-share to write to one of those over the network, through its NAS share"

// deviceFlag is --device's player: jb7 when empty; b3, b3+ and bb1 are b2's.
func deviceFlag(s string) (device.Profile, error) {
	switch id := strings.ToLower(strings.TrimSpace(cmp.Or(s, "jb7"))); id {
	case "b3", "b3+", "bb1":
		return device.B2(), nil
	default:
		if p, ok := device.ByID(id); ok {
			return p, nil
		}
	}
	return device.Profile{}, fmt.Errorf("--device %q: use jb7, b2 for a B2, B3, B3+ or BB1, or b2-share for one of those over the network", s)
}

func runAdd(ctx context.Context, sources []string, f addFlags, stdin io.Reader, stdout, stderr io.Writer) error {
	if f.to == "" {
		return errors.New("say which drive to add to, with --to (for example --to /Volumes/JB7STICK, or --to E:\\ on Windows)")
	}
	p, err := deviceFlag(f.device)
	if err != nil {
		return err
	}
	if !p.Paced && f.pauseSet {
		return fmt.Errorf("--pause is for the JB7: the %s plays tracks in the order of their names, so none is needed", p.Name)
	}
	if p.Share && f.eject {
		return errors.New("--eject is for a USB drive: a network share isn't ejected (run Scan Disk on the player instead)")
	}
	if p.IDFile == "" && f.idFilesSet {
		return fmt.Errorf("--id-files is for the JB7: the %s takes its names from the folders and files", p.Name)
	}
	if p.Lossless == "flac" && !f.asSet { // a player that plays FLAC: keep lossless tracks lossless
		f.as = "best"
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
		return fmt.Errorf("--as %q: use auto, best, mp3 or wav", f.as)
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
	suffix, err := folderSuffix(p, f.suffix)
	if err != nil {
		return err
	}
	warn := func(format string, a ...any) { _, _ = fmt.Fprintf(stderr, format, a...) }
	session, err := pipeline.Open(f.to, p, !f.dryRun, warn)
	if err != nil {
		return err
	}
	defer session.Close()
	for _, src := range sources {
		if err := checkFolder(src); err != nil {
			return err
		}
		if session.Holds(src) {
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
	say := func(format string, a ...any) { _, _ = fmt.Fprintf(stdout, format, a...) }
	in := newLines(stdin)
	ui := pipeline.UI{Say: say}
	if !f.yes {
		ui.Confirm = confirmer(stdin, say, in, "add --yes to write without being asked")
	}
	o := pipeline.AddOptions{
		Plan:     transfer.Options{Numbered: f.numbered, As: as, Bitrate: bitrate, Suffix: suffix},
		Existing: existing, Pause: f.pause, IDFiles: pipeline.IDFiles(f.idFiles), Eject: f.eject, DryRun: f.dryRun,
		FFmpeg: tools.FFmpeg, Prober: prober,
	}
	if o.IDFiles == pipeline.IDFromMusicBrainz {
		o.MusicBrainz = idfileEnv.finder()
		if !f.yes && addEnv.interactive(stdin) {
			ui.Asker = prompter{ctx, say, in} // with --yes, albums without a clear match keep their tags
		}
	}
	return session.Add(ctx, albums, o, ui)
}

// folderSuffix is --suffix as it goes on folder names (see pipeline.FolderSuffix).
func folderSuffix(p device.Profile, text string) (string, error) {
	s, err := pipeline.FolderSuffix(p, text)
	if err != nil {
		return "", fmt.Errorf("--suffix %q: %w", text, err)
	}
	return s, nil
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

// confirmer asks a question at the keyboard, wanting y or yes; with no one
// at the keyboard, it fails with noOne.
func confirmer(stdin io.Reader, say func(string, ...any), in *lines, noOne string) func(context.Context, string) (bool, error) {
	return func(ctx context.Context, question string) (bool, error) {
		if !addEnv.interactive(stdin) {
			return false, errors.New(noOne + " (no one is at the keyboard to say yes)")
		}
		say("\n%s [y/N] ", question)
		answer, err := in.ask(ctx)
		if err != nil && !errors.Is(err, io.EOF) {
			return false, err
		}
		a := strings.ToLower(strings.TrimSpace(answer))
		return a == "y" || a == "yes", nil
	}
}
