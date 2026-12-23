package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/moon127/brennan-toolkit/internal/fix"
	"github.com/moon127/brennan-toolkit/internal/library"
)

type fixFlags struct {
	json   bool
	only   []string
	kind   string
	ffmpeg string
}

func newFixCmd() *cobra.Command {
	var f fixFlags
	cmd := &cobra.Command{
		Use:   "fix FOLDER",
		Short: "Find likely mistakes in your music's tags",
		Long: "Fix reads every audio file under FOLDER and lists, album by album, the tags that look wrong,\n" +
			"and why: an album marked as a compilation that's one artist's, an artist spelt two ways, track\n" +
			"or disc numbers missing or repeated, no year, no cover art, titles only in the file names.\n\n" +
			"For now it only lists them: it changes nothing. Fix them in the program you keep your music\n" +
			"in, then add the albums again.\n\n" +
			"Kinds of problem, for --only: " + fixKindNames() + ".",
		Example: "  brennan fix ~/Music/Music/Media.localized/Music\n" + //nolint:misspell // macOS's own folder name
			"      (Windows: brennan fix \"C:\\Users\\sam\\Music\\iTunes\\iTunes Media\\Music\")\n" +
			"  brennan fix --only one-artist-compilation,artist-spelling ~/Music\n" +
			"  brennan fix --json ~/Music > problems.json",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFix(cmd.Context(), args[0], f, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	fl := cmd.Flags()
	fl.BoolVar(&f.json, "json", false, "print the problems as JSON, for scripts")
	fl.StringSliceVar(&f.only, "only", nil, "list only these `KINDS` of problem, separated by commas")
	fl.StringVar(&f.kind, "kind", string(library.KindAuto), "`KIND` of layout: "+kindNames()+
		" (folder: names from the tags)")
	fl.StringVar(&f.ffmpeg, "ffmpeg", "", "use the ffmpeg and ffprobe at `LOCATION` (their folder, or the ffmpeg program)")
	return cmd
}

func fixKindNames() string {
	var s []string
	for _, k := range fix.Kinds() {
		s = append(s, string(k))
	}
	return strings.Join(s, ", ")
}

func runFix(ctx context.Context, dir string, f fixFlags, stdout, stderr io.Writer) error {
	kind := library.Kind(f.kind)
	if !slices.Contains(library.Kinds(), kind) {
		if slices.Contains(fix.Kinds(), fix.Kind(f.kind)) {
			return fmt.Errorf("--kind %q: --kind is the folder layout (%s); for kinds of problem, use --only", f.kind, kindNames())
		}
		return fmt.Errorf("--kind %q: use one of %s", f.kind, kindNames())
	}
	for _, k := range f.only {
		if !slices.Contains(fix.Kinds(), fix.Kind(k)) {
			return fmt.Errorf("--only %q: use one or more of %s", k, fixKindNames())
		}
	}
	if err := checkFolder(dir); err != nil {
		return err
	}
	prober, _, err := startProber(ctx, f.ffmpeg)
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
	if f.json {
		return writeFixJSON(stdout, lib, ps)
	}
	writeFixReport(stdout, lib, ps, len(f.only) > 0)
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
func writeFixReport(w io.Writer, lib *library.Library, ps []fix.Problem, only bool) {
	p := func(format string, a ...any) { _, _ = fmt.Fprintf(w, format, a...) }
	if len(lib.Albums) == 0 {
		p("No albums found in %s.\n", lib.Root)
		return
	}
	// Problems come album by album (fix.Check's order): group them once.
	var albums []*library.Album
	byAlbum := map[*library.Album][]fix.Problem{}
	perKind := map[fix.Kind]int{}
	for _, pr := range ps {
		if len(byAlbum[pr.Album]) == 0 {
			albums = append(albums, pr.Album)
		}
		if !slices.ContainsFunc(byAlbum[pr.Album], func(q fix.Problem) bool { return q.Kind == pr.Kind }) {
			perKind[pr.Kind]++
		}
		byAlbum[pr.Album] = append(byAlbum[pr.Album], pr)
	}
	bad := unreadable(lib)
	defer func() {
		if bad > 0 {
			p("%s couldn't be read, so %s checked: run brennan scan to see which.\n",
				plural(bad, "track"), map[bool]string{true: "it wasn't", false: "they weren't"}[bad == 1])
		}
	}()
	if len(albums) == 0 {
		if only {
			p("Checked %s: none has those kinds of problem.\n", plural(len(lib.Albums), "album"))
		} else {
			p("Checked %s: nothing looks wrong.\n", plural(len(lib.Albums), "album"))
		}
		return
	}
	for _, a := range albums {
		p("%s – %s\n  %s\n", a.Artist, a.Title, relDir(lib.Root, a.Dir))
		for _, pr := range byAlbum[a] {
			p("  - %s: %s\n", pr.Kind.Label(), pr.Why)
		}
		p("\n")
	}
	p("Checked %s: %s to look at.\n", plural(len(lib.Albums), "album"), plural(len(albums), "album"))
	for _, k := range fix.Kinds() {
		if n := perKind[k]; n > 0 {
			p("  %-46s %s\n", k.Label(), plural(n, "album"))
		}
	}
	p("\nNothing was changed. Fix the tags in the program you keep your music in, then add the albums again.\n")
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
}

type jsonProblem struct {
	Dir    string `json:"dir"`
	Artist string `json:"artist"`
	Title  string `json:"title"`
	Kind   string `json:"kind"`
	Why    string `json:"why"`
}

func writeFixJSON(w io.Writer, lib *library.Library, ps []fix.Problem) error {
	out := jsonFix{Schema: 1, Root: lib.Root, Albums: len(lib.Albums), Unread: unreadable(lib), Problems: []jsonProblem{}}
	for _, p := range ps {
		out.Problems = append(out.Problems, jsonProblem{p.Album.Dir, p.Album.Artist, p.Album.Title, string(p.Kind), p.Why})
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
