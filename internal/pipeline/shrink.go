package pipeline

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/moon127/brennan-toolkit/internal/drive"
	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/probe"
	"github.com/moon127/brennan-toolkit/internal/shrink"
)

// ShrinkConverter makes and checks copies (encode.Encoder is the real one).
type ShrinkConverter interface {
	shrink.Converter
	Check(ctx context.Context, targets []encode.Target) error
}

// ShareTerm is how PlayerDrive names a player's network share: a NAS's share
// called music can't be told from it, so it says so.
const ShareTerm = "a network share called music, as a B2, B3, B3+ or BB1 offers (a NAS's share of that name looks the same)"

// USBPlayerDrive is PlayerDrive without the network share: putting fixes
// back is allowed there, as runs made before the share was refused can't
// harm the player's library by being undone.
func USBPlayerDrive(p string) string {
	if p == "" {
		return ""
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		p = real // a link to a drive's folder is judged by where it leads
	}
	if d := throughPlayer(p); d != "" {
		return d
	}
	if filepath.Clean(library.Root(p)) != filepath.Clean(p) {
		return "a JB7 drive"
	}
	return ""
}

// onPlayerShare is drive.OnPlayerShare, replaceable in tests.
var onPlayerShare = drive.OnPlayerShare

// OnJB7: the path is inside a player's drive's music (a JB7's hardfi folder,
// or a B2, B3, B3+ or BB1's b2Export), or is a drive holding a JB7's (as a scan
// would find it).
func OnJB7(p string) bool { return PlayerDrive(p) != "" }

// PlayerDrive names the drive the path is on, as OnJB7 finds it ("a JB7
// drive"), or "".
func PlayerDrive(p string) string {
	if d := USBPlayerDrive(p); d != "" || p == "" {
		return d
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		p = real // a link to a drive's folder is judged by where it leads
	}
	if onPlayerShare(p) { // the player's own library, over the network (D75)
		return ShareTerm
	}
	return ""
}

// throughPlayer: the drive whose folder the path goes through, a JB7's
// hardfi or a B2-family player's b2Export, or "".
func throughPlayer(p string) string {
	for _, part := range strings.Split(filepath.ToSlash(p), "/") {
		switch {
		case strings.EqualFold(part, "hardfi"):
			return "a JB7 drive"
		case strings.EqualFold(part, "b2Export"):
			return "a B2, B3, B3+ or BB1 drive"
		}
	}
	return ""
}

// JB7Albums refuses a scan that found albums in a JB7 drive's hardfi folder
// (a drive whose top folder holds other things too is scanned as it is), a
// B2-family drive's b2Export, or a player's network share mounted inside it.
func JB7Albums(albums []*library.Album, advice string) error {
	for _, a := range albums {
		dir := a.Dir
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real
		}
		if d := throughPlayer(dir); d != "" {
			return fmt.Errorf("%s is on %s. %s", a.Dir, d, advice)
		}
		if onPlayerShare(dir) { // the player's share mounted inside the folder scanned
			return fmt.Errorf("%s is on %s. %s", a.Dir, ShareTerm, advice)
		}
	}
	return nil
}

// biggerWarning says when copies will be bigger than their originals (AAC at
// 256k made MP3 at 320k, say): shrinking them would only take more room.
func biggerWarning(say func(string, ...any), g growth, was, will int64, t encode.Target, terms Terms) {
	if g.n == 0 {
		return
	}
	advice := ""
	if r := g.rate(t); r > 0 {
		advice = fmt.Sprintf(" With %s %dk they'd stay about the size they are now; or use %s.", terms.quality(), r, terms.lossless())
	} else if t.Format == encode.MP3 {
		advice = fmt.Sprintf(" To keep them as they are, use %s.", terms.lossless())
	}
	if will > was {
		say("Warning: the copies will take more room than the originals (about %s, now %s): %s will get bigger "+
			"as %s, and sound no better.%s\n", Size(will), Size(was), Plural(g.n, "track"), t, advice)
		return
	}
	say("Note: %s will get bigger as %s, and sound no better.%s\n", Plural(g.n, "track"), t, advice)
}

