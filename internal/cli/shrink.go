package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/shrink"
)

type shrinkFlags struct {
	as, from, bitrate, out, ffmpeg string
	delete, dryRun, yes            bool
	bitrateSet                     bool
}

// shrinkConverter makes and checks copies (encode.Encoder is the real one).
type shrinkConverter interface {
	shrink.Converter
	Check(ctx context.Context, targets []encode.Target) error
}

// shrinkEnv is what shrink touches outside the process, replaceable in tests.
var shrinkEnv = struct {
	converter func(ffmpegPath string, p library.Prober) shrinkConverter
	workers   func() int
}{
	converter: func(ff string, p library.Prober) shrinkConverter {
		return encode.Encoder{FFmpeg: ff, Probe: p, Strict: true}
	},
	workers: encode.Workers,
}

var shrinkTargets = map[string]encode.Format{"flac": encode.FLAC, "aac": encode.AAC, "mp3": encode.MP3}

var shrinkFrom = map[string]shrink.From{"lossless": shrink.FromLossless, "aac": shrink.FromAAC, "all": shrink.FromAll}

func newShrinkCmd() *cobra.Command {
	var f shrinkFlags
	cmd := &cobra.Command{
		Use:   "shrink FOLDER",
		Short: "Make music on your computer take less space",
		Long: "Shrink converts the music in FOLDER, on your computer, to take less space: lossless tracks\n" +
			"(WAV, AIFF, Apple Lossless and others) to FLAC by default, which keeps every bit of the sound in\n" +
			"about 60% of the space of WAV. Or, with --as, to AAC or MP3, which are smaller still but lose a\n" +
			"little. MP3s are never converted again.\n\n" +
			"Each copy is made beside its original (or under --out), checked, and only then given its name.\n" +
			"Originals are kept, unless you add --delete-originals: then each is deleted once its copy has\n" +
			"passed its check. A FLAC copy is checked to hold exactly the same sound.\n\n" +
			"Shrink is for your music library, not a JB7 drive: to change albums on a drive, add them again.",
		Example: "  brennan shrink ~/Music/VinylStudio --dry-run\n" +
			"  brennan shrink ~/Music/VinylStudio --delete-originals\n" +
			"  brennan shrink ~/Music/Music/Media/Music --from all --as aac --out ~/Music/Small",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			f.bitrateSet = cmd.Flags().Changed("bitrate")
			return runShrink(cmd.Context(), args[0], f, cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&f.as, "as", "flac", "what tracks become: `FORMAT` = flac (lossless), aac or mp3")
	fl.StringVar(&f.from, "from", "lossless", "which tracks: `WHICH` = lossless (WAV, AIFF, Apple Lossless…), aac, or all (both)")
	fl.StringVar(&f.bitrate, "bitrate", "", "the `RATE` of AAC or MP3 copies: "+bitrateNames()+" (default 256k for AAC, 320k for MP3)")
	fl.StringVar(&f.out, "out", "", "put the copies in `FOLDER`, in the same folders as the originals, instead of beside them")
	fl.BoolVar(&f.delete, "delete-originals", false, "delete each original once its copy is made and checked")
	fl.BoolVar(&f.dryRun, "dry-run", false, "show what would be converted, and change nothing")
	fl.BoolVarP(&f.yes, "yes", "y", false, "don't ask before converting")
	fl.StringVar(&f.ffmpeg, "ffmpeg", "", "use the ffmpeg and ffprobe at `LOCATION` (their folder, or the ffmpeg program)")
	return cmd
}

// shrinkOptions reads and checks the flags.
func shrinkOptions(dir string, f shrinkFlags) (shrink.Options, error) {
	format, ok := shrinkTargets[cmp.Or(f.as, "flac")]
	if !ok {
		return shrink.Options{}, fmt.Errorf("--as %q: use flac, aac or mp3", f.as)
	}
	from, ok := shrinkFrom[cmp.Or(f.from, "lossless")]
	if !ok {
		return shrink.Options{}, fmt.Errorf("--from %q: use lossless, aac or all", f.from)
	}
	t := encode.Target{Format: format}
	switch {
	case format == encode.FLAC && f.bitrateSet:
		return shrink.Options{}, errors.New("--bitrate is for AAC and MP3: FLAC keeps everything, so it has none")
	case format == encode.FLAC && from == shrink.FromAAC:
		return shrink.Options{}, errors.New("--from aac --as flac: a FLAC of an AAC would be bigger, and sound no better")
	case f.bitrate != "":
		n, err := parseBitrate(f.bitrate)
		if err != nil {
			return shrink.Options{}, err
		}
		t.Bitrate = n
	case format == encode.AAC:
		t.Bitrate = 256
	}
	o := shrink.Options{From: from, Target: t, Delete: f.delete}
	var err error
	if o.Root, err = filepath.Abs(dir); err != nil {
		return o, err
	}
	if f.out != "" {
		if f.delete {
			return o, errors.New("--delete-originals works only with copies beside their originals, not with --out")
		}
		if o.Out, err = filepath.Abs(f.out); err != nil {
			return o, err
		}
		// --out may not exist yet: judged by its nearest folder that does.
		if within(existingParent(o.Out), o.Root) || within(o.Root, o.Out) {
			return o, fmt.Errorf("--out %s: use a folder outside %s, and not holding it", f.out, dir)
		}
	}
	for _, p := range []string{o.Root, existingParent(o.Out)} {
		if onJB7(p) {
			return o, fmt.Errorf("%s is on a JB7 drive. Shrink is for the music on your computer: to change albums on a drive,\n"+
				"add them again with brennan add --as mp3 --existing replace", p)
		}
	}
	return o, nil
}

// onJB7: the path is inside a JB7 drive's hardfi folder, or is a drive holding
// one (as a scan would find it).
func onJB7(p string) bool {
	if p == "" {
		return false
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		p = real // a link to a drive's folder is judged by where it leads
	}
	return throughHardfi(p) || filepath.Clean(library.Root(p)) != filepath.Clean(p)
}

// throughHardfi: the path goes through a folder named hardfi (a JB7 drive's).
func throughHardfi(p string) bool {
	for _, part := range strings.Split(filepath.ToSlash(p), "/") {
		if strings.EqualFold(part, "hardfi") {
			return true
		}
	}
	return false
}

// jb7Albums refuses a scan that found albums in a JB7 drive's hardfi folder:
// a drive whose top folder holds other things too is scanned as it is.
func jb7Albums(albums []*library.Album, advice string) error {
	for _, a := range albums {
		dir := a.Dir
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real
		}
		if throughHardfi(dir) {
			return fmt.Errorf("%s is on a JB7 drive. %s", a.Dir, advice)
		}
	}
	return nil
}

