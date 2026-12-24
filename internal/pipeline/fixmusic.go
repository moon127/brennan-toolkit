package pipeline

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/moon127/brennan-toolkit/internal/discogs"
	"github.com/moon127/brennan-toolkit/internal/fix"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/musicbrainz"
	"github.com/moon127/brennan-toolkit/internal/tagwrite"
)

// Fix my music's steps that both the app and the command line take: what
// may be changed, what can be, and looking albums up.

// LookupService is a lookup service, where its covers go, and where its
// token came from (for a refused token's message).
type LookupService struct {
	Service   fix.Service
	Covers    string
	TokenFrom string
}

const (
	musicAppAdvice = "the Music app keeps its own copy of the tags: change them in the Music app instead " +
		"(select the tracks, then Get Info). Nothing was changed"
	jb7Advice = "Fix the tags in your music library on the computer, then add the albums to the player again. Nothing was changed"
)

// resolvedPath is p with its links followed, if it can be.
func resolvedPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

// MusicAppLibrary: the folder, or an album in it, is the Music app's own.
func MusicAppLibrary(lib *library.Library) bool {
	return MusicAppFolder(resolvedPath(lib.Root)) ||
		slices.ContainsFunc(lib.Albums, func(a *library.Album) bool { return MusicAppFolder(resolvedPath(a.Dir)) })
}

// RefuseFix says why the scanned library can't be changed, if it can't:
// an album on a JB7 drive, or the Music app's own folder.
func RefuseFix(lib *library.Library) error {
	if err := JB7Albums(lib.Albums, jb7Advice); err != nil {
		return err
	}
	if MusicAppLibrary(lib) {
		return errors.New("this looks like the Music app's (or iTunes's) own folder, and " + musicAppAdvice)
	}
	return nil
}

// CheckFix checks, before anything is read or asked, that fixes may
// change dir, and that the backup folder (made absolute, which it returns)
// can be used. It makes the backup folder, so a drive that isn't there is
// found now rather than file by file.
func CheckFix(dir, backup string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	switch {
	case OnJB7(abs):
		return "", fmt.Errorf("%s is on %s, and fix doesn't change the tags there. %s", dir, PlayerDrive(abs), jb7Advice)
	case MusicAppFolder(resolvedPath(abs)):
		return "", fmt.Errorf("%s looks like the Music app's (or iTunes's) own folder, and %s", dir, musicAppAdvice)
	case backup == "":
		return "", nil
	}
	b, err := filepath.Abs(backup)
	if err != nil {
		return "", fmt.Errorf("the backup folder %q: %w", backup, err)
	}
	if d := PlayerDrive(ExistingParent(b)); d != "" {
		return "", fmt.Errorf("the backup folder %s is on %s: choose a folder on the computer or another drive", backup, d)
	}
	if err := fix.CheckBackup(library.Root(abs), b); err != nil {
		return "", err
	}
	if err := os.MkdirAll(b, 0o755); err != nil {
		return "", fmt.Errorf("the backup folder %s can't be made (is its drive plugged in, and can you write to it?). Nothing was changed", backup)
	}
	return b, nil
}

