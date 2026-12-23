// Package shrink converts music in a library on the computer to take less space
// (EN-1 to EN-6, D33): lossless tracks to FLAC (nothing lost), or lossless and
// AAC tracks to AAC or MP3. Each copy is made under a hidden name beside its
// destination, checked (a FLAC bit for bit against its original), then given
// its name. An original is deleted only when asked, and only once its copy has
// passed that check. It's for a library, never a JB7 drive: the caller refuses
// those.
package shrink

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
	Verify   bool
	Estimate int64
}

// LeftOut is a track that won't be converted, and why.
type LeftOut struct {
	Path, Reason string
}

// Plan is what a run would do.
type Plan struct {
	Jobs []Job
	Left []LeftOut
	// Done are tracks whose copy is already there, left as they are (EN-4).
	Done []*library.Track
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
	for _, a := range albums {
		for _, t := range a.Tracks {
			if t.Protected {
				if t.Info.Codec == "aac" || t.Info.Lossless() || strings.EqualFold(filepath.Ext(t.Name), ".m4p") {
					p.Left = append(p.Left, LeftOut{t.Path, "copy-protected, so it can't be converted"})
				}
				continue
			}
			if t.Err != nil && !strings.EqualFold(filepath.Ext(t.Name), ".mp3") {
				p.Left = append(p.Left, LeftOut{t.Path, "couldn't be read, so it can't be converted"})
				continue
			}
			if !wanted(t, o) {
				continue
			}
			if reason := leaveOut(t, o); reason != "" {
				p.Left = append(p.Left, LeftOut{t.Path, reason})
				continue
			}
			out := OutPath(t.Path, o)
			// Names that differ only in case, or in how an accent is stored
			// (macOS's disks treat both as the same name), are one copy.
			key := strings.ToLower(norm.NFC.String(out))
			if other, ok := outs[key]; ok {
				p.Left = append(p.Left, LeftOut{t.Path, fmt.Sprintf("its copy would have the same name as %s's", filepath.Base(other))})
				continue
			}
			outs[key] = t.Path
			j := Job{Track: t, Album: a, Out: out, Estimate: encode.Estimate(t.Info, t.Size, o.Target)}
			if strings.EqualFold(out, t.Path) {
				if !o.Delete {
					p.Left = append(p.Left, LeftOut{t.Path, SameName})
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
	}
	return p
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