func runShrink(ctx context.Context, dir string, f shrinkFlags, stdin io.Reader, stdout, stderr io.Writer) error {
	if err := checkFolder(dir); err != nil {
		return err
	}
	o, err := shrinkOptions(dir, f)
	if err != nil {
		return err
	}
	prober, tools, err := startProber(ctx, f.ffmpeg)
	if err != nil {
		return err
	}
	lib, err := scanFolder(ctx, dir, prober, library.Options{Kind: library.KindAuto}, stderr)
	if err != nil {
		return err
	}
	if err := jb7Albums(lib.Albums, "Shrink is for the music on your computer: to change albums on a drive,\n"+
		"add them again with brennan add --as mp3 --existing replace"); err != nil {
		return err
	}
	plan := shrink.Make(lib.Albums, o)
	say := func(format string, a ...any) { _, _ = fmt.Fprintf(stdout, format, a...) }
	need := showShrinkPlan(say, plan, o)
	if len(plan.Jobs) == 0 {
		say("\nNothing to convert.\n")
		return nil
	}
	where := cmp.Or(o.Out, o.Root)
	if free, err := addEnv.freeSpace(existingParent(where)); err == nil && uint64(need) > free { //nolint:gosec // sizes are positive
		return fmt.Errorf("not enough space: the copies need about %s at once, and %s is free on the disk holding %s",
			size(need), size(int64(free)), where) //nolint:gosec // free space fits
	}
	if err := checkTool(ctx, tools.FFmpeg); err != nil {
		return err
	}
	conv := shrinkEnv.converter(tools.FFmpeg, prober)
	if err := checkConverter(ctx, conv.Check, []encode.Target{o.Target}, tools.FFmpeg); err != nil {
		return err
	}
	if f.dryRun {
		say("\nDry run: nothing was changed. Run again without --dry-run to convert them.\n")
		return nil
	}
	if !f.yes {
		if !addEnv.interactive(stdin) {
			return errors.New("use --yes to convert without being asked (no one is at the keyboard to say yes)")
		}
		q := fmt.Sprintf("Convert %s? The originals are kept.", plural(converting(plan), "track"))
		if o.Delete {
			q = fmt.Sprintf("Convert %s, and delete each original once its copy is checked?", plural(converting(plan), "track"))
			if n := len(plan.Jobs) - converting(plan); n > 0 {
				q = fmt.Sprintf("Convert %s, check %s already made, and delete each original once its copy is checked?",
					plural(converting(plan), "track"), copies(n))
			}
		}
		say("\n%s [y/N] ", q)
		answer, err := newLines(stdin).ask(ctx)
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
			say("Nothing was changed.\n")
			return nil
		}
	}
	return runShrinkJobs(ctx, say, conv, plan, o)
}