// growth sums the tracks whose copies will be bigger than they are.
type growth struct {
	n         int
	was, will int64
	secs      float64
}

// add counts a track, when its copy grows: by more than 5% and 64 KB (so the
// estimate's allowance for tags and art doesn't decide it for a short track),
// by an estimate from its known length (not the space check's generous guess
// for a track whose length isn't known).
func (g *growth) add(in probe.Info, size, estimate int64) bool {
	if in.Duration <= 0 || encode.LengthGuessed(in) || estimate <= size+max(size/20, 64<<10) {
		return false
	}
	g.n++
	g.was += size
	g.will += estimate
	g.secs += in.Duration.Seconds()
	return true
}

// rate is the MP3 bit rate offered that's nearest at or above the growing
// tracks' own, when it's below t's: what keeps them about the size they are.
// 0 when t isn't MP3, or there's none lower to suggest.
func (g growth) rate(t encode.Target) int {
	if t.Format != encode.MP3 || g.secs <= 0 {
		return 0
	}
	own := float64(g.was) * 8 / g.secs / 1000 // kbit/s
	for _, r := range encode.Bitrates {
		if float64(r) >= own*0.97 { // a 256k AAC reads a touch under 256k
			if r < cmp.Or(t.Bitrate, encode.DefaultBitrate) {
				return r
			}
			return 0
		}
	}
	return 0
}

// showLeft lists the tracks left out: copy-protected ones counted per album
// folder, AAC when making FLAC counted in all, the rest one by one.
func showLeft(say func(string, ...any), left []shrink.LeftOut, root string, terms Terms) {
	var aac []string
	protected := map[string][]string{} // folder → tracks
	var folders []string
	for _, l := range left {
		switch l.Kind {
		case shrink.LeftAACToFLAC:
			aac = append(aac, l.Path)
		case shrink.LeftProtected:
			dir := filepath.Dir(l.Path)
			if protected[dir] == nil {
				folders = append(folders, dir)
			}
			protected[dir] = append(protected[dir], l.Path)
		default:
			reason := l.Reason
			if reason == shrink.SameName {
				reason += fmt.Sprintf(": use %s, or %s to replace it", terms.out(), terms.deleting())
			}
			say("  %s: %s\n", rel(root, l.Path), reason)
		}
	}
	for _, dir := range folders {
		if ts := protected[dir]; len(ts) == 1 || dir == filepath.Clean(root) { // at the top: named one by one
			for _, t := range ts {
				say("  %s: copy-protected, so it can't be converted\n", rel(root, t))
			}
		} else {
			say("  %s: %s, which can't be converted\n", rel(root, dir), Plural(len(ts), "copy-protected track"))
		}
	}
	switch {
	case len(aac) == 1:
		say("  %s: AAC, and FLAC made from AAC would be bigger, and sound no better\n", rel(root, aac[0]))
	case len(aac) > 1:
		say("  %s: FLAC made from AAC would be bigger, and sound no better (AAC is small already: "+
			"they stay as they are)\n", Plural(len(aac), "AAC track"))
	}
}

// converting counts the jobs that convert (not those checking or copying).
func converting(p shrink.Plan) int {
	n := 0
	for _, j := range p.Jobs {
		if !j.Verify && !j.Copy {
			n++
		}
	}
	return n
}

// copying counts the jobs that copy as it is: tracks, other files, and bytes.
func copying(p shrink.Plan) (tracks, others int, size int64) {
	for _, j := range p.Jobs {
		switch {
		case j.Copy && j.Other:
			others++
		case j.Copy:
			tracks++
		default:
			continue
		}
		size += j.Estimate
	}
	return tracks, others, size
}

// filesNamed is "3 tracks and 2 other files", "3 tracks", "2 files".
func filesNamed(tracks, others int) string {
	switch {
	case tracks == 0:
		return Plural(others, "file")
	case others == 0:
		return Plural(tracks, "track")
	}
	return Plural(tracks, "track") + " and " + Plural(others, "other file")
}

