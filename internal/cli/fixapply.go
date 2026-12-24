package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/fix"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/pipeline"
	"github.com/moon127/brennan-toolkit/internal/settings"
	"github.com/moon127/brennan-toolkit/internal/tagwrite"
)

// fixEnv is what fix's changes touch outside the process, replaceable in
// tests.
var fixEnv = struct {
	// writer is what changes tags: tagwrite's writer, checking each file
	// with ffprobe and its decoded sound with ffmpeg.
	writer func(p library.Prober, ffmpegPath string) fix.Writer
	// logDir is where runs are logged: the settings folder's "Fix log".
	logDir func() (string, error)
}{
	writer: func(p library.Prober, ff string) fix.Writer {
		return tagwrite.Writer{Probe: p, Decode: func(ctx context.Context, path string) ([]byte, error) {
			return encode.AudioHash(ctx, nil, ff, path)
		}, DecodeAnyway: func(ctx context.Context, path string) ([]byte, error) {
			return encode.AudioHashAnyway(ctx, nil, ff, path)
		}}
	},
	logDir: func() (string, error) {
		st, err := settings.Default()
		if err != nil {
			return "", err
		}
		return fix.LogDir(st.Dir), nil
	},
}

// The answers to "Make this change?".
const (
	answerNo = iota
	answerYes
	answerAll  // this and every one after
	answerStop // no more questions: go on to the ones said yes to
)

// askProposal asks whether to make a proposal, until it's answered.
func askProposal(ctx context.Context, in *lines, say func(string, ...any), n, of int) (int, error) {
	for {
		say("Make this change (%d of %d)? [y]es, [n]o, [a]ll the rest, [s]top asking [y/N/a/s]: ", n, of)
		answer, err := in.ask(ctx)
		if err != nil && !errors.Is(err, io.EOF) {
			return 0, err
		}
		switch strings.ToLower(strings.TrimSpace(answer)) {
		case "y", "yes":
			return answerYes, nil
		case "n", "no", "":
			if errors.Is(err, io.EOF) {
				say("\n")
				return answerStop, nil
			}
			return answerNo, nil
		case "a", "all":
			return answerAll, nil
		case "s", "stop", "q", "quit":
			return answerStop, nil
		}
		if errors.Is(err, io.EOF) {
			return answerStop, nil
		}
		say("Please answer y, n, a or s.\n")
	}
}

// confirm asks a last yes or no; no is the default, and so is no answer.
func confirm(ctx context.Context, in *lines, say func(string, ...any), question string) (bool, error) {
	for {
		say("%s [y/N]: ", question)
		answer, err := in.ask(ctx)
		if err != nil && !errors.Is(err, io.EOF) {
			return false, err
		}
		switch strings.ToLower(strings.TrimSpace(answer)) {
		case "y", "yes":
			return true, nil
		case "n", "no", "":
			return false, nil
		}
		if errors.Is(err, io.EOF) {
			return false, nil
		}
		say("Please answer y or n.\n")
	}
}

// describeProposal is what a proposal changes, in a few lines.
func describeProposal(p fix.Proposal) []string {
	var out []string
	for _, part := range pipeline.FixParts(p) {
		out = append(out, part.Lines...)
	}
	return out
}