// converting counts the jobs that make a copy (not those checking one).
func converting(p shrink.Plan) int {
	n := 0
	for _, j := range p.Jobs {
		if !j.Verify {
			n++
		}
	}
	return n
}

// existingParent is path, or its nearest folder that exists (--out may not yet).
func existingParent(path string) string {
	for {
		if _, err := os.Stat(path); err == nil {
			return path
		}
		up := filepath.Dir(path)
		if up == path {
			return path
		}
		path = up
	}
}

// checkConverter tries the ffmpeg on each target before anything is written.
func checkConverter(ctx context.Context, check func(context.Context, []encode.Target) error, ts []encode.Target, ff string) error {
	if err := check(ctx, ts); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w.\nThe ffmpeg used is %s. Use the ffmpeg that comes with Brennan Toolkit (keep it in the same\n"+
			"folder as brennan), or give a newer one (version 5.1 or later, with LAME) with --ffmpeg", err, ff)
	}
	return nil
}

// showShrinkPlan lists what a run will do, album by album, and returns the
// space the copies need at once: all of them, or with --delete-originals, as
// many as are made at a time.
func showShrinkPlan(say func(string, ...any), p shrink.Plan, o shrink.Options) int64 {
	where := "beside the originals"
	if o.Out != "" {
		where = "in " + o.Out
	}
	keep := "the originals are kept"
	if o.Delete {
		keep = "each original is deleted once its copy is checked"
	}
	say("Shrinking %s: %s tracks to %s, %s; %s.\n", o.Root, map[shrink.From]string{
		shrink.FromLossless: "lossless", shrink.FromAAC: "AAC", shrink.FromAll: "lossless and AAC"}[o.From], o.Target, where, keep)
	if o.Out == "" && slices.ContainsFunc(p.Jobs, func(j shrink.Job) bool { return musicAppFolder(j.Album.Dir) }) {
		say("\nThis looks like the Music app's (or iTunes's) own folder. The Music app won't see the copies (and\n" +
			"can't play FLAC), and tracks whose originals are deleted will show as missing there. Not sure? Use\n" +
			"--out to make a separate, smaller copy, and leave this folder as it is.\n")
	}
	type row struct {
		name          string
		tracks, check int
		from          []string
		was, will     int64
	}
	var rows []*row
	byAlbum := map[*library.Album]*row{}
	var was, will int64
	var sizes []int64
	for _, j := range p.Jobs {
		r := byAlbum[j.Album]
		if r == nil {
			r = &row{name: albumName(j.Album, o.Root)}
			byAlbum[j.Album] = r
			rows = append(rows, r)
		}
		if j.Verify {
			r.check++
			continue
		}
		r.tracks++
		if c := formatName(j.Track); !slices.Contains(r.from, c) {
			r.from = append(r.from, c)
		}
		r.was += j.Track.Size
		r.will += j.Estimate
		was += j.Track.Size
		will += j.Estimate
		sizes = append(sizes, j.Estimate)
	}
	if len(rows) > 0 {
		say("\nTo convert:\n")
		var b strings.Builder
		tb := newTable(&b, "Album", "Tracks", "From", "Now", "As "+o.Target.String())
		for _, r := range rows {
			tracks, from, now, as := count(r.tracks), strings.Join(r.from, ", "), size(r.was), "about "+size(r.will)
			if r.tracks == 0 {
				tracks, from, now, as = "-", "", "", ""
			}
			if r.check > 0 {
				as = strings.TrimPrefix(as+"; ", "; ") + copies(r.check) + " already made, to check"
			}
			tb.row(r.name, tracks, from, now, as)
		}
		tb.flush()
		_ = writeTrimmed(sayWriter(say), b.String())
		if n := converting(p); n > 0 {
			say("Total: %s, %s now, about %s as %s.\n", plural(n, "track"), size(was), size(will), o.Target)
		}
	}
	if len(p.Done) > 0 {
		say("\nAlready converted: %s (the copy is there; left as %s).\n", plural(len(p.Done), "track"),
			map[bool]string{true: "they are, originals and all", false: "they are"}[o.Delete])
	}
	if len(p.Left) > 0 {
		say("\nLeft out:\n")
		for _, l := range p.Left {
			say("  %s: %s\n", rel(o.Root, l.Path), l.Reason)
		}
	}
	if !o.Delete {
		return will
	}
	slices.Sort(sizes)
	slices.Reverse(sizes)
	var need int64
	for _, s := range sizes[:min(len(sizes), shrinkEnv.workers())] {
		need += s
	}
	return need
}

