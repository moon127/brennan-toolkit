package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/idfile"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/musicbrainz"
	"github.com/moon127/brennan-toolkit/internal/transfer"
)

// idfileEnv is what idfile touches outside the process, replaceable in tests.
var idfileEnv = struct {
	finder func() idfile.Finder
}{
	finder: func() idfile.Finder { return musicbrainz.New() },
}

type idfileFlags struct {
	source string
	dryRun bool
	ask    bool
	ffmpeg string
}

var idSources = []string{"tags", "musicbrainz"}

func newIDFileCmd() *cobra.Command {
	var f idfileFlags
	cmd := &cobra.Command{
		Use:   "idfile FOLDER...",
		Short: "Make the id file that names an album on the JB7, in its folder on your computer",
		Long: `Make an "id" file in each album's folder on your computer: the album's name,
year, genre and track titles, as the JB7 shows them. "brennan add" copies it to
the JB7 with the album.

The details come from the tracks' own tags (--source tags, the default), or from
MusicBrainz (--source musicbrainz), the free online music database. With
MusicBrainz, an album with one clear match is done straight away; otherwise
you're asked to choose. An album that already has an id file keeps it.`,
		Example: `  brennan idfile "/Users/sam/Music/VinylStudio/Dido   No Angel"
  brennan idfile --source musicbrainz --dry-run /Users/sam/Music/VinylStudio`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runIDFile(cmd.Context(), args, f, cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	cmd.Flags().StringVar(&f.source, "source", "tags", "where the details come from: `SOURCE` = tags or musicbrainz")
	cmd.Flags().BoolVar(&f.dryRun, "dry-run", false, "show the id files without writing them")
	cmd.Flags().BoolVar(&f.ask, "ask", false, "with --source musicbrainz, show the releases found even when one is a clear match, to choose another")
	cmd.Flags().StringVar(&f.ffmpeg, "ffmpeg", "", "use the ffmpeg and ffprobe at `LOCATION` (their folder, or the ffmpeg program)")
	return cmd
}

func runIDFile(ctx context.Context, dirs []string, f idfileFlags, stdin io.Reader, stdout, stderr io.Writer) error {
	if f.source != "tags" && f.source != "musicbrainz" {
		return fmt.Errorf("--source %q: use %s", f.source, strings.Join(idSources, " or "))
	}
	if f.ask && f.source != "musicbrainz" {
		return errors.New("--ask is for choosing a release: use it with --source musicbrainz")
	}
	if f.ask && !addEnv.interactive(stdin) {
		return errors.New("--ask needs someone at the keyboard to choose: run it in a terminal window")
	}
	for i, dir := range dirs {
		if err := checkFolder(dir); err != nil {
			return err
		}
		if abs, err := filepath.Abs(dir); err == nil {
			dirs[i] = abs
		}
		if onJB7(dirs[i]) {
			return fmt.Errorf("%s is on a JB7 drive: make id files in your music library on the computer, and add the albums from there", dir)
		}
	}
	prober, _, err := startProber(ctx, f.ffmpeg)
	if err != nil {
		return err
	}
	type found struct {
		a    *library.Album
		root string
	}
	var albums []found
	seen := map[string]bool{}
	for _, dir := range dirs {
		lib, err := scanFolder(ctx, dir, prober, library.Options{Kind: library.KindAuto}, stderr)
		if err != nil {
			return err
		}
		if err := jb7Albums(lib.Albums, "Make id files in your music library on the computer, and add the albums from there"); err != nil {
			return err
		}
		for _, a := range lib.Albums {
			if !seen[a.Dir] {
				seen[a.Dir] = true
				albums = append(albums, found{a, dir})
			}
		}
	}
	say := func(format string, a ...any) { _, _ = fmt.Fprintf(stdout, format, a...) }
	p := device.JB7()
	var mb idfile.Finder
	var ask idfile.Asker
	if f.source == "musicbrainz" {
		mb = idfileEnv.finder()
		if addEnv.interactive(stdin) {
			ask = prompter{ctx, say, newLines(stdin)}
		}
	}
	var written, failed int
	for _, x := range albums {
		a, name := x.a, albumName(x.a, x.root)
		parts := a.Parts()
		switch {
		case idfile.Exists(a.Dir, p) && len(parts) > 1:
			say("%s: has an id file, but holds %d discs in one folder, so brennan add won't use it: it makes one for each disc\n",
				name, len(parts))
			continue
		case idfile.Exists(a.Dir, p):
			if b, err := os.ReadFile(filepath.Join(a.Dir, p.IDFile)); err == nil {
				if why := transfer.Unfit(b, len(a.Tracks)); why != "" {
					say("%s: already has an id file, but brennan add won't use it: %s. Correct it, or delete it to make a new one\n",
						name, why)
					continue
				}
			}
			say("%s: already has an id file, so it's kept (delete it to make a new one)\n", name)
			continue
		case len(parts) > 1:
			say("%s: holds %d discs in one folder, which can't share one id file. \"brennan add\" makes one for each disc as it adds them\n",
				name, len(parts))
			continue
		}
		in, from := idfile.Tags(a, parts[0]), "its tags"
		if mb != nil {
			r, err := idfile.Lookup(ctx, mb, ask, a, parts, idfile.Options{Shows: p.Shows, Fallback: true, Ask: f.ask})
			if err != nil {
				if ctx.Err() != nil || errors.Is(err, errNoAnswer) {
					return cmp.Or(ctx.Err(), err)
				}
				if offline(err) {
					say("\nDone: %s written before stopping.\n", plural(written, "id file"))
					return fmt.Errorf("%w: stopped at %s", err, name)
				}
				say("%s: couldn't look it up on MusicBrainz: %v\n", name, err)
				failed++
				continue
			}
			if r.Source == idfile.Skipped {
				say("%s: no id file written: %s\n", name, r.Note)
				continue
			}
			in, from = r.Infos[0], describe(r)
		}
		text := p.IDText(in)
		if f.dryRun {
			say("%s: would write an id file from %s:\n%s", name, from, indent(text))
			written++
			continue
		}
		if err := writeIDFile(filepath.Join(a.Dir, p.IDFile), text); err != nil {
			say("%s: couldn't write its id file: %v\n", name, err)
			failed++
			continue
		}
		say("%s: id file written, from %s\n", name, from)
		written++
	}
	switch {
	case f.dryRun:
		say("\nDry run: nothing was written. Run again without --dry-run to write %s.\n", plural(written, "id file"))
	default:
		say("\nDone: %s written.\n", plural(written, "id file"))
	}
	if failed > 0 {
		return fmt.Errorf("%s had no id file written: see above", plural(failed, "album"))
	}
	return nil
}

// describe says where a result's details came from.
func describe(r idfile.Result) string {
	switch r.Source {
	case idfile.FromMusicBrainz:
		s := "MusicBrainz (" + strings.Join(nonEmpty(r.Release.Title, r.Release.Artist, r.Release.Year, r.Release.Genre), ", ") + ")"
		switch {
		case r.Release.Year == "" && r.Release.Genre == "":
			s += ", with the year and genre from its tags"
		case r.Release.Year == "":
			s += ", with the year from its tags"
		case r.Release.Genre == "":
			s += ", with the genre from its tags"
		}
		if r.Note != "" {
			s += "; " + r.Note
		}
		return s
	case idfile.FromFallback:
		return "its tags, with year 1970 and genre Unknown where it has none"
	}
	return "its tags"
}

func nonEmpty(ss ...string) []string {
	var out []string
	for _, s := range ss {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// indent shows an id file's lines, without its CR CR LF endings.
func indent(b []byte) string {
	var out strings.Builder
	for _, l := range strings.Split(strings.TrimRight(strings.ReplaceAll(string(b), "\r", ""), "\n"), "\n") {
		out.WriteString("    | " + l + "\n")
	}
	return out.String()
}

// writeIDFile writes a new id file, never over one that appeared meanwhile.
func writeIDFile(path string, b []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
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
			if ctx.Err() != nil || errors.Is(err, errNoAnswer) {
				return cmp.Or(ctx.Err(), err)
			}
			if offline(err) {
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
		say("%s: id file from %s\n", name, describe(r))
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

// offline: MusicBrainz can't be asked now, so there's no point asking about
// the next album either.
func offline(err error) bool {
	return errors.Is(err, musicbrainz.ErrUnreachable) || errors.Is(err, musicbrainz.ErrBusy)
}

// prompter asks at the terminal.
type prompter struct {
	ctx context.Context
	say func(string, ...any)
	in  *lines
}

var errNoAnswer = errors.New("stopped: no answer was given")

func (p prompter) Pick(question string, choices []string, def int) (int, error) {
	p.say("\n%s\n", question)
	for i, c := range choices {
		p.say("  %2d  %s\n", i+1, c)
	}
	p.say("   0  None of these\n")
	for {
		if len(choices) == 1 {
			p.say("Choose 1, or 0 for none [%d]: ", def+1)
		} else {
			p.say("Choose 1 to %d, or 0 for none [%d]: ", len(choices), def+1)
		}
		s, err := p.in.ask(p.ctx)
		if errors.Is(err, io.EOF) {
			return 0, errNoAnswer
		}
		if err != nil {
			return 0, err
		}
		s = strings.TrimSpace(s)
		if s == "" {
			return def, nil
		}
		if n, err := strconv.Atoi(s); err == nil && n >= 0 && n <= len(choices) {
			return n - 1, nil
		}
		p.say("Type a number from the list.\n")
	}
}

func (p prompter) Confirm(question string) (bool, error) {
	for {
		p.say("\n%s [Y/n] ", question)
		s, err := p.in.ask(p.ctx)
		if errors.Is(err, io.EOF) {
			return false, errNoAnswer
		}
		if err != nil {
			return false, err
		}
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "", "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		}
		p.say("Type y or n.")
	}
}

func (p prompter) Name(question, def string) (string, error) {
	p.say("\n%s\n", question)
	if def != "" {
		p.say("Artist [%s] (Enter to use it, - to stop): ", def)
	} else {
		p.say("Artist (Enter to stop): ")
	}
	s, err := p.in.ask(p.ctx)
	if errors.Is(err, io.EOF) {
		return "", errNoAnswer
	}
	if err != nil {
		return "", err
	}
	switch s = strings.TrimSpace(s); s {
	case "":
		return def, nil
	case "-":
		return "", nil
	}
	return s, nil
}
