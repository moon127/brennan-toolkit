// Package drive finds a player's drive and writes albums to it in play order
// (SY-1, SY-2, SY-5, SY-6, SY-11, SY-16, SY-17). It is device-neutral: where
// albums go and what the drive must hold come from a device.Profile (D16).
//
// The JB7 plays a folder's tracks in directory-entry order (plan §2.0.1), so an
// album is always written whole, into a folder made fresh for it, one file at a
// time in play order: the album's info file first (as the JB7 does), then each
// track, flushed to the drive before the next begins. A changed album is
// deleted and written again, never patched.
//
// macOS makes an AppleDouble "._name" file beside every file it creates on a
// FAT drive (the kernel tags new files with com.apple.provenance). Each one is
// deleted as soon as its file is closed, before the next file is created, so
// the slot it frees is the next file's or lies after every track: the order
// holds (tested on a FAT32 image, D31).
package drive

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/moon127/brennan-toolkit/internal/device"
)

// Errors a caller tells apart.
var (
	// ErrNoMusicDir: the drive has no music folder made by the player (D15).
	ErrNoMusicDir = errors.New("no music folder made by the player")
	// ErrNotFAT: the drive isn't formatted FAT32 (or FAT16).
	ErrNotFAT = errors.New("drive isn't FAT32")
	// ErrUnknownFormat: the OS doesn't say what the drive's file system is (a
	// drive shared into a virtual machine, WSL or a Chromebook's Linux).
	ErrUnknownFormat = errors.New("can't tell how the drive is formatted")
	// ErrInsideMusic: the path given is inside the music folder, not the drive.
	ErrInsideMusic = errors.New("that's inside the drive's music folder")
	// ErrExists: the album is already on the drive, and Options.Existing is Stop.
	ErrExists = errors.New("album already on the drive")
)

// volume and volumeOf are volumeInfo and volumeID, replaceable in tests.
var (
	volume   = volumeInfo
	volumeOf = volumeID
)

// FreeSpace is the space free on the disk holding path.
func FreeSpace(path string) (uint64, error) {
	_, free, err := volume(path)
	return free, err
}

// Drive is a checked drive, ready for albums.
type Drive struct {
	Root    string // the drive's top folder
	Music   string // where album folders go: Root plus the profile's MusicDir
	Format  string // the file system, as the OS names it ("msdos", "vfat", "FAT32")
	Free    uint64 // bytes free when checked
	Profile device.Profile
	// ShortNamesLong: a short lowercase name written here (such as "id") gets
	// a FAT long-name entry, which a LongNamesOnly player needs to find it
	// (plan §2.0). From ShortNamesGetLongEntries.
	ShortNamesLong bool
	// Warnings are worth showing before writing, but don't stop it: for
	// example, the player's folders look as if a computer made them.
	Warnings []string
}

// ShortNamesGetLongEntries says whether this computer's FAT driver gives a
// short lowercase name such as "id" a long-name entry. Linux's vfat does (its
// default shortname=mixed); macOS and Windows store such a name as a short
// entry alone, so a JB7 can't find it, and reads an "id" file written there
// as an unplayable track (live test, 2026-12-23; plan §2.0, D55).
var ShortNamesGetLongEntries = runtime.GOOS == "linux"

// Open checks that path is a drive the profile's player can read, and finds its
// music folder. path may be the drive itself or any folder of the music path
// on it (a JB7 drive's hardfi or hardfi/music). It never creates folders: the
// player must have made them (D15, SY-11).
func Open(path string, p device.Profile) (*Drive, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("%s isn't a folder", path)
	}
	root := abs
	if st, err := os.Stat(p.MusicPath(abs)); err != nil || !st.IsDir() {
		root = rootOf(abs, p.MusicDir) // given a folder of the music path, not the drive
	}
	music := p.MusicPath(root)
	if st, err := os.Stat(music); err != nil || !st.IsDir() {
		for dir := filepath.Dir(abs); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
			if st, err := os.Stat(p.MusicPath(dir)); err == nil && st.IsDir() && strings.HasPrefix(abs, p.MusicPath(dir)) {
				return nil, fmt.Errorf("%s: %w; give the drive itself (%s)", path, ErrInsideMusic, dir)
			}
		}
		return nil, fmt.Errorf("%s: %w (%s)", root, ErrNoMusicDir, filepath.Join(p.MusicDir...))
	}
	format, free, err := volume(music)
	if err != nil {
		return nil, fmt.Errorf("%s: can't read the drive's format: %w", root, err)
	}
	switch {
	case IsFAT(format):
	case format == "" || format == "other" || format == "fuse" || format == "9p" || format == "virtiofs":
		return nil, fmt.Errorf("%s (%s): %w", root, format, ErrUnknownFormat)
	default:
		return nil, fmt.Errorf("%s is %s: %w", root, format, ErrNotFAT)
	}
	// The top folder must be on the same drive: tidying and ejecting act on it.
	// (A music folder that's a link to another drive isn't the player's.)
	if a, err := volumeOf(root); err != nil {
		return nil, fmt.Errorf("%s: can't read the drive: %w", root, err)
	} else if b, err := volumeOf(music); err != nil || a != b {
		return nil, fmt.Errorf("%s: %w (%s is on another drive)", root, ErrNoMusicDir, filepath.Join(p.MusicDir...))
	}
	d := &Drive{Root: root, Music: music, Format: format, Free: free, Profile: p, ShortNamesLong: shortNamesLongAt(music)}
	d.Warnings = madeByComputer(root, p.MusicDir)
	return d, nil
}

