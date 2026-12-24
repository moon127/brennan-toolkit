// Package shrink converts music in a library on the computer to take less space
// (EN-1 to EN-6, D33): lossless tracks to FLAC (nothing lost), or lossless and
// AAC tracks to AAC or MP3. Each copy is made under a hidden name beside its
// destination, checked (a FLAC bit for bit against its original), then given
// its name. An original is deleted only when asked, and only once its copy has
// passed that check. It's for a library, never a JB7 drive: the caller refuses
// those.
package shrink

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"golang.org/x/text/unicode/norm"

	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/library"
	"github.com/moon127/brennan-toolkit/internal/probe"
)

// From says which tracks are converted (EN-1).
type From string

const (
	FromLossless From = "lossless" // WAV, FLAC, Apple Lossless, AIFF and other lossless formats
	FromAAC      From = "aac"      // AAC, as the Music app and iTunes buy and rip
	FromAll      From = "all"      // both
)

// Options say what to convert, to what, and where.
type Options struct {
	From   From
	Target encode.Target
	// Root is the folder scanned; Out, when set, is where the copies go, in the
	// same folders as under Root (EN-3). Empty Out means beside the originals.
	Root, Out string
	// Delete removes each original once its copy is checked (EN-5); only
	// without Out.
	Delete bool
	// CopyRest copies, as they are, the tracks not converted and the album
	// folders' other files (cover pictures and so on), making a complete
	// library in Out; only with Out (D49).
	CopyRest bool
}

// Job is one track to convert, or with Verify only, one whose copy exists, to
// check before its original is deleted.
type Job struct {
	Track *library.Track
	Album *library.Album
	Out   string
	// Replace: the copy takes the original's own name (Apple Lossless to AAC,
	// both .m4a), so the original goes when the copy is put in its place.
	Replace bool
	// Verify: the copy is already there (made by an earlier run); it's checked
	// and the original deleted. Only for FLAC, whose check is exact.
	Verify bool
	// Copy: copied as it is, under its own name, and checked byte for byte
	// (CopyRest). Other: a file that isn't a track, such as a cover picture.
	Copy, Other bool
	Estimate    int64
}

// LeftOut is a track that won't be converted, and why.
type LeftOut struct {
	Path, Reason string
	Kind         LeftKind // for listing many of one kind together
}

// LeftKind sorts left-out tracks that are listed together, not one by one.
type LeftKind int

const (
	LeftOther     LeftKind = iota // listed one by one
	LeftProtected                 // copy-protected: counted per album
	LeftAACToFLAC                 // AAC when making FLAC: counted in all
)

// AACToFLAC is the reason AAC is left out when making FLAC.
const AACToFLAC = "AAC, and FLAC made from AAC would be bigger, and sound no better"

// Plan is what a run would do.
type Plan struct {
	Jobs []Job
	Left []LeftOut
	// Done are tracks whose copy is already there, left as they are (EN-4);
	// DoneOther counts other files whose copy is there (CopyRest).
	Done      []*library.Track
	DoneOther int
}

// wanted: the track is one the options convert. MP3s never are: converting a
// lossy file again only loses more.
func wanted(t *library.Track, o Options) bool {
	in := t.Info
	switch {
	case t.Err != nil || in.Codec == "" || in.Codec == "mp3":
		return false
	case in.Codec == map[encode.Format]string{encode.FLAC: "flac", encode.AAC: "aac", encode.MP3: "mp3"}[o.Target.Format]:
		return false // already what it would become
	case in.Lossless():
		return o.From == FromLossless || o.From == FromAll
	case in.Codec == "aac":
		// FLAC from AAC would be bigger, and no better.
		return (o.From == FromAAC || o.From == FromAll) && o.Target.Format != encode.FLAC
	}
	return false
}