// applyFixes asks about each proposal (unless yes), then makes the chosen
// changes, logged so they can be undone. backup is checkApply's.
func applyFixes(ctx context.Context, lib *library.Library, props []fix.Proposal, yes bool, backup string, prober library.Prober, ffmpegPath string,
	stdin io.Reader, stdout io.Writer) error {
	say := func(format string, a ...any) { _, _ = fmt.Fprintf(stdout, format, a...) }
	if err := pipeline.RefuseFix(lib); err != nil {
		return err
	}
	if yes {
		// Unseen, only what fills in empty tags: changing tags that are set
		// to a release's needs a person to look.
		n := len(props)
		props = slices.DeleteFunc(props, func(p fix.Proposal) bool { return p.Unsure })
		if n -= len(props); n > 0 {
			say("\n%s from a looked-up release that may not be the album %s left out with --yes: run without --yes to see %s.\n",
				plural(n, "fix"), map[bool]string{true: "was", false: "were"}[n == 1], map[bool]string{true: "it", false: "them"}[n == 1])
		}
		n = len(props)
		props = slices.DeleteFunc(props, func(p fix.Proposal) bool { return p.Replaces })
		if n -= len(props); n > 0 {
			say("\n%s changing tags that are set already, to a looked-up release's, %s left out with --yes: run without --yes to see %s.\n",
				plural(n, "fix"), map[bool]string{true: "was", false: "were"}[n == 1], map[bool]string{true: "it", false: "them"}[n == 1])
		}
	}
	props, left := pipeline.FixWritable(props)
	if len(left) > 0 {
		say("\n")
		for _, why := range slices.Sorted(func(yield func(string) bool) {
			for k := range left {
				if !yield(k) {
					return
				}
			}
		}) {
			say("%s can't be changed here: %s.\n", plural(left[why], "file"), why)
		}
	}
	if len(props) == 0 {
		say("\nThere's nothing that can be changed here.\n")
		return nil
	}
	if !yes && !addEnv.interactive(stdin) {
		return errors.New("add --yes to make the proposed changes without being asked (no one is at the keyboard to say yes)")
	}
	chosen := props
	if !yes {
		chosen = nil
		in := newLines(stdin)
		all := false
	ask:
		for i, p := range props {
			say("\n%s\n  %s\n", pipeline.AlbumName(p.Album, lib.Root), p.What)
			for _, line := range describeProposal(p) {
				say("    %s\n", line)
			}
			if all {
				chosen = append(chosen, p)
				continue
			}
			a, err := askProposal(ctx, in, say, i+1, len(props))
			if err != nil {
				return err
			}
			switch a {
			case answerYes:
				chosen = append(chosen, p)
			case answerAll:
				all = true
				chosen = append(chosen, p)
			case answerStop:
				break ask
			}
		}
		if n := len(fix.Accepted(chosen, nil)); n > 0 {
			ok, err := confirm(ctx, in, say, fmt.Sprintf("\nChange the tags of %s, as you said yes to?", plural(n, "file")))
			if err != nil {
				return err
			}
			if !ok {
				say("Nothing was changed.\n")
				return nil
			}
		}
	}
	changes := fix.Accepted(chosen, nil)
	if len(changes) == 0 {
		say("\nNothing was changed.\n")
		return nil
	}
	if n := fix.Overridden(chosen); n > 0 {
		say("\n%s set by two of the changes you chose: the later one's value is used.\n", plural(n, "tag"))
	}
	logDir, err := fixEnv.logDir()
	if err != nil {
		return err
	}
	_, err = pipeline.ApplyFixes(ctx, lib.Root, changes, backup, cliFixRun(prober, ffmpegPath, logDir), say)
	return err
}

// cliFixRun is how the command line's fixes are made and put back.
func cliFixRun(prober library.Prober, ffmpegPath, logDir string) pipeline.FixRun {
	return pipeline.FixRun{Writer: fixEnv.writer(prober, ffmpegPath), Probe: prober, LogDir: logDir,
		UndoHint: "To put them back as they were: brennan fix --undo latest", RetryHint: "run this again to try them again"}
}

// runTime is when a run started, as shown: to the second, as two runs may be
// a minute apart.
func runTime(l *fix.Log) string { return l.Started.Local().Format("2 Jan 2006 15:04:05") }