// rootOf: the drive root, when abs is a folder of the music path (matched from
// the end, ignoring case as FAT does), or abs itself.
func rootOf(abs string, musicDir []string) string {
	for n := len(musicDir); n > 0; n-- {
		dir, ok := abs, true
		for i := n - 1; i >= 0 && ok; i-- {
			ok = strings.EqualFold(filepath.Base(dir), musicDir[i])
			dir = filepath.Dir(dir)
		}
		if ok {
			return dir
		}
	}
	return abs
}

// IsFAT reports whether an OS's name for a file system means FAT12, 16 or 32.
func IsFAT(format string) bool {
	switch strings.ToLower(format) {
	case "msdos", "vfat", "fat", "fat12", "fat16", "fat32":
		return true
	}
	return false
}

// fatZero is before any date an OS writes: the JB7 writes none (FAT's zero
// date reads back as 1980 or earlier), while a computer writes the time.
var fatZero = time.Date(1981, 1, 1, 0, 0, 0, 0, time.UTC)

// madeByComputer warns when the top folder of the music path carries a real
// date. The JB7 writes no dates, so it was probably made by a computer, and the
// JB7 may not see it (plan §2.0, R1). A heuristic: SY-13 is the exact check.
// Only the top folder is looked at: adding albums can date the folder they go
// in (Linux updates a folder's time when an entry is added).
func madeByComputer(root string, musicDir []string) []string {
	if len(musicDir) == 0 {
		return nil
	}
	dir := filepath.Join(root, musicDir[0])
	if st, err := os.Stat(dir); err == nil && st.ModTime().After(fatZero) {
		return []string{fmt.Sprintf("%s has a date (%s), so a computer may have made it, not the player", dir,
			st.ModTime().Format("2006-01-02"))}
	}
	return nil
}

// Has reports whether an album folder of this name is on the drive.
func (d *Drive) Has(dir string) bool {
	st, err := os.Lstat(filepath.Join(d.Music, dir))
	return err == nil && st.IsDir()
}

// Album is one album folder to write.
type Album struct {
	Dir   string // the folder's name, in the music folder
	Info  []byte // the profile's info file (a JB7 "id" file); nil for none
	Files []File // in play order
	// Match is the info file it would have, never written: when Info is nil
	// (the player can't read one written from here), it still tells the same
	// album on the drive from another (D55).
	Match []byte
}

// File is one track: copied from Source to Name.
type File struct {
	Source string
	Name   string
	Size   int64 // Source's size, for progress and the check after copying
}

// Size is the album's total bytes.
func (a Album) Size() int64 {
	n := int64(len(a.Info))
	for _, f := range a.Files {
		n += f.Size
	}
	return n
}

// Existing says what to do with an album already on the drive (SY-5).
type Existing int

// What to do with an album already on the drive.
const (
	Skip    Existing = iota // leave it, and write nothing
	Replace                 // delete it, then write the album whole (SY-16)
	Stop                    // return ErrExists
)

// Options control WriteAlbum.
type Options struct {
	Existing Existing
	// Pause between files (SY-1). It may not be needed: directory order is set
	// by the writes themselves (live test L-2).
	Pause time.Duration
	// Progress, if set, hears about each file as it starts and as it ends.
	Progress func(Progress)
}

// Progress is one step of a write.
type Progress struct {
	Album  string
	File   string
	Index  int // 1-based, of Total
	Total  int
	Size   int64
	Copied bool // false when it starts, true once it's on the drive
}

// Result says what WriteAlbum did.
type Result int

// What WriteAlbum did.
const (
	Written  Result = iota // a new album
	Replaced               // an album that was there, written again
	Skipped                // already there, left alone
)

// Unfinished is the folder an album is written into before it gets its own
// name, so an album only ever appears under its name complete, and a copy being
// replaced stays until the new one is whole. A leftover from an interrupted run
// is removed when the next album is written.
const Unfinished = "Brennan Toolkit unfinished album"