// Make plans a run over the albums' tracks.
func Make(albums []*library.Album, o Options) Plan {
	var p Plan
	outs := map[string]string{} // output path (folded) → the source taking it
	tracks := map[string]bool{} // every track, so a folder's other files are told apart
	music := map[string]bool{}  // folders holding tracks, and the folders around them
	for _, a := range albums {
		for _, t := range a.Tracks {
			tracks[t.Path] = true
			for d := filepath.Dir(t.Path); !music[d]; d = filepath.Dir(d) {
				music[d] = true
				if d == o.Root || d == filepath.Dir(d) {
					break
				}
			}
		}
	}
	dirs := map[string]bool{} // album folders whose other files are planned
	for _, a := range albums {
		for _, t := range a.Tracks {
			if t.Protected {
				if o.CopyRest || t.Info.Codec == "aac" || t.Info.Lossless() || strings.EqualFold(filepath.Ext(t.Name), ".m4p") {
					p.Left = append(p.Left, LeftOut{t.Path, "copy-protected, so it can't be converted", LeftProtected})
				}
				continue
			}
			if t.Err != nil && !strings.EqualFold(filepath.Ext(t.Name), ".mp3") {
				p.Left = append(p.Left, LeftOut{Path: t.Path, Reason: "couldn't be read, so it can't be converted"})
				continue
			}
			if !wanted(t, o) {
				if t.Info.Codec == "aac" && o.Target.Format == encode.FLAC && o.From != FromLossless && !o.CopyRest {
					p.Left = append(p.Left, LeftOut{t.Path, AACToFLAC, LeftAACToFLAC}) // said, not silently passed over
				}
				if o.CopyRest {
					p.copy(t, a, false, o, outs)
				}
				continue
			}
			if reason := leaveOut(t, o); reason != "" {
				if o.CopyRest {
					p.copy(t, a, false, o, outs) // kept exactly as it is, which is better
					continue
				}
				p.Left = append(p.Left, LeftOut{Path: t.Path, Reason: reason})
				continue
			}
			out := OutPath(t.Path, o)
			// Names that differ only in case, or in how an accent is stored
			// (macOS's disks treat both as the same name), are one copy.
			key := strings.ToLower(norm.NFC.String(out))
			if other, ok := outs[key]; ok {
				p.Left = append(p.Left, LeftOut{Path: t.Path, Reason: fmt.Sprintf("its copy would have the same name as %s's", filepath.Base(other))})
				continue
			}
			outs[key] = t.Path
			j := Job{Track: t, Album: a, Out: out, Estimate: encode.Estimate(t.Info, t.Size, o.Target)}
			if strings.EqualFold(out, t.Path) {
				if !o.Delete {
					p.Left = append(p.Left, LeftOut{Path: t.Path, Reason: SameName})
					continue
				}
				j.Replace = true
				j.Out = t.Path // its own name exactly, whatever the case of its extension
			} else if exists(out) {
				if !o.Delete || o.Target.Format != encode.FLAC {
					p.Done = append(p.Done, t)
					continue
				}
				j.Verify = true
				j.Estimate = 0
			}
			p.Jobs = append(p.Jobs, j)
		}
		if o.CopyRest {
			// The album's folder and each folder of its tracks (disc folders).
			for _, d := range albumFolders(a) {
				if !dirs[d] {
					dirs[d] = true
					p.others(d, a, music, tracks, o, outs)
				}
			}
		}
	}
	return p
}

// albumFolders are the album's folder and the folders its tracks are in.
func albumFolders(a *library.Album) []string {
	ds := []string{a.Dir}
	for _, t := range a.Tracks {
		if d := filepath.Dir(t.Path); !slices.Contains(ds, d) {
			ds = append(ds, d)
		}
	}
	return ds
}

// copy plans copying t as it is, under its own name in Out.
func (p *Plan) copy(t *library.Track, a *library.Album, other bool, o Options, outs map[string]string) {
	out := filepath.Join(filepath.Dir(OutPath(t.Path, o)), filepath.Base(t.Path))
	key := strings.ToLower(norm.NFC.String(out))
	if first, ok := outs[key]; ok {
		p.Left = append(p.Left, LeftOut{Path: t.Path, Reason: fmt.Sprintf("its copy would have the same name as %s's", filepath.Base(first))})
		return
	}
	outs[key] = t.Path
	if st, err := os.Lstat(out); err == nil && st.Size() != t.Size {
		p.Left = append(p.Left, LeftOut{Path: t.Path, Reason: "a different file with its name is already in " + o.Out})
		return
	}
	switch {
	case exists(out) && other:
		p.DoneOther++
	case exists(out):
		p.Done = append(p.Done, t)
	default:
		p.Jobs = append(p.Jobs, Job{Track: t, Album: a, Out: out, Copy: true, Other: other, Estimate: t.Size})
	}
}

// skipped are files a computer makes for itself, not worth copying.
var skipped = map[string]bool{"thumbs.db": true, "desktop.ini": true, "icon\r": true}

// others plans copying the files that aren't tracks in a folder holding
// tracks: cover pictures, booklets and so on, and whole folders inside it
// that hold no music (such as Scans). Hidden files are left, as a scan leaves
// them. In the folder shrunk itself, only its own files are taken.
func (p *Plan) others(dir string, a *library.Album, music map[string]bool, tracks map[string]bool, o Options,
	outs map[string]string) {
	err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		switch {
		case err != nil:
			p.Left = append(p.Left, LeftOut{Path: path, Reason: "couldn't be read, so the files in it aren't copied"})
			return nil
		case path == dir:
			return nil
		case library.Hidden(e) || skipped[strings.ToLower(e.Name())]:
			if e.IsDir() {
				return filepath.SkipDir
			}
			return nil
		case e.IsDir() && (music[path] || dir == o.Root):
			return filepath.SkipDir // its own album, planned on its own; or beside the albums
		case e.IsDir() || tracks[path]:
			return nil
		}
		info, err := os.Stat(path) // a link to a file is copied as the file, as a scan reads it
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		p.copy(&library.Track{Path: path, Name: e.Name(), Size: info.Size()}, a, true, o, outs)
		return nil
	})
	_ = err // WalkDir's own errors are each listed above
}