// musicAppFolder: the path is in the Music app's or iTunes's own media folder
// (…/Music/Media…/ or …/iTunes Media/), whose tracks the app keeps a list of.
func musicAppFolder(p string) bool {
	parts := strings.Split(filepath.ToSlash(p), "/")
	for i, part := range parts {
		media := strings.EqualFold(part, "Media") || strings.EqualFold(part, "Media.localized") //nolint:misspell // macOS names the folder so
		if strings.EqualFold(part, "iTunes Media") ||
			media && i > 0 && (strings.EqualFold(parts[i-1], "Music") || strings.EqualFold(parts[i-1], "Apple Music")) {
			return true
		}
	}
	return false
}

// copies is "1 copy", "2 copies".
func copies(n int) string {
	if n == 1 {
		return "1 copy"
	}
	return fmt.Sprintf("%d copies", n)
}

// formatName is a track's format, briefly: "WAV", "AIFF", "Apple Lossless (ALAC)".
func formatName(t *library.Track) string {
	if strings.HasPrefix(t.Info.Codec, "pcm_") {
		switch strings.ToLower(filepath.Ext(t.Name)) {
		case ".aif", ".aiff":
			return "AIFF"
		case ".wav", ".wave":
			return "WAV"
		}
	}
	return codecName(t.Info.Codec, false)
}

// sayWriter lets writeTrimmed write through say.
type sayWriter func(string, ...any)