// ErrSwap: the new album was written completely, but putting it in place of the
// old one failed. The error says where each copy is.
var ErrSwap = errors.New("the new copy couldn't be put in place")

// WriteAlbum writes one album to the drive, whole and in order. It writes into
// the Unfinished folder, checks it holds exactly the album, then (for Replace)
// deletes the old copy and renames the new one into place. On an error or
// cancel before that, it removes what it wrote and the drive is as it was.
func (d *Drive) WriteAlbum(ctx context.Context, a Album, opt Options) (Result, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if err := checkName(a.Dir); err != nil {
		return 0, err
	}
	dir := filepath.Join(d.Music, a.Dir)
	result := Written
	if st, err := os.Lstat(dir); err == nil {
		switch {
		case !st.IsDir():
			return 0, fmt.Errorf("%s: %w, and isn't a folder", dir, ErrExists)
		case opt.Existing == Skip:
			return Skipped, nil
		case opt.Existing == Stop:
			return 0, fmt.Errorf("%s: %w", dir, ErrExists)
		}
		result = Replaced
	} else if !errors.Is(err, fs.ErrNotExist) {
		return 0, err
	}
	tmp := filepath.Join(d.Music, Unfinished)
	if err := os.RemoveAll(tmp); err != nil {
		return 0, fmt.Errorf("can't remove %s, left by an earlier run: %w", tmp, err)
	}
	if err := os.Mkdir(tmp, 0o755); err != nil {
		return 0, err
	}
	if err := d.write(ctx, tmp, a, opt); err != nil {
		if rmErr := os.RemoveAll(tmp); rmErr != nil {
			err = fmt.Errorf("%w (and the unfinished copy in %s couldn't be removed: %w)", err, tmp, rmErr)
		}
		return 0, err
	}
	if result == Replaced {
		if err := os.RemoveAll(dir); err != nil {
			return 0, fmt.Errorf("%w: the old copy in %s couldn't be removed, and may be partly deleted; "+
				"the new copy is complete in %s: %w", ErrSwap, dir, tmp, err)
		}
	}
	if err := os.Rename(tmp, dir); err != nil {
		old := ""
		if result == Replaced {
			old = " (the old copy was already removed)"
		}
		return 0, fmt.Errorf("%w: the new copy is complete in %s, but couldn't be renamed to %s%s: %w",
			ErrSwap, tmp, a.Dir, old, err)
	}
	for _, name := range []string{Unfinished, a.Dir} {
		if err := removeDouble(d.Music, name); err != nil {
			return 0, err
		}
	}
	return result, nil
}

func (d *Drive) write(ctx context.Context, dir string, a Album, opt Options) error {
	if err := removeDouble(d.Music, Unfinished); err != nil {
		return err
	}
	want := map[string]bool{}
	if a.Info != nil && d.Profile.IDFile != "" {
		if err := writeFile(ctx, dir, d.Profile.IDFile, strings.NewReader(string(a.Info)), int64(len(a.Info))); err != nil {
			return err
		}
		want[d.Profile.IDFile] = true
	}
	for i, f := range a.Files {
		if err := checkName(f.Name); err != nil {
			return err
		}
		step := Progress{Album: a.Dir, File: f.Name, Index: i + 1, Total: len(a.Files), Size: f.Size}
		if opt.Progress != nil {
			opt.Progress(step)
		}
		if err := copyFile(ctx, dir, f); err != nil {
			return err
		}
		want[f.Name] = true
		if opt.Progress != nil {
			step.Copied = true
			opt.Progress(step)
		}
		if i < len(a.Files)-1 && opt.Pause > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(opt.Pause):
			}
		}
	}
	return tidy(dir, want)
}

// tidy checks the album folder holds exactly the files written: a "._" file
// macOS made late (after its file was closed) is removed, as it would be a
// stray entry (it lands after the tracks: each freed slot was reused), and
// anything else unexpected fails the album.
func tidy(dir string, want map[string]bool) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	found := 0
	for _, e := range entries {
		switch name := e.Name(); {
		case want[name]:
			found++
		case strings.HasPrefix(name, "._") && !e.IsDir():
			if err := os.Remove(filepath.Join(dir, name)); err != nil {
				return fmt.Errorf("can't remove the macOS ._ file: %w", err)
			}
		default:
			return fmt.Errorf("%s: unexpected %q in the album folder", dir, name)
		}
	}
	if found != len(want) {
		return fmt.Errorf("%s: %d of %d files are there", dir, found, len(want))
	}
	return nil
}