// listRuns lists the logged runs, newest first.
func listRuns(stdout io.Writer) error {
	say := func(format string, a ...any) { _, _ = fmt.Fprintf(stdout, format, a...) }
	dir, err := fixEnv.logDir()
	if err != nil {
		return err
	}
	logs, bad, err := fix.Logs(dir)
	if err != nil {
		return err
	}
	if len(logs) == 0 && len(bad) == 0 {
		say("brennan fix hasn't changed anything yet.\n")
		return nil
	}
	for i, l := range logs {
		ever, left := 0, 0
		for _, f := range l.Files {
			switch {
			case f.Undoable():
				ever++
				left++
			case f.Status == fix.Undone:
				ever++
			}
		}
		state := fmt.Sprintf("%s changed in %s", plural(ever, "file"), plural(len(albumsOf(l)), "album"))
		switch {
		case left == 0:
			state += ", all put back"
		case l.Count(fix.Undone) > 0:
			state += fmt.Sprintf(", %d still to put back", left)
		}
		say("%d. %s  %s\n   %s\n", i+1, runTime(l), l.Root, state)
		if left > 0 {
			say("   To put it back: brennan fix --undo %q\n", filepath.Base(l.Dir()))
		}
	}
	for _, b := range bad {
		say("The log in %s can't be read.\n", filepath.Join(dir, b))
	}
	return nil
}

// albumsOf is the albums a run changed (or tried to: undone or not).
func albumsOf(l *fix.Log) []string {
	var out []string
	for _, f := range l.Files {
		if (f.Undoable() || f.Status == fix.Undone) && !slices.Contains(out, f.Album) {
			out = append(out, f.Album)
		}
	}
	return out
}

// undoRun puts back the run named by which: its folder's name (as --runs
// gives it), its number in --runs, or "latest" (the newest with something to
// put back). It says which run first, and asks unless yes.
func undoRun(ctx context.Context, which string, yes bool, ffmpeg string, stdin io.Reader, stdout io.Writer) error {
	say := func(format string, a ...any) { _, _ = fmt.Fprintf(stdout, format, a...) }
	dir, err := fixEnv.logDir()
	if err != nil {
		return err
	}
	logs, _, err := fix.Logs(dir)
	if err != nil {
		return err
	}
	var l *fix.Log
	n, numErr := strconv.Atoi(which)
	switch {
	case strings.EqualFold(which, "latest"):
		i := slices.IndexFunc(logs, func(x *fix.Log) bool { return len(x.Albums()) > 0 })
		if i < 0 {
			say("There's nothing to put back: brennan fix --runs lists the runs.\n")
			return nil
		}
		l = logs[i]
	case numErr == nil && n >= 1 && n <= len(logs):
		l = logs[n-1]
	default:
		for _, x := range logs {
			if strings.EqualFold(filepath.Base(x.Dir()), which) {
				l = x
			}
		}
	}
	if l == nil {
		return fmt.Errorf("--undo %q: there's no such run: brennan fix --runs lists them", which)
	}
	if len(l.Albums()) == 0 {
		say("The run of %s in %s has been put back already.\n", runTime(l), l.Root)
		return nil
	}
	if d := pipeline.USBPlayerDrive(l.Root); d != "" {
		return fmt.Errorf("%s is on %s, and fix doesn't change the tags there", l.Root, d)
	}
	files := 0
	for _, f := range l.Files {
		if f.Undoable() {
			files++
		}
	}
	say("The run of %s in %s changed %s in %s.\n", runTime(l), l.Root, plural(files, "file"), plural(len(l.Albums()), "album"))
	if !yes {
		if !addEnv.interactive(stdin) {
			return errors.New("add --yes to put it back without being asked (no one is at the keyboard to say yes)")
		}
		ok, err := confirm(ctx, newLines(stdin), say, "Put those files' tags back as they were?")
		if err != nil {
			return err
		}
		if !ok {
			say("Nothing was changed.\n")
			return nil
		}
	}
	prober, tools, err := startProber(ctx, ffmpeg)
	if err != nil {
		return err
	}
	return pipeline.UndoFixes(ctx, l, cliFixRun(prober, tools.FFmpeg, dir), say)
}