func (s sayWriter) Write(b []byte) (int, error) { s("%s", b); return len(b), nil }

// albumName is an album as the user knows it: its folder under the root,
// shortened from the left to fit a table.
func albumName(a *library.Album, root string) string {
	name := rel(root, a.Dir)
	if name == "." {
		name = filepath.Base(a.Dir)
	}
	if r := []rune(name); len(r) > 48 {
		name = "…" + string(r[len(r)-47:])
	}
	return name
}

func rel(root, path string) string {
	if r, err := filepath.Rel(root, path); err == nil && !strings.HasPrefix(r, "..") {
		return r
	}
	return path
}

// runShrinkJobs converts, reporting each track as it's done, and sums up.
func runShrinkJobs(ctx context.Context, say func(string, ...any), conv shrinkConverter, p shrink.Plan, o shrink.Options) error {
	start := time.Now()
	say("\n")
	n := len(p.Jobs)
	var made, checked, failed, deleted, undeleted, finished int
	var was, now int64
	shrink.Run(ctx, conv, p.Jobs, o, shrinkEnv.workers(), func(i int, r shrink.Result) {
		j := p.Jobs[i]
		name := rel(o.Root, j.Track.Path)
		finished++
		switch {
		case errors.Is(r.Err, context.Canceled) && ctx.Err() != nil:
			return // said once, below
		case errors.Is(r.Err, shrink.ErrNotDeleted):
			// The copy is made and checked; only the delete failed.
			undeleted++
			if !j.Verify {
				made++
				was += j.Track.Size
				now += r.Size
			}
			say("  %s: %v\n", name, r.Err)
			return
		case r.Err != nil && j.Verify:
			failed++
			say("  couldn't check %s: %v\n    Its original is kept. To make a new copy, move or delete %s and run again.\n",
				name, r.Err, filepath.Base(j.Out))
			return
		case r.Err != nil:
			failed++
			say("  couldn't convert %s: %v\n", name, r.Err)
			return
		case j.Verify:
			checked++
			say("  checked %d/%d  %s (its copy was there; original deleted)\n", finished, n, name)
		default:
			made++
			was += j.Track.Size
			now += r.Size
			say("  converted %d/%d  %s\n", finished, n, name)
		}
		if r.Deleted {
			deleted++
		}
	})
	took := time.Since(start).Round(time.Second)
	if ctx.Err() != nil {
		say("\nStopped: %s converted before you stopped. Run the same command again to go on: tracks already\n"+
			"converted are skipped.\n", plural(made, "track"))
		return ctx.Err()
	}
	var done []string
	if made > 0 || checked == 0 && failed == 0 {
		done = append(done, fmt.Sprintf("%s converted (%s → %s)", plural(made, "track"), size(was), size(now)))
	}
	if checked > 0 {
		done = append(done, copies(checked)+" checked")
	}
	if len(done) == 0 {
		done = append(done, "nothing converted")
	}
	say("\nDone: %s in %s.\n", strings.Join(done, ", "), duration(took))
	switch {
	case o.Delete:
		say("%s deleted.\n", plural(deleted, "original"))
	case made == 0:
	case o.Target.Format == encode.FLAC:
		say("The originals are kept. Once you're happy with the copies, run the same command with\n" +
			"--delete-originals to delete each original whose FLAC is there (each is checked first).\n")
	default:
		say("The originals are kept: delete them yourself once you're happy with the copies.\n")
	}
	var problems []string
	if failed > 0 {
		problems = append(problems, plural(failed, "track")+" couldn't be converted or checked; "+
			map[bool]string{true: "its original is", false: "their originals are"}[failed == 1]+" as before")
	}
	if undeleted > 0 {
		problems = append(problems, plural(undeleted, "original")+" couldn't be deleted, though their copies are made and checked")
	}
	if len(problems) > 0 {
		return fmt.Errorf("%s (see above)", strings.Join(problems, "; "))
	}
	return nil
}