// Find returns the folder on the drive holding the album a would write: a.Dir,
// or a numbered "a.Dir (n)" given to it when its name was taken (see Holds),
// or the same name with or without a "[...]" suffix ("Artist   Album [DL]"
// added once with a suffix and once without); "" when it isn't on the drive.
// Two different suffixes ("[CD]" and "[DL]") are told apart: they're kept as
// different copies of an album.
func (d *Drive) Find(a Album) string {
	entries, err := os.ReadDir(d.Music)
	if err != nil {
		return ""
	}
	base, suffix := splitName(a.Dir)
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() {
			continue
		}
		// The name as it is, and without a " (n)" (which may be the album's
		// own, as in "Live (1999)").
		for _, n := range []string{name, numberMark.ReplaceAllString(name, "")} {
			if b, s := splitName(n); strings.EqualFold(b, base) && (s == "" || suffix == "" || strings.EqualFold(s, suffix)) {
				if d.Holds(name, a) {
					return name
				}
				break
			}
		}
	}
	return ""
}

var (
	numberMark  = regexp.MustCompile(` \([0-9]+\)$`)
	bracketTail = regexp.MustCompile(`(?:\s*\[[^\[\]]*\])+$`)
)

// splitName splits a folder name into its name and its trailing "[...]" suffix.
func splitName(name string) (base, suffix string) {
	suffix = bracketTail.FindString(name)
	return name[:len(name)-len(suffix)], strings.TrimSpace(suffix)
}

// Holds reports whether the folder dir on the drive holds the same album as a,
// rather than another album that got the same name (two untagged albums are
// both "Unknown Artist   Unknown Album"): their info files' first lines
// (artist and album) match, or at least half of a's track names are there.
// The track names count even when the info files differ, as an album's info
// file may come from somewhere else each time (its tags, then MusicBrainz).
func (d *Drive) Holds(dir string, a Album) bool {
	path := filepath.Join(d.Music, dir)
	key := a.Info
	if key == nil {
		key = a.Match
	}
	if d.Profile.IDFile != "" && key != nil {
		if b, err := os.ReadFile(filepath.Join(path, d.Profile.IDFile)); err == nil &&
			strings.EqualFold(firstLine(b), firstLine(key)) {
			return true
		}
	}
	there := 0
	for _, f := range a.Files {
		if st, err := os.Lstat(filepath.Join(path, f.Name)); err == nil && st.Mode().IsRegular() {
			there++
		}
	}
	return there > 0 && there*2 >= len(a.Files)
}

func firstLine(b []byte) string {
	line, _, _ := strings.Cut(string(b), "\n")
	return strings.TrimSpace(line)
}

// checkName refuses a name that isn't one plain folder entry, or that Windows
// would read as another name (a trailing dot or space is dropped there).
func checkName(name string) error {
	if name == "" || name == "." || name == ".." || name == Unfinished || strings.ContainsAny(name, `/\:`) ||
		strings.HasPrefix(name, "._") || strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") ||
		strings.IndexFunc(name, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0 {
		return fmt.Errorf("drive: bad name %q", name)
	}
	return nil
}

func copyFile(ctx context.Context, dir string, f File) error {
	src, err := os.Open(f.Source)
	if err != nil {
		return err
	}
	defer src.Close() //nolint:errcheck // read-only
	st, err := src.Stat()
	if err != nil {
		return err
	}
	if f.Size != 0 && st.Size() != f.Size {
		return fmt.Errorf("%s changed since it was read (%d bytes, was %d)", f.Source, st.Size(), f.Size)
	}
	return writeFile(ctx, dir, f.Name, src, st.Size())
}

// chunk is how much is copied between checks for a cancel: a fraction of a
// second on even a slow USB stick.
const chunk = 1 << 20

// writeFile creates name in dir (it must be new), copies size bytes into it,
// flushes it to the drive, and removes the AppleDouble file macOS made for it.
func writeFile(ctx context.Context, dir, name string, r io.Reader, size int64) error {
	path := filepath.Join(dir, name)
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	n, err := copyCtx(ctx, out, r)
	if err == nil && n != size {
		err = fmt.Errorf("%s: wrote %d bytes of %d", path, n, size)
	}
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if st, err := os.Stat(path); err != nil {
		return err
	} else if st.Size() != size {
		return fmt.Errorf("%s: %d bytes on the drive, want %d", path, st.Size(), size)
	}
	return removeDouble(dir, name)
}

func copyCtx(ctx context.Context, w io.Writer, r io.Reader) (int64, error) {
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		n, err := io.CopyN(w, r, chunk)
		total += n
		if errors.Is(err, io.EOF) {
			return total, nil
		}
		if err != nil {
			return total, err
		}
	}
}

// removeDouble removes the "._name" file macOS writes beside name, if any.
func removeDouble(dir, name string) error {
	if err := os.Remove(filepath.Join(dir, "._"+name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("can't remove the macOS ._ file: %w", err)
	}
	return nil
}