// FixWritable keeps the parts of the proposals that can be written, and says
// why the rest can't: a reason and how many files.
func FixWritable(props []fix.Proposal) (keep []fix.Proposal, left map[string]int) {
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

// LookupLimit is how many of a search's releases are fetched, per album.
const LookupLimit = 5

// A lookup's result for an album, for the report and JSON.
const (
	LookupFound       = "found"
	LookupNotSure     = "not-sure"
	LookupNotFound    = "not-found"
	LookupNotLookedUp = "not-looked-up"
	LookupFailed      = "failed"
)

// LookupNote is how an album's lookup went, unless it gave proposals with
// nothing to add.
type LookupNote struct {
	Result string
	Why    string // in words, for the report
}

// LookupResult is what lookUp found.
type LookupResult struct {
	Props   []fix.Proposal
	Notes   map[*library.Album]LookupNote
	Stopped string // why the lookups stopped part way, if they did
}

// busyStop is how many albums in a row a busy service ends the lookups at.
const busyStop = 3

// isBusy: the service was still busy after its retries.
func isBusy(err error) bool {
	return errors.Is(err, musicbrainz.ErrBusy) || errors.Is(err, discogs.ErrBusy)
}

// stops: an error that will come back for every album (the service can't be
// reached, is busy, or refuses the token), so the lookups stop.
func stops(err error) bool {
	for _, e := range []error{musicbrainz.ErrUnreachable, musicbrainz.ErrBusy, discogs.ErrUnreachable, discogs.ErrBusy, discogs.ErrBadToken, discogs.ErrNoToken} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

// plainLookupError is the client's own sentence for err, without the system's
// details (addresses, Go's wording).
func plainLookupError(err error) string {
	for _, e := range []error{musicbrainz.ErrUnreachable, musicbrainz.ErrBusy, musicbrainz.ErrNotFound,
		discogs.ErrUnreachable, discogs.ErrBusy, discogs.ErrNotFound} {
		if errors.Is(err, e) {
			return e.Error()
		}
	}
	return err.Error()
}

// LookUp looks up each album that has problems. Releases sure to be the
// album give proposals; the rest get a note. A service that stops answering
// ends the lookups (the run goes on); a token it refuses is an error. When
// ctx is cancelled, what was found so far is returned with ctx's error. Covers
// are fetched only if covers is set (when they'll be used: when applying).
func LookUp(ctx context.Context, lk LookupService, albums []*library.Album, covers bool, say func(format string, a ...any)) (LookupResult, error) {
	res := LookupResult{Notes: map[*library.Album]LookupNote{}}
	if len(albums) == 0 {
		return res, nil
	}
	s, dir := lk.Service, lk.Covers
	if covers && dir != "" {
		fix.PruneCovers(dir, time.Now())
	}
	name := s.Source().Label()
	tenths := 10 // a question each second; MusicBrainz's each 1.1
	if s.Source() == fix.FromMusicBrainz {
		tenths = 11
	}
	minutes := (len(albums)*(LookupLimit+2)*tenths/10 + 59) / 60
	say("Looking up %s on %s: up to about %s, as it's asked about a question a second.\n", Plural(len(albums), "album"), name, Plural(minutes, "minute"))
	saidBusy := false // for this album: said once, not for each request
	if w, ok := s.(interface{ WhenBusy(func()) }); ok {
		w.WhenBusy(func() {
			if !saidBusy {
				saidBusy = true
				say("  %s is busy: still trying…\n", name)
			}
		})
	}
	busy := 0 // albums in a row the service was too busy for
	for i, a := range albums {
		if i > 0 && i%10 == 0 {
			say("  %d of %d looked up…\n", i, len(albums))
		}
		saidBusy = false
		if a.Title == library.UnknownAlbum {
			res.Notes[a] = LookupNote{LookupNotLookedUp, "Not looked up: it has no album title to look up"}
			continue
		}
		ms, err := fix.Lookup(ctx, s, a, LookupLimit)
		if ctx.Err() != nil {
			return stoppedAt(res, albums[i:]), ctx.Err() // what was found is kept, for the report
		}
		switch {
		case errors.Is(err, discogs.ErrBadToken), errors.Is(err, discogs.ErrNoToken):
			from := lk.TokenFrom
			if from == "" {
				from = "the settings"
			}
			return res, fmt.Errorf("Discogs didn't accept the token in %s: check it's your personal access token, "+ //nolint:staticcheck // a name starts it
				"with no quotes or spaces (discogs.com/settings/developers)", from)
		case isBusy(err) && busy+1 < busyStop:
			// Busy for this one (after its retries): passed over, and the
			// next tried, as it often eases.
			busy++
			res.Notes[a] = LookupNote{LookupFailed, fmt.Sprintf("Passed over: %s was busy, so look it up again later", name)}
			continue
		case stops(err):
			n := len(albums) - i
			res.Stopped = fmt.Sprintf("%s, so %s %s looked up", plainLookupError(err), Plural(n, "album"),
				map[bool]string{true: "wasn't", false: "weren't"}[n == 1])
			for _, rest := range albums[i:] {
				res.Notes[rest] = LookupNote{LookupNotLookedUp, "Not looked up"}
			}
			say("%s.\n", res.Stopped)
			return res, nil
		case err != nil:
			busy = 0
			res.Notes[a] = LookupNote{LookupFailed, fmt.Sprintf("Couldn't be looked up on %s: %s", name, plainLookupError(err))}
			continue
		case len(ms) == 0:
			busy = 0
			res.Notes[a] = LookupNote{LookupNotFound, "Not found on " + name}
			continue
		}
		busy = 0
		m := ms[0]
		switch {
		case m.Close:
			res.Notes[a] = LookupNote{LookupNotSure, "Found on " + name + ", but not sure it's this one, so check its fixes before making them " +
				"(a track whose length doesn't match keeps its own title, artist and number)"}
		case !m.Sure:
			res.Notes[a] = LookupNote{LookupNotSure, fmt.Sprintf("Found on %s, but not sure it's this one, so nothing is proposed: %s (%s)", name, m.Release.Title, m.Why)}
			continue
		default:
			res.Notes[a] = LookupNote{LookupFound, ""}
		}
		cover, coverWhy := "", ""
		if covers {
			if cover, err = fix.SaveCover(ctx, s, m.Release, dir); err != nil {
				if ctx.Err() != nil {
					// Stopped as its cover was fetched: found, without it.
					res.Notes[a] = addNote(res.Notes[a], name+"'s cover art wasn't fetched, as the lookups were stopped")
					res.Props = append(res.Props, fix.FromRelease(a, m, "")...)
					return stoppedAt(res, albums[i+1:]), ctx.Err()
				}
				cover = ""
				coverWhy = fmt.Sprintf("%s's cover art couldn't be fetched (%s)", name, plainLookupError(err))
				res.Notes[a] = addNote(res.Notes[a], coverWhy)
			}
		}
		props := fix.FromRelease(a, m, cover)
		// Without covers (a preview), a cover it has would be offered when applying.
		if m.Close && len(props) == 0 && (covers || !m.Release.HasCover) {
			n := LookupNote{LookupNotSure, "Found on " + name + ", but not sure it's this one, and it has nothing to add anyway"}
			if coverWhy != "" {
				n = addNote(n, coverWhy)
			}
			res.Notes[a] = n
		}
		res.Props = append(res.Props, props...)
	}
	return res, nil
}

// addNote adds why to an album's lookup note, keeping its result (found, or
// not sure).
func addNote(n LookupNote, why string) LookupNote {
	if n.Why != "" {
		why = n.Why + ". " + why
	}
	return LookupNote{n.Result, why}
}

// stoppedAt marks the albums left when the lookups were stopped.
func stoppedAt(res LookupResult, rest []*library.Album) LookupResult {
	n := len(rest)
	res.Stopped = fmt.Sprintf("you stopped them, so %s %s looked up", Plural(n, "album"),
		map[bool]string{true: "wasn't", false: "weren't"}[n == 1])
	for _, a := range rest {
		res.Notes[a] = LookupNote{LookupNotLookedUp, "Not looked up"}
	}
	return res
}

// WithProblems is the albums with problems, in order.
func WithProblems(ps []fix.Problem) []*library.Album {
	var out []*library.Album
	seen := map[*library.Album]bool{}
	for _, p := range ps {
		if !seen[p.Album] {
			seen[p.Album] = true
			out = append(out, p.Album)
		}
	}
	return out
}

// FixPart is one part of a proposal, for choosing part by part: one field's
// changes (or the cover art), in a few lines.
type FixPart struct {
	Field tagwrite.Field // "" for the cover art
	Lines []string       // each change and on how many tracks
}

// FixParts is what a proposal changes, field by field in the order they come,
// then its cover art.
func FixParts(p fix.Proposal) []FixPart {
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
	var parts []FixPart
	at := map[tagwrite.Field]int{}
	perTrack := map[tagwrite.Field]int{}
	for _, k := range order {
		i, ok := at[k.field]
		if !ok {
			i = len(parts)
			at[k.field] = i
			parts = append(parts, FixPart{Field: k.field})
		}
		// Titles and numbers differ track by track: a few lines, then a count.
		if k.field == tagwrite.Title || k.field == tagwrite.Track || k.field == tagwrite.Artist && len(order) > 6 {
			perTrack[k.field]++
			if perTrack[k.field] > 3 {
				continue
			}
		}
		parts[i].Lines = append(parts[i].Lines, fmt.Sprintf("%s: %s → %s (%s)", k.field.Label(), Shown(k.old), Shown(k.new), Plural(tracks[k], "track")))
	}
	for f, n := range perTrack {
		if n > 3 {
			parts[at[f]].Lines = append(parts[at[f]].Lines, fmt.Sprintf("…and %d more %s changes", n-3, f.Label()))
		}
	}
	if p.Cover != "" {
		from := filepath.Base(p.Cover) // the album's own picture, by name
		if p.Source == fix.FromMusicBrainz || p.Source == fix.FromDiscogs {
			from = "the picture from " + p.Source.Label()
		}
		parts = append(parts, FixPart{Lines: []string{"cover art: " + from}})
	}
	return parts
}

// Shown is a tag's value as shown: quoted, or "(none)".
func Shown(v string) string {
	if v == "" {
		return "(none)"
	}
	return "“" + v + "”"
}

// FixRun is how fixes are made and put back: the writer, the prober that
// reads the files back, where runs are logged, and how to put a run back,
// in words (said after a run).
type FixRun struct {
	Writer   fix.Writer
	Probe    library.Prober
	LogDir   string
	UndoHint string
	// RetryHint is how to try again files that couldn't be put back.
	RetryHint string
}

// ApplyFixes makes the changes in root (backing each file up to backup
// first, if it's set), saying any that fail as they go, then sums up the run.
// It's an error if any file couldn't be changed.
func ApplyFixes(ctx context.Context, root string, changes []fix.FileChange, backup string, r FixRun, say func(string, ...any)) (*fix.Log, error) {
	ap := fix.Applier{Writer: r.Writer, Probe: r.Probe, LogDir: r.LogDir, Root: root, Backup: backup}
	say("\nChanging %s…\n", Plural(len(changes), "file"))
	l, err := ap.Apply(ctx, changes, func(_ int, lf fix.LogFile) {
		if lf.Status == fix.Failed {
			say("  couldn't change %s: %s\n", rel(root, lf.Path), lf.Error)
		}
	})
	if l != nil {
		reportRun(say, l, r.UndoHint)
	}
	if err != nil {
		return l, err
	}
	if n := l.Count(fix.Failed); n > 0 {
		return l, notFixed(n)
	}
	return l, nil
}

// ErrNotFixed: some files couldn't be changed (and are as they were); the
// rest were.
var ErrNotFixed = errors.New("some files couldn't be changed")

// notFixed is ApplyFixes's error when files failed: how many.
type notFixed int

func (n notFixed) Error() string { return Plural(int(n), "file") + " couldn't be changed" }

// Is makes a notFixed ErrNotFixed.
func (n notFixed) Is(target error) bool { return target == ErrNotFixed }

// notPutBack is UndoFixes's error when files couldn't be put back: how many.
// It's ErrNotFixed too: the rest were put back.
type notPutBack int

func (n notPutBack) Error() string { return Plural(int(n), "file") + " couldn't be put back" }

// Is makes a notPutBack ErrNotFixed.
func (n notPutBack) Is(target error) bool { return target == ErrNotFixed }

// UndoFixes puts the run l back, saying any file it can't. It's an error if
// any couldn't be.
func UndoFixes(ctx context.Context, l *fix.Log, r FixRun, say func(string, ...any)) error {
	if d := USBPlayerDrive(l.Root); d != "" {
		return fmt.Errorf("%s is on %s, and fixes aren't put back there", l.Root, d)
	}
	ap := fix.Applier{Writer: r.Writer, Probe: r.Probe, LogDir: r.LogDir, Root: l.Root}
	say("Putting it back…\n")
	undone, left := 0, 0
	if err := ap.Undo(ctx, l, nil, func(lf fix.LogFile) {
		if lf.Status == fix.NotUndone {
			left++
			say("  couldn't put back %s: %s\n", rel(l.Root, lf.Path), lf.Error)
		} else {
			undone++
		}
	}); err != nil {
		return err
	}
	say("Put back %s.\n", Plural(undone, "file"))
	if left > 0 {
		say("%s couldn't be put back (see above). After fixing what stopped them, %s.\n", Plural(left, "file"), r.RetryHint)
		return notPutBack(left)
	}
	return nil
}

// reportRun sums up a run: what changed, what was skipped and why, and how to
// undo it.
func reportRun(say func(string, ...any), l *fix.Log, undoHint string) {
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
	say("\nChanged %s in %s.\n", Plural(changed, "file"), Plural(len(albums), "album"))
	for _, r := range reasons {
		say("Left %s as %s: %s.\n", Plural(skipped[r], "file"), map[bool]string{true: "it was", false: "they were"}[skipped[r] == 1], r)
	}
	if n := l.Count(fix.Failed); n > 0 {
		say("%s couldn't be changed, and %s as %s (see above).\n", Plural(n, "file"),
			map[bool]string{true: "is", false: "are"}[n == 1], map[bool]string{true: "it was", false: "they were"}[n == 1])
	}
	if l.Backup != "" && changed > 0 {
		say("The originals were copied to %s first.\n", l.Backup)
	}
	if len(l.Albums()) > 0 {
		say("%s\n", undoHint)
	}
}

// FixReport lists the problems album by album, with what's proposed and how
// each lookup went, then counts them by kind; or says nothing looks wrong
// (only: just some kinds were asked for), and is false.
func FixReport(p func(string, ...any), lib *library.Library, ps []fix.Problem, props []fix.Proposal, notes map[*library.Album]LookupNote, only bool) bool {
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
	if len(albums) == 0 {
		if only {
			p("Checked %s: none has those kinds of problem.\n", Plural(len(lib.Albums), "album"))
		} else {
			p("Checked %s: nothing looks wrong.\n", Plural(len(lib.Albums), "album"))
		}
		return false
	}
	proposed := map[*library.Album][]fix.Proposal{}
	for _, pr := range props {
		proposed[pr.Album] = append(proposed[pr.Album], pr)
	}
	for _, a := range albums {
		p("%s – %s\n  %s\n", a.Artist, a.Title, relDir(lib.Root, a.Dir))
		for _, pr := range byAlbum[a] {
			p("  - %s: %s\n", pr.Kind.Label(), pr.Why)
		}
		for _, pr := range proposed[a] {
			p("    Proposed: %s\n", pr.What)
		}
		if n := notes[a]; n.Why != "" {
			p("    %s\n", n.Why)
		}
		p("\n")
	}
	p("Checked %s: %s to look at.\n", Plural(len(lib.Albums), "album"), Plural(len(albums), "album"))
	for _, k := range fix.Kinds() {
		if n := perKind[k]; n > 0 {
			p("  %-46s %s\n", k.Label(), Plural(n, "album"))
		}
	}
	return true
}

// relDir is dir inside root, or "." for root itself.
func relDir(root, dir string) string {
	if r, err := filepath.Rel(root, dir); err == nil && !strings.HasPrefix(r, "..") {
		return r
	}
	return dir
}
