package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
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

const (
	musicAppAdvice = "the Music app keeps its own copy of the tags: change them in the Music app instead " +
		"(select the tracks, then Get Info). Nothing was changed"
	jb7Advice = "Fix the tags in your music library on the computer, then add the albums to the JB7 again. Nothing was changed"
)

// resolved is p with its links followed, if it can be.
func resolved(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

// musicAppLibrary: the folder, or an album in it, is the Music app's own.
func musicAppLibrary(lib *library.Library) bool {
	return pipeline.MusicAppFolder(resolved(lib.Root)) ||
		slices.ContainsFunc(lib.Albums, func(a *library.Album) bool { return pipeline.MusicAppFolder(resolved(a.Dir)) })
}

// refuseApply says why the scanned library can't be changed, if it can't:
// an album on a JB7 drive, or the Music app's own folder.
func refuseApply(lib *library.Library) error {
	if err := pipeline.JB7Albums(lib.Albums, jb7Advice); err != nil {
		return err
	}
	if musicAppLibrary(lib) {
		return errors.New("this looks like the Music app's (or iTunes's) own folder, and " + musicAppAdvice)
	}
	return nil
}

// checkApply checks, before anything is read or asked, that --apply may
// change dir, and that the backup folder (made absolute, which it returns)
// can be used. It makes the backup folder, so a drive that isn't there is
// found now rather than file by file.
func checkApply(dir, backup string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	switch {
	case pipeline.OnJB7(abs):
		return "", fmt.Errorf("%s is on a JB7 drive, and fix doesn't change the tags there. %s", dir, jb7Advice)
	case pipeline.MusicAppFolder(resolved(abs)):
		return "", fmt.Errorf("%s looks like the Music app's (or iTunes's) own folder, and %s", dir, musicAppAdvice)
	case backup == "":
		return "", nil
	}
	b, err := filepath.Abs(backup)
	if err != nil {
		return "", fmt.Errorf("--backup %q: %w", backup, err)
	}
	if pipeline.OnJB7(pipeline.ExistingParent(b)) {
		return "", fmt.Errorf("the backup folder %s is on a JB7 drive: choose a folder on the computer or another drive", backup)
	}
	if err := fix.CheckBackup(library.Root(abs), b); err != nil {
		return "", err
	}
	if err := os.MkdirAll(b, 0o755); err != nil {
		return "", fmt.Errorf("the backup folder %s can't be made (is its drive plugged in, and can you write to it?). Nothing was changed", backup)
	}
	return b, nil
}

// writable keeps the parts of the proposals that can be written, and says
// why the rest can't: a reason and how many files.
func writable(props []fix.Proposal) (keep []fix.Proposal, left map[string]int) {
	left = map[string]int{}
	seen := map[string]bool{}
	ok := func(t *library.Track) bool {
		why := tagwrite.Supported(t.Path, t.Info)
		if why != "" && !seen[t.Path] {
			seen[t.Path] = true
			left[why]++
		}
		return why == ""
	}
	for _, p := range props {
		var changes []fix.TrackChange
		for _, c := range p.Changes {
			if ok(c.Track) {
				changes = append(changes, c)
			}
		}
		cover := p.Cover != "" && slices.ContainsFunc(p.Album.Tracks, func(t *library.Track) bool { return t.Err == nil && ok(t) })
		if len(changes) == 0 && !cover {
			continue
		}
		p.Changes = changes
		if !cover {
			p.Cover = ""
		}
		keep = append(keep, p)
	}
	return keep, left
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

// describeProposal is what a proposal changes, in a few lines: each field's
// change and on how many tracks.
func describeProposal(p fix.Proposal) []string {
	type key struct {
		field    tagwrite.Field
		old, new string
	}
	var order []key
	tracks := map[key]int{}
	for _, c := range p.Changes {
		k := key{c.Field, c.Old, c.New}
		if tracks[k] == 0 {
			order = append(order, k)
		}
		tracks[k]++
	}
	// Titles and numbers differ track by track: one line each, at most a few.
	var out []string
	perTrack := map[tagwrite.Field]int{}
	for _, k := range order {
		if k.field == tagwrite.Title || k.field == tagwrite.Track || k.field == tagwrite.Artist && len(order) > 6 {
			perTrack[k.field]++
			if perTrack[k.field] > 3 {
				continue
			}
		}
		out = append(out, fmt.Sprintf("%s: %s → %s (%s)", k.field.Label(), shown(k.old), shown(k.new), plural(tracks[k], "track")))
	}
	for _, f := range tagwrite.Fields() {
		if n := perTrack[f]; n > 3 {
			out = append(out, fmt.Sprintf("…and %d more %s changes", n-3, f.Label()))
		}
	}
	if p.Cover != "" {
		out = append(out, "cover art: "+filepath.Base(p.Cover))
	}
	return out
}

// shown is a tag's value as shown: quoted, or "(none)".
func shown(v string) string {
	if v == "" {
		return "(none)"
	}
	return "“" + v + "”"
}

// applyFixes asks about each proposal (unless yes), then makes the chosen
// changes, logged so they can be undone. backup is checkApply's.
func applyFixes(ctx context.Context, lib *library.Library, props []fix.Proposal, yes bool, backup string, prober library.Prober, ffmpegPath string,
	stdin io.Reader, stdout io.Writer) error {
	say := func(format string, a ...any) { _, _ = fmt.Fprintf(stdout, format, a...) }
	if err := refuseApply(lib); err != nil {
		return err
	}
	if yes {
		// Unseen, only what fills in empty tags: changing tags that are set
		// to a release's needs a person to look.
		n := len(props)
		props = slices.DeleteFunc(props, func(p fix.Proposal) bool { return p.Replaces })
		if n -= len(props); n > 0 {
			say("\n%s changing tags that are set already, to a looked-up release's, %s left out with --yes: run without --yes to see %s.\n",
				plural(n, "fix"), map[bool]string{true: "was", false: "were"}[n == 1], map[bool]string{true: "it", false: "them"}[n == 1])
		}
	}
	props, left := writable(props)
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
	ap := fix.Applier{Writer: fixEnv.writer(prober, ffmpegPath), Probe: prober, LogDir: logDir, Root: lib.Root, Backup: backup}
	say("\nChanging %s…\n", plural(len(changes), "file"))
	l, err := ap.Apply(ctx, changes, func(_ int, lf fix.LogFile) {
		if lf.Status == fix.Failed {
			say("  couldn't change %s: %s\n", relDir(lib.Root, lf.Path), lf.Error)
		}
	})
	if l != nil {
		reportRun(say, l)
	}
	if err != nil {
		return err
	}
	if n := l.Count(fix.Failed); n > 0 {
		return fmt.Errorf("%s couldn't be changed", plural(n, "file"))
	}
	return nil
}

// reportRun sums up a run: what changed, what was skipped and why, and how to
// undo it.
func reportRun(say func(string, ...any), l *fix.Log) {
	changed := l.Count(fix.Changed)
	albums := map[string]bool{}
	skipped := map[string]int{}
	var reasons []string
	for _, f := range l.Files {
		switch f.Status {
		case fix.Changed:
			albums[f.Album] = true
		case fix.Skipped:
			if f.Error == "it already has these tags" {
				continue
			}
			if skipped[f.Error] == 0 {
				reasons = append(reasons, f.Error)
			}
			skipped[f.Error]++
		}
	}
	say("\nChanged %s in %s.\n", plural(changed, "file"), plural(len(albums), "album"))
	for _, r := range reasons {
		say("Left %s as %s: %s.\n", plural(skipped[r], "file"), map[bool]string{true: "it was", false: "they were"}[skipped[r] == 1], r)
	}
	if n := l.Count(fix.Failed); n > 0 {
		say("%s couldn't be changed, and %s as %s (see above).\n", plural(n, "file"),
			map[bool]string{true: "is", false: "are"}[n == 1], map[bool]string{true: "it was", false: "they were"}[n == 1])
	}
	if l.Backup != "" && changed > 0 {
		say("The originals were copied to %s first.\n", l.Backup)
	}
	if len(l.Albums()) > 0 {
		say("To put them back as they were: brennan fix --undo latest\n")
	}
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
	if pipeline.OnJB7(l.Root) {
		return fmt.Errorf("%s is on a JB7 drive, and fix doesn't change the tags there", l.Root)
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
	ap := fix.Applier{Writer: fixEnv.writer(prober, tools.FFmpeg), Probe: prober, LogDir: dir, Root: l.Root}
	say("Putting it back…\n")
	undone, left := 0, 0
	if err := ap.Undo(ctx, l, nil, func(lf fix.LogFile) {
		if lf.Status == fix.NotUndone {
			left++
			say("  couldn't put back %s: %s\n", relDir(l.Root, lf.Path), lf.Error)
		} else {
			undone++
		}
	}); err != nil {
		return err
	}
	say("Put back %s.\n", plural(undone, "file"))
	if left > 0 {
		say("%s couldn't be put back (see above). After fixing what stopped them, run this again to try them again.\n", plural(left, "file"))
		return fmt.Errorf("%s couldn't be put back", plural(left, "file"))
	}
	return nil
}
