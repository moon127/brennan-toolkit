package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/pipeline"
	"github.com/moon127/brennan-toolkit/internal/shrink"
)

type shrinkFlags struct {
	as, from, bitrate, out, ffmpeg string
	delete, dryRun, yes, copyRest  bool
	bitrateSet                     bool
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
			"With --out and --copy-the-rest, the tracks not converted (such as AAC and MP3) and the album\n" +
			"folders' other files (such as cover pictures) are copied there as they are, each checked byte\n" +
			"for byte: a complete new copy of the library, the originals left as they were.\n\n" +
			"Shrink is for your music library, not a player's drive: to change albums on a drive, add them again.",
		Example: "  brennan shrink ~/Music/VinylStudio --dry-run\n" +
			"  brennan shrink ~/Music/VinylStudio --delete-originals\n" +
			"  brennan shrink ~/Music/Music/Media/Music --from all --as aac --out ~/Music/Small\n" +
			"  brennan shrink \"/Volumes/Backup/iTunes/iTunes Music\" --out ~/Music/Library --copy-the-rest",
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
	fl.BoolVar(&f.copyRest, "copy-the-rest", false, "with --out: also copy the tracks not converted, and the album folders' other files, as they are")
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
	case format != encode.FLAC:
		t.Bitrate = pipeline.ShrinkBitrate(format)
	}
	o := shrink.Options{From: from, Target: t, Delete: f.delete, CopyRest: f.copyRest}
	var err error
	if o.Root, err = filepath.Abs(dir); err != nil {
		return o, err
	}
	if f.out != "" {
		if o.Out, err = filepath.Abs(f.out); err != nil {
			return o, err
		}
	}
	return o, pipeline.CheckShrink(o, pipeline.Terms{})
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
	say := func(format string, a ...any) { _, _ = fmt.Fprintf(stdout, format, a...) }
	ui := pipeline.UI{Say: say}
	if !f.yes {
		ui.Confirm = confirmer(stdin, say, newLines(stdin), "use --yes to convert without being asked")
	}
	return pipeline.Shrink(ctx, lib.Albums, o, pipeline.ShrinkRun{DryRun: f.dryRun, FFmpeg: tools.FFmpeg, Prober: prober}, ui)
}