// SameName is the reason a track is left out when its copy would have its
// own name (as an Apple Lossless .m4a made AAC), with copies beside it and
// originals kept.
const SameName = "its copy would take its name"

// leaveOut says why a wanted track can't be converted, or "".
func leaveOut(t *library.Track, o Options) string {
	switch {
	case t.Info.HasVideo:
		return "holds video, not only music"
	case t.Info.AudioStreams > 1:
		return "holds more than one audio stream, and only the first would be kept"
	case t.Info.Codec == "wavpack" && exists(strings.TrimSuffix(t.Path, filepath.Ext(t.Path))+".wvc"):
		return "WavPack with a correction file (.wvc), which can't be read with it"
	case !encode.CanDecode(t.Info.Codec):
		return fmt.Sprintf("in a format that can't be converted (%s)", t.Info.Codec)
	case o.Target.Format == encode.FLAC && !encode.KeepsExactly(t.Info):
		return "floating-point or 32-bit audio, which FLAC can't keep exactly"
	}
	return ""
}

// OutPath is where a source's copy goes: beside it, or in the same folders
// under Out.
func OutPath(src string, o Options) string {
	name := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src)) + o.Target.Ext()
	dir := filepath.Dir(src)
	if o.Out != "" {
		rel, err := filepath.Rel(o.Root, dir)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			rel = "" // not under Root (can't happen for a scanned track)
		}
		dir = filepath.Join(o.Out, rel)
	}
	return filepath.Join(dir, name)
}

// partialSuffix ends the hidden names copies are made under.
const partialSuffix = ".brennan-partial"

// partial is a hidden name for a copy to be made under, beside where it goes:
// a run that's stopped or killed leaves nothing that looks finished, and a scan
// skips hidden files. Each is new, so no two jobs share one.
func partial(out string) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return filepath.Join(filepath.Dir(out), "."+filepath.Base(out)+"."+hex.EncodeToString(b)+partialSuffix)
}

// clearPartials removes copies left half-made by a run that was killed, in
// the folders the jobs write to, before any job starts.
func clearPartials(jobs []Job) {
	done := map[string]bool{}
	for _, j := range jobs {
		dir := filepath.Dir(j.Out)
		if done[dir] {
			continue
		}
		done[dir] = true
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if n := e.Name(); strings.HasPrefix(n, ".") && strings.HasSuffix(n, partialSuffix) && e.Type().IsRegular() {
				_ = os.Remove(filepath.Join(dir, n))
			}
		}
	}
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// Converter makes and checks copies (encode.Encoder is the real one).
type Converter interface {
	Encode(ctx context.Context, src string, in probe.Info, out string, t encode.Target) (int64, error)
	Verify(ctx context.Context, src string, in probe.Info, out string, t encode.Target) error
}

// Result is one job's outcome.
type Result struct {
	Size    int64 // the copy's size
	Deleted bool  // the original was deleted (or replaced)
	Err     error
}

// ErrNotDeleted is a copy made and checked whose original couldn't be deleted.
var ErrNotDeleted = errors.New("its copy is made and checked, but the original couldn't be deleted")

// ErrAppeared is a copy whose name was taken while it was being made.
var ErrAppeared = errors.New("a file with its name appeared meanwhile, so the copy was removed")

// Run does the jobs, workers at a time, calling done after each (from one
// goroutine at a time). A failed job doesn't stop the others; a cancel does,
// and leaves no partial copy behind.
func Run(ctx context.Context, c Converter, jobs []Job, o Options, workers int, done func(i int, r Result)) []Result {
	clearPartials(jobs)
	results := make([]Result, len(jobs))
	next := make(chan int)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range min(max(1, workers), len(jobs)) {
		wg.Go(func() {
			for i := range next {
				r := one(ctx, c, jobs[i], o)
				mu.Lock()
				results[i] = r
				if done != nil {
					done(i, r)
				}
				mu.Unlock()
			}
		})
	}
feed:
	for i := range jobs {
		select {
		case next <- i:
		case <-ctx.Done():
			for j := i; j < len(jobs); j++ {
				results[j].Err = ctx.Err()
			}
			break feed
		}
	}
	close(next)
	wg.Wait()
	return results
}

