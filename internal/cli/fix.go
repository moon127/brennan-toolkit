package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/moon127/brennan-toolkit/internal/fix"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/pipeline"
	"github.com/moon127/brennan-toolkit/internal/tagwrite"
)

type fixFlags struct {
	json   bool
	only   []string
	kind   string
	ffmpeg string
	apply  bool
	yes    bool
	backup string
	runs   bool
	undo   string
	lookup string
}

func newFixCmd() *cobra.Command {
	var f fixFlags
	cmd := &cobra.Command{
		Use:   "fix FOLDER",
		Short: "Find likely mistakes in your music's tags, and fix them",
		Long: "Fix reads every audio file under FOLDER and lists, album by album, the tags that look wrong,\n" +
			"and why: an album marked as a compilation that's one artist's, an artist spelt two ways, track\n" +
			"or disc numbers missing or repeated, no year, no cover art, titles only in the file names.\n" +
			"Where it can, it proposes a fix.\n\n" +
			"On its own it changes nothing. With --apply it asks about each proposed fix, then changes\n" +
			"the tags of FLAC, MP3, M4A and AIFF files (only the tags: the sound is copied exactly, and checked).\n" +
			"Every run is logged, so it can be put back: --runs lists them, and --undo puts one back.\n" +
			"With --lookup it also looks the albums up on MusicBrainz (or Discogs, with --lookup=discogs and your\n" +
			"token in " + discogsTokenVar + "), proposing their tags from a release that surely fits: up to\n" +
			"about 7 seconds an album.\n" +
			"Not for the Music app's own folder: change those tags in the Music app.\n\n" +
			"Kinds of problem, for --only: " + fixKindNames() + ".",
		Example: "  brennan fix ~/Music\n" +
			"      (Windows: brennan fix \"C:\\Users\\sam\\Music\")\n" +
			"  brennan fix --apply --backup /Volumes/Spare/Before ~/Music\n" +
			"  brennan fix --only one-artist-compilation,artist-spelling ~/Music\n" +
			"  brennan fix --lookup --only no-year ~/Music\n" +
			"  brennan fix --runs\n" +
			"  brennan fix --undo latest\n" +
			"  brennan fix --json ~/Music > problems.json",
		Args: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("lookup") && f.lookup == "" {
				return errors.New("--lookup= needs a source after the =: --lookup=musicbrainz or --lookup=discogs")
			}
			return checkFixArgs(f, args)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			switch {
			case f.runs:
				return listRuns(cmd.OutOrStdout())
			case f.undo != "":
				return undoRun(cmd.Context(), f.undo, f.yes, f.ffmpeg, cmd.InOrStdin(), cmd.OutOrStdout())
			}
			return runFix(cmd.Context(), args[0], f, cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	fl := cmd.Flags()
	fl.BoolVar(&f.json, "json", false, "print the problems as JSON, for scripts")
	fl.StringSliceVar(&f.only, "only", nil, "list only these `KINDS` of problem, separated by commas")
	fl.StringVar(&f.kind, "kind", string(library.KindAuto), "`KIND` of layout: "+kindNames()+
		" (folder: names from the tags)")
	fl.StringVar(&f.ffmpeg, "ffmpeg", "", "use the ffmpeg and ffprobe at `LOCATION` (their folder, or the ffmpeg program)")
	fl.BoolVar(&f.apply, "apply", false, "make the proposed fixes, asking about each one first")
	fl.BoolVarP(&f.yes, "yes", "y", false, "with --apply, make every proposed fix without asking; with --undo, put the run back without asking")
	fl.StringVar(&f.backup, "backup", "", "with --apply, first copy each file to be changed into `FOLDER` (not inside the music folder)")
	fl.StringVar(&f.lookup, "lookup", "", "also look up the albums with problems, on `SOURCE`: musicbrainz (--lookup alone), or --lookup=discogs (needs a token)")
	fl.Lookup("lookup").NoOptDefVal = lookupMusicBrainz
	fl.BoolVar(&f.runs, "runs", false, "list the runs that changed tags, newest first")
	fl.StringVar(&f.undo, "undo", "", "put back a run's changes: `RUN` is its name or number in --runs, or latest")
	return cmd
}

// checkFixArgs says, in words, what's wrong with how fix was asked.
func checkFixArgs(f fixFlags, args []string) error {
	var modes []string
	for name, on := range map[string]bool{"--runs": f.runs, "--undo": f.undo != "", "--apply": f.apply, "--json": f.json} {
		if on {
			modes = append(modes, name)
		}
	}
	slices.Sort(modes)
	switch {
	case len(modes) > 1:
		return fmt.Errorf("%s can't be used together: choose one", strings.Join(modes, " and "))
	case f.runs || f.undo != "":
		which := map[bool]string{true: "--runs", false: "--undo"}[f.runs]
		if len(args) > 0 {
			return fmt.Errorf("%s doesn't take a folder: every run says which folder it changed (brennan fix %s)", which,
				map[bool]string{true: "--runs", false: "--undo " + f.undo}[f.runs])
		}
		if len(f.only) > 0 || f.backup != "" || f.lookup != "" || f.runs && f.yes {
			return fmt.Errorf("%s doesn't go with --only, --lookup, --backup%s", which, map[bool]string{true: " or --yes", false: ""}[f.runs])
		}
		return nil
	case f.lookup != "" && len(args) > 0 && (strings.EqualFold(args[0], lookupMusicBrainz) || strings.EqualFold(args[0], lookupDiscogs)):
		return fmt.Errorf("write --lookup=%s, with an = (without it, %s is taken as the folder)", strings.ToLower(args[0]), args[0])
	case len(args) == 0:
		return errors.New("say which folder to check, for example: brennan fix ~/Music")
	case len(args) > 1:
		return fmt.Errorf("give one folder, not %d (put quotes around a name with spaces)", len(args))
	}
	return nil
}

// kinds is the --only names as kinds.
func kinds(only []string) []fix.Kind {
	var out []fix.Kind
	for _, k := range only {
		out = append(out, fix.Kind(k))
	}
	return out
}

func fixKindNames() string {
	var s []string
	for _, k := range fix.Kinds() {
		s = append(s, string(k))
	}
	return strings.Join(s, ", ")
}

func runFix(ctx context.Context, dir string, f fixFlags, stdin io.Reader, stdout, stderr io.Writer) error {
	kind := library.Kind(f.kind)
	if !slices.Contains(library.Kinds(), kind) {
		if slices.Contains(fix.Kinds(), fix.Kind(f.kind)) {
			return fmt.Errorf("--kind %q: --kind is the folder layout (%s); for kinds of problem, use --only", f.kind, kindNames())
		}
		return fmt.Errorf("--kind %q: use one of %s", f.kind, kindNames())
	}
	if !f.apply && (f.yes || f.backup != "") {
		return errors.New("--yes and --backup go with --apply")
	}
	if f.lookup = strings.ToLower(f.lookup); f.lookup != "" && f.lookup != lookupMusicBrainz && f.lookup != lookupDiscogs {
		return fmt.Errorf("--lookup %q: use musicbrainz or discogs (as --lookup=discogs)", f.lookup)
	}
	var backup string
	if f.apply {
		var err error
		if backup, err = pipeline.CheckFix(dir, f.backup); err != nil {
			return err
		}
	}
	for _, k := range f.only {
		if !slices.Contains(fix.Kinds(), fix.Kind(k)) {
			return fmt.Errorf("--only %q: use one or more of %s", k, fixKindNames())
		}
	}
	var lk pipeline.LookupService
	if f.lookup != "" {
		var err error
		if lk, err = newLookupService(f.lookup); err != nil {
			return err
		}
	}
	if err := checkFolder(dir); err != nil {
		return err
	}
	prober, tools, err := startProber(ctx, f.ffmpeg)
	if err != nil {
		return err
	}
	lib, err := scanFolder(ctx, dir, prober, library.Options{Kind: kind}, stderr)
	if err != nil {
		return err
	}
	var ps []fix.Problem
	for _, p := range fix.Check(lib) {
		if len(f.only) == 0 || slices.Contains(f.only, string(p.Kind)) {
			ps = append(ps, p)
		}
	}
	props := fix.Propose(lib, ps)
	var looked pipeline.LookupResult
	var stopped error // Ctrl-C during the lookups
	if f.lookup != "" {
		var err error
		albums := pipeline.WithProblems(ps)
		if f.apply {
			// Refused folders, and albums with nothing that can be changed,
			// aren't looked up: it would be time for nothing.
			if err := pipeline.RefuseFix(lib); err != nil {
				return err
			}
			albums = slices.DeleteFunc(albums, func(a *library.Album) bool {
				return !slices.ContainsFunc(a.Tracks, func(t *library.Track) bool { return t.Err == nil && tagwrite.Supported(t.Path, t.Info) == "" })
			})
		}
		// Stopped with Ctrl-C: what was found is still reported, then the
		// run stops there, changing nothing.
		if looked, err = pipeline.LookUp(ctx, lk, albums, f.apply, func(format string, a ...any) { _, _ = fmt.Fprintf(stderr, format, a...) }); err != nil {
			if !errors.Is(err, context.Canceled) {
				return err
			}
			stopped = err
		}
		props = fix.PreferOwnCovers(fix.Limit(append(props, looked.Props...), kinds(f.only)))
	}
	if f.json {
		if err := writeFixJSON(stdout, lib, ps, props, looked); err != nil {
			return err
		}
		return stopped
	}
	writeFixReport(stdout, lib, ps, props, looked.Notes, len(f.only) > 0, f.apply)
	if looked.Stopped != "" {
		_, _ = fmt.Fprintf(stdout, "Lookups stopped: %s.\n", looked.Stopped)
	}
	if stopped != nil {
		return stopped
	}
	if f.apply {
		return applyFixes(ctx, lib, props, f.yes, backup, prober, tools.FFmpeg, stdin, stdout)
	}
	return nil
}

// unreadable counts the tracks ffprobe couldn't read, which aren't checked.
func unreadable(lib *library.Library) int {
	n := 0
	for _, a := range lib.Albums {
		for _, t := range a.Tracks {
			if t.Err != nil {
				n++
			}
		}
	}
	return n
}

// writeFixReport lists the problems album by album, then counts them by
// kind. only: just some kinds were asked for.
func writeFixReport(w io.Writer, lib *library.Library, ps []fix.Problem, props []fix.Proposal, notes map[*library.Album]pipeline.LookupNote, only, applying bool) {
	p := func(format string, a ...any) { _, _ = fmt.Fprintf(w, format, a...) }
	if len(lib.Albums) == 0 {
		p("No albums found in %s.\n", lib.Root)
		return
	}
	bad := unreadable(lib)
	defer func() {
		if bad > 0 {
			p("%s couldn't be read, so %s checked: run brennan scan to see which.\n",
				plural(bad, "track"), map[bool]string{true: "it wasn't", false: "they weren't"}[bad == 1])
		}
	}()
	if !pipeline.FixReport(p, lib, ps, props, notes, only) {
		return
	}
	switch {
	case applying:
	case len(props) > 0 && pipeline.MusicAppLibrary(lib):
		p("\nNothing was changed. This is the Music app's (or iTunes's) own folder: make these fixes there\n" +
			"(select the tracks, then Get Info), as it keeps its own copy of the tags.\n")
	case len(props) > 0:
		p("\nNothing was changed. To make the proposed fixes, add --apply: you'll be asked about each one.\n" +
			"The rest need fixing in the program you keep your music in.\n")
	default:
		p("\nNothing was changed. Fix the tags in the program you keep your music in, then add the albums again.\n")
	}
}

// relDir is dir inside root, or "." for root itself.
func relDir(root, dir string) string {
	if rel, err := filepath.Rel(root, dir); err == nil && !strings.HasPrefix(rel, "..") {
		return rel
	}
	return dir
}

type jsonFix struct {
	Schema   int           `json:"schema"`
	Root     string        `json:"root"`
	Albums   int           `json:"albums_checked"`
	Unread   int           `json:"unreadable_tracks"`
	Problems []jsonProblem `json:"problems"`
	// Proposals are the fixes proposed.
	Proposals []jsonProposal `json:"proposals"`
	// Lookups are how each album's lookup went, with --lookup.
	Lookups       []jsonLookup `json:"lookups,omitempty"`
	LookupStopped string       `json:"lookup_stopped,omitempty"`
}

type jsonLookup struct {
	Dir    string `json:"dir"`
	Result string `json:"result"`
	Why    string `json:"why,omitempty"`
}

type jsonProposal struct {
	Dir     string       `json:"dir"`
	Kind    string       `json:"kind"`
	Source  string       `json:"source"`
	What    string       `json:"what"`
	Changes []jsonChange `json:"changes"`
	Cover   string       `json:"cover,omitempty"`
	// Unsure: from a looked-up release that may not be the album; Replaces:
	// it changes tags that are set. Neither is made with --yes.
	Unsure   bool `json:"unsure,omitempty"`
	Replaces bool `json:"replaces,omitempty"`
}

type jsonChange struct {
	File  string `json:"file"`
	Field string `json:"field"`
	Old   string `json:"old"`
	New   string `json:"new"`
}

type jsonProblem struct {
	Dir    string `json:"dir"`
	Artist string `json:"artist"`
	Title  string `json:"title"`
	Kind   string `json:"kind"`
	Why    string `json:"why"`
}

func writeFixJSON(w io.Writer, lib *library.Library, ps []fix.Problem, props []fix.Proposal, looked pipeline.LookupResult) error {
	out := jsonFix{Schema: 1, Root: lib.Root, Albums: len(lib.Albums), Unread: unreadable(lib), Problems: []jsonProblem{}, Proposals: []jsonProposal{}}
	for _, p := range ps {
		out.Problems = append(out.Problems, jsonProblem{p.Album.Dir, p.Album.Artist, p.Album.Title, string(p.Kind), p.Why})
	}
	for _, p := range props {
		jp := jsonProposal{Dir: p.Album.Dir, Kind: string(p.Kind), Source: string(p.Source), What: p.What, Cover: p.Cover, Changes: []jsonChange{},
			Unsure: p.Unsure, Replaces: p.Replaces}
		for _, c := range p.Changes {
			jp.Changes = append(jp.Changes, jsonChange{c.Track.Path, string(c.Field), c.Old, c.New})
		}
		out.Proposals = append(out.Proposals, jp)
	}
	for _, a := range pipeline.WithProblems(ps) {
		if n, ok := looked.Notes[a]; ok {
			out.Lookups = append(out.Lookups, jsonLookup{a.Dir, n.Result, n.Why})
		}
	}
	out.LookupStopped = looked.Stopped
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