// ExistingParent is path, or its nearest folder that exists (--out may not yet).
func ExistingParent(path string) string {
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

// showShrinkPlan lists what a run will do, album by album, and returns the
// space the copies need at once: all of them, or with --delete-originals, as
// many as are made at a time.
func showShrinkPlan(say func(string, ...any), p shrink.Plan, o shrink.Options, terms Terms) int64 {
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
	if o.Out == "" && slices.ContainsFunc(p.Jobs, func(j shrink.Job) bool { return MusicAppFolder(j.Album.Dir) }) {
		say("\nThis looks like the Music app's (or iTunes's) own folder. The Music app won't see the copies (and\n" +
			"can't play FLAC), and tracks whose originals are deleted will show as missing there.\nNot sure? Use " +
			terms.out() + " to make a separate, smaller copy, and leave this folder as it is.\n")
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
	var grow growth // tracks whose copy will be bigger than the original
	for _, j := range p.Jobs {
		if j.Copy {
			continue // listed below, in one line
		}
		r := byAlbum[j.Album]
		if r == nil {
			r = &row{name: AlbumName(j.Album, o.Root)}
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
		grow.add(j.Track.Info, j.Track.Size, j.Estimate)
		was += j.Track.Size
		will += j.Estimate
		sizes = append(sizes, j.Estimate)
	}
	if len(rows) > 0 {
		say("\nTo convert:\n")
		var b strings.Builder
		tb := NewTable(&b, "Album", "Tracks", "From", "Now", "As "+o.Target.String())
		for _, r := range rows {
			tracks, from, now, as := Count(r.tracks), strings.Join(r.from, ", "), Size(r.was), "about "+Size(r.will)
			if r.tracks == 0 {
				tracks, from, now, as = "-", "", "", ""
			}
			if r.check > 0 {
				as = strings.TrimPrefix(as+"; ", "; ") + copies(r.check) + " already made, to check"
			}
			tb.Row(r.name, tracks, from, now, as)
		}
		tb.Flush()
		_ = WriteTrimmed(sayWriter(say), b.String())
		if n := converting(p); n > 0 {
			say("Total: %s, %s now, about %s as %s.\n", Plural(n, "track"), Size(was), Size(will), o.Target)
		}
		biggerWarning(say, grow, was, will, o.Target, terms)
	}
	if tracks, others, size := copying(p); tracks+others > 0 {
		say("\nTo copy as they are, each checked byte for byte: %s, %s.\n", filesNamed(tracks, others), Size(size))
		will += size
	}
	switch {
	case o.CopyRest && len(p.Done)+p.DoneOther > 0:
		say("\nAlready there: %s (the copy is there; left as it is).\n", filesNamed(len(p.Done), p.DoneOther))
	case len(p.Done) > 0:
		say("\nAlready converted: %s (the copy is there; left as %s).\n", Plural(len(p.Done), "track"),
			map[bool]string{true: "they are, originals and all", false: "they are"}[o.Delete])
	}
	if len(p.Left) > 0 {
		say("\nLeft out:\n")
		showLeft(say, p.Left, o.Root, terms)
	}
	if !o.Delete {
		return will
	}
	slices.Sort(sizes)
	slices.Reverse(sizes)
	var need int64
	for _, s := range sizes[:min(len(sizes), Env.Workers())] {
		need += s
	}
	return need
}

// MusicAppFolder: the path is in the Music app's or iTunes's own media folder
// (…/Music/Media…/ or …/iTunes Media/), whose tracks the app keeps a list of.
func MusicAppFolder(p string) bool {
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
	return CodecName(t.Info.Codec, false)
}

// sayWriter lets WriteTrimmed write through say.
type sayWriter func(string, ...any)

func (s sayWriter) Write(b []byte) (int, error) { s("%s", b); return len(b), nil }

// AlbumName is an album as the user knows it: its folder under the root,
// shortened from the left to fit a table.
func AlbumName(a *library.Album, root string) string {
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
func runShrinkJobs(ctx context.Context, say func(string, ...any), progress func(done, total int), conv ShrinkConverter, p shrink.Plan,
	o shrink.Options, terms Terms) error {
	start := time.Now()
	say("\n")
	n := len(p.Jobs)
	var made, checked, failed, deleted, undeleted, finished int
	var copiedTracks, copiedOthers, uncopied int
	var problems []string // each track or file that went wrong, and why: repeated in the summary
	var was, now, copiedSize int64
	shrink.Run(ctx, conv, p.Jobs, o, Env.Workers(), func(i int, r shrink.Result) {
		j := p.Jobs[i]
		name := rel(o.Root, j.Track.Path)
		finished++
		switch {
		case errors.Is(r.Err, context.Canceled) && ctx.Err() != nil:
			return // said once, below; not done, so not counted
		default:
			progress(finished, n)
		}
		switch {
		case errors.Is(r.Err, shrink.ErrNotDeleted):
			// The copy is made and checked; only the delete failed.
			undeleted++
			if !j.Verify {
				made++
				was += j.Track.Size
				now += r.Size
			}
			say("  %s: %v\n", name, r.Err)
			problems = append(problems, fmt.Sprintf("%s: %v", name, r.Err))
			return
		case r.Err != nil && j.Copy:
			uncopied++
			say("  couldn't copy %s: %v\n", name, r.Err)
			problems = append(problems, fmt.Sprintf("couldn't copy %s: %v", name, r.Err))
			return
		case j.Copy:
			if j.Other {
				copiedOthers++
			} else {
				copiedTracks++
			}
			copiedSize += r.Size
			say("  copied %d/%d  %s\n", finished, n, name)
			return
		case r.Err != nil && j.Verify:
			failed++
			say("  couldn't check %s: %v\n    Its original is kept. To make a new copy, move or delete %s and run again.\n",
				name, r.Err, filepath.Base(j.Out))
			problems = append(problems, fmt.Sprintf("couldn't check %s: %v", name, r.Err))
			return
		case r.Err != nil:
			failed++
			say("  couldn't convert %s: %v\n", name, r.Err)
			problems = append(problems, fmt.Sprintf("couldn't convert %s: %v", name, r.Err))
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
		var did []string
		switch {
		case made > 0 || copiedTracks+copiedOthers == 0 && !o.CopyRest:
			did = append(did, Plural(made, "track")+" converted")
		case copiedTracks+copiedOthers == 0:
			did = append(did, "nothing converted or copied")
		}
		if copiedTracks+copiedOthers > 0 {
			did = append(did, filesNamed(copiedTracks, copiedOthers)+" copied")
		}
		skipped := "tracks already\nconverted are skipped"
		if o.CopyRest {
			skipped = "what's already\nthere is skipped"
		}
		say("\nStopped: %s before you stopped. To go on, %s: %s.\n", strings.Join(did, " and "), terms.again(), skipped)
		if o.Delete {
			say("%s deleted before you stopped.\n", Plural(deleted, "original"))
		}
		return ctx.Err()
	}
	var done []string
	if made > 0 || checked == 0 && failed == 0 && uncopied == 0 && copiedTracks+copiedOthers == 0 {
		done = append(done, fmt.Sprintf("%s converted (%s → %s)", Plural(made, "track"), Size(was), Size(now)))
	}
	if checked > 0 {
		done = append(done, copies(checked)+" checked")
	}
	if copiedTracks+copiedOthers > 0 {
		done = append(done, fmt.Sprintf("%s copied as they are (%s)", filesNamed(copiedTracks, copiedOthers), Size(copiedSize)))
	}
	if len(done) == 0 {
		done = append(done, "nothing converted")
	}
	say("\nDone: %s in %s.\n", strings.Join(done, ", "), Duration(took))
	switch {
	case o.Delete:
		say("%s deleted.\n", Plural(deleted, "original"))
	case made == 0 && copiedTracks+copiedOthers == 0:
	case o.Out != "":
		say("The originals are kept, as they were.\n")
	case o.Target.Format == encode.FLAC:
		say("The originals are kept. Once you're happy with the copies, " + terms.delete() +
			" to delete each original whose FLAC is there (each is checked first).\n")
	default:
		say("The originals are kept: delete them yourself once you're happy with the copies.\n")
	}
	if len(problems) > 0 {
		say("\nWhat went wrong:\n")
		sayList(say, problems)
	}
	var summary []string
	if failed > 0 {
		summary = append(summary, Plural(failed, "track")+" couldn't be converted or checked; "+
			map[bool]string{true: "its original is", false: "their originals are"}[failed == 1]+" as before")
	}
	if uncopied > 0 {
		summary = append(summary, Plural(uncopied, "file")+" couldn't be copied")
	}
	if undeleted > 0 {
		summary = append(summary, Plural(undeleted, "original")+" couldn't be deleted, though their copies are made and checked")
	}
	if len(summary) > 0 {
		return shrinkProblems(strings.Join(summary, "; ") + " (listed above)")
	}
	return nil
}

// ShrinkRun is how a shrink runs, besides what it makes (shrink.Options).
type ShrinkRun struct {
	DryRun bool   // shows the plan and changes nothing; its message is the CLI's (--dry-run)
	FFmpeg string // ffmpeg's path
	Prober library.Prober
}

// CheckShrink refuses copies put inside the folder being shrunk (or in a
// folder holding it), and a folder, or copies, on a JB7 drive.
func CheckShrink(o shrink.Options, terms Terms) error {
	if !filepath.IsAbs(o.Root) || o.Out != "" && !filepath.IsAbs(o.Out) {
		return fmt.Errorf("the folders to shrink and for copies must be full paths: %q, %q", o.Root, o.Out)
	}
	if o.Target.Format == encode.FLAC && o.From == shrink.FromAAC {
		return errors.New("a FLAC copy of an AAC track would be bigger, and sound no better: make AAC or MP3 copies, or convert lossless tracks")
	}
	if o.CopyRest && o.Out == "" {
		return fmt.Errorf("%s works only with the copies in a folder of their own (%s)", terms.copyRest(), terms.out())
	}
	if o.Out != "" {
		if o.Delete {
			return fmt.Errorf("%s works only with copies beside their originals, not with %s", terms.deleting(), terms.out())
		}
		// The folder for copies may not exist yet: judged by its nearest folder that does.
		if Within(ExistingParent(o.Out), o.Root) || Within(o.Root, o.Out) {
			return fmt.Errorf("the copies can't go in %s (%s): use a folder outside %s, and not holding it", o.Out, terms.out(), o.Root)
		}
	}
	for _, p := range []string{o.Root, ExistingParent(o.Out)} {
		if o.Out == "" && p != o.Root {
			continue // no folder for copies: not judged by the working folder
		}
		if d := PlayerDrive(p); d != "" {
			return fmt.Errorf("%s is on %s. %s", p, d, shrinkAdvice(terms))
		}
	}
	return nil
}

func shrinkAdvice(terms Terms) string {
	return "Shrink is for the music on your computer: to change albums on a drive,\n" + terms.reAdd()
}

// Shrink converts the albums' tracks as o says: shows the plan, checks there's
// room and that ffmpeg works, asks (ui.Confirm), then converts, reporting each
// track. ErrNotShrunk (errors.Is) says some tracks weren't done. A nil
// ui.Confirm goes ahead without asking, deleting originals if o says so.
func Shrink(ctx context.Context, albums []*library.Album, o shrink.Options, r ShrinkRun, ui UI) error {
	say := ui.say()
	if err := CheckShrink(o, ui.Terms); err != nil {
		return err
	}
	if err := JB7Albums(albums, shrinkAdvice(ui.Terms)); err != nil {
		return err
	}
	plan := shrink.Make(albums, o)
	need := showShrinkPlan(say, plan, o, ui.Terms)
	if len(plan.Jobs) == 0 {
		say("\nNothing to %s.\n", map[bool]string{true: "convert or copy", false: "convert"}[o.CopyRest])
		return nil
	}
	where := cmp.Or(o.Out, o.Root)
	if free, err := Env.FreeSpace(ExistingParent(where)); err == nil && uint64(need) > free { //nolint:gosec // sizes are positive
		return fmt.Errorf("not enough space: the copies need about %s at once, and %s is free on the disk holding %s",
			Size(need), Size(int64(free)), where) //nolint:gosec // free space fits
	}
	if err := CheckTool(ctx, r.FFmpeg); err != nil {
		return err
	}
	conv := Env.ShrinkConverter(r.FFmpeg, r.Prober)
	if err := CheckConverter(ctx, conv.Check, []encode.Target{o.Target}, r.FFmpeg, ui.Terms.ffmpeg()); err != nil {
		return err
	}
	if r.DryRun {
		say("\nDry run: nothing was changed. Run again without --dry-run to %s.\n",
			map[bool]string{true: "make the copies", false: "convert them"}[o.CopyRest])
		return nil
	}
	if ui.Confirm != nil {
		ok, err := ui.Confirm(ctx, shrinkQuestion(plan, o))
		if err != nil {
			return err
		}
		if !ok {
			say("Nothing was changed.\n")
			return nil
		}
	}
	ui.progress()(0, len(plan.Jobs))
	return runShrinkJobs(ctx, say, ui.progress(), conv, plan, o, ui.Terms)
}

func shrinkQuestion(plan shrink.Plan, o shrink.Options) string {
	n := converting(plan)
	if !o.Delete {
		var do []string
		if n > 0 || !o.CopyRest {
			do = append(do, "convert "+Plural(n, "track"))
		}
		if tracks, others, _ := copying(plan); tracks+others > 0 {
			do = append(do, "copy "+filesNamed(tracks, others)+" as they are")
		}
		q := strings.Join(do, " and ")
		return strings.ToUpper(q[:1]) + q[1:] + "? The originals are kept."
	}
	var q string
	switch checks := len(plan.Jobs) - n; {
	case o.Target.Format != encode.FLAC:
		q = fmt.Sprintf("Convert %s to %s, and delete each original once its copy is checked? %s loses a little of the sound, "+
			"and once the originals are deleted it can't be got back.", Plural(n, "track"), o.Target.Format, o.Target.Format)
	case checks > 0 && n == 0:
		q = fmt.Sprintf("Check %s already made, and delete each original once its copy is checked?", copies(checks))
	case checks > 0:
		q = fmt.Sprintf("Convert %s, check %s already made, and delete each original once its copy is checked?",
			Plural(n, "track"), copies(checks))
	default:
		q = fmt.Sprintf("Convert %s, and delete each original once its copy is checked?", Plural(n, "track"))
	}
	// Said again here: the plan above may have scrolled out of sight.
	if slices.ContainsFunc(plan.Jobs, func(j shrink.Job) bool { return j.Album != nil && MusicAppFolder(j.Album.Dir) }) {
		q += " This looks like the Music app's (or iTunes's) own folder: tracks whose originals are deleted will show as missing there."
	}
	return q + " Deleted originals don't go to the Trash (or Recycle Bin): make sure you have a backup."
}

// shrinkProblems is what went wrong in a run that otherwise finished: it is
// ErrNotShrunk.
type shrinkProblems string

func (p shrinkProblems) Error() string        { return string(p) }
func (p shrinkProblems) Is(target error) bool { return target == ErrNotShrunk }

// ShrinkBitrate is the usual bit rate of AAC or MP3 copies: 256k AAC is as
// good as 320k MP3.
func ShrinkBitrate(f encode.Format) int {
	if f == encode.AAC {
		return 256
	}
	return 320
}