func one(ctx context.Context, c Converter, j Job, o Options) Result {
	if err := ctx.Err(); err != nil {
		return Result{Err: err}
	}
	src := j.Track.Path
	if j.Copy {
		return copyOne(ctx, j)
	}
	if j.Verify {
		if err := c.Verify(ctx, src, j.Track.Info, j.Out, o.Target); err != nil {
			return Result{Err: fmt.Errorf("its existing copy %s: %w", filepath.Base(j.Out), err)}
		}
		st, err := os.Stat(j.Out)
		if err != nil {
			return Result{Err: err}
		}
		return deleted(st.Size(), src)
	}
	if err := os.MkdirAll(filepath.Dir(j.Out), 0o755); err != nil {
		return Result{Err: err}
	}
	tmp := partial(j.Out)
	n, err := c.Encode(ctx, src, j.Track.Info, tmp, o.Target)
	if err != nil {
		return Result{Err: err}
	}
	if j.Replace {
		// The copy, checked, takes the original's place: that is the delete.
		if err := os.Rename(tmp, j.Out); err != nil {
			_ = os.Remove(tmp)
			return Result{Err: fmt.Errorf("its copy was made and checked, but couldn't take the original's place "+
				"(is it open in another app, or read-only?), so the original is kept: %w", err)}
		}
		removeDouble(src)
		return Result{Size: n, Deleted: true}
	}
	if exists(j.Out) {
		_ = os.Remove(tmp)
		return Result{Err: ErrAppeared}
	}
	if err := os.Rename(tmp, j.Out); err != nil {
		_ = os.Remove(tmp)
		return Result{Err: err}
	}
	if !o.Delete {
		return Result{Size: n}
	}
	return deleted(n, src)
}

// ErrNotSame is a copy that, read back, isn't the same as its original.
var ErrNotSame = errors.New("its copy, read back, wasn't the same as the original, so it was removed")

// copyOne copies a file as it is, checks the copy byte for byte, and gives it
// the original's date. The original is never changed.
func copyOne(ctx context.Context, j Job) Result {
	if err := os.MkdirAll(filepath.Dir(j.Out), 0o755); err != nil {
		return Result{Err: err}
	}
	tmp := partial(j.Out)
	n, err := copyChecked(ctx, j.Track.Path, tmp)
	if err != nil {
		_ = os.Remove(tmp)
		return Result{Err: err}
	}
	if exists(j.Out) {
		_ = os.Remove(tmp)
		return Result{Err: ErrAppeared}
	}
	if err := os.Rename(tmp, j.Out); err != nil {
		_ = os.Remove(tmp)
		return Result{Err: err}
	}
	return Result{Size: n}
}

// CopyChecked copies src to dst, a new file, checks the copy byte for byte
// and gives it src's date. On an error dst may be left: the caller removes it.
func CopyChecked(ctx context.Context, src, dst string) (int64, error) {
	return copyChecked(ctx, src, dst)
}

// copyChecked copies src to dst (a new file), reading src once, then reads
// dst back and compares the two by SHA-256.
func copyChecked(ctx context.Context, src, dst string) (int64, error) {
	in, err := os.Open(src)
	if err != nil {
		return 0, err
	}
	defer func() { _ = in.Close() }()
	st, err := in.Stat()
	if err != nil {
		return 0, err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return 0, err
	}
	want := sha256.New()
	n, err := io.Copy(out, io.TeeReader(ctxReader{ctx, in}, want))
	if err == nil {
		err = out.Sync() // on the disk before it's named: a crash then leaves no short copy under its name
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return 0, err
	}
	back, err := readBack(dst)
	if err != nil {
		return 0, err
	}
	defer func() { _ = back.Close() }()
	got := sha256.New()
	if _, err := io.Copy(got, ctxReader{ctx, back}); err != nil {
		return 0, err
	}
	if n != st.Size() || !bytes.Equal(got.Sum(nil), want.Sum(nil)) {
		return 0, ErrNotSame
	}
	_ = os.Chtimes(dst, st.ModTime(), st.ModTime()) // a date that can't be kept isn't worth failing over
	return n, nil
}

// readBack opens a copy to check it (a test makes it read something else).
var readBack = os.Open

// ctxReader stops reading once ctx is cancelled.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(b []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(b)
}

// deleted removes a checked original, and the "._" file macOS keeps beside it
// on drives that aren't its own format.
func deleted(size int64, src string) Result {
	if err := os.Remove(src); err != nil {
		return Result{Size: size, Err: fmt.Errorf("%w: %w", ErrNotDeleted, err)}
	}
	removeDouble(src)
	return Result{Size: size, Deleted: true}
}

// removeDouble removes the "._" file beside a deleted original, if there is
// one. It holds only Finder details of a file that's gone, so a failure is
// let be.
func removeDouble(src string) {
	_ = os.Remove(filepath.Join(filepath.Dir(src), "._"+filepath.Base(src)))
}
