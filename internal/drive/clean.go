package drive

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// junkFiles are the files computers leave behind, which no player wants (SY-7):
// macOS's folder settings and AppleDouble files ("._Song.mp3", which hold
// Finder information a FAT drive can't store), Windows' thumbnail cache.
var junkFiles = map[string]bool{".ds_store": true, ".localized": true, "thumbs.db": true} //nolint:misspell // macOS's file name

// junkDirs, at the drive's top: macOS's file-change log and search index,
// written as soon as the drive is mounted (§2.0.1 #7). They hold no user files.
var junkDirs = []string{".fseventsd", ".Spotlight-V100"}

// trashDir is macOS's Trash for the drive: removed only when it holds no files,
// as those may be music the user put in the Trash and still wants.
const trashDir = ".Trashes"

// removeFile is os.Remove, replaceable in tests.
var removeFile = os.Remove

func junkFile(name string) bool {
	return junkFiles[strings.ToLower(name)] || strings.HasPrefix(name, "._")
}

// appleDouble is the start of every AppleDouble ("._") file.
var appleDouble = []byte{0x00, 0x05, 0x16, 0x07}

// isJunk: a junk file by name and, for a "._" file, by its contents too, so a
// file of the user's that happens to start with "._" is kept.
func isJunk(path string, e fs.DirEntry) bool {
	if !e.Type().IsRegular() || !junkFile(e.Name()) {
		return false
	}
	if !strings.HasPrefix(e.Name(), "._") {
		return true
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close() //nolint:errcheck // read only
	head := make([]byte, len(appleDouble))
	_, err = io.ReadFull(f, head)
	return err == nil && bytes.Equal(head, appleDouble)
}

// Cleaned is what Clean did.
type Cleaned struct {
	Removed []string // paths under Root, with "/"
	// Failed are things that couldn't be removed, with why: worth showing, but
	// harmless to the player.
	Failed []string
	// TrashFiles counts the files in the drive's Trash, which is kept.
	TrashFiles int
	// Protected are the system folders at the drive's top that the computer
	// wouldn't let go of (macOS guards .Spotlight-V100 and .Trashes while the
	// drive is mounted): left, and not worth showing, as the player never
	// looks outside its music folder.
	Protected []string
}

// Clean removes the junk computers leave on the drive (SY-7): junk files
// anywhere in the music folder and at the drive's top, the system folders at
// its top, and its Trash when empty. It removes regular files and those
// folders only, never follows links, and touches nothing else: no music, and
// no folder of the user's. Deleting a file inside an album folder leaves a gap
// in its directory, which the player skips: the tracks' order is unchanged.
func (d *Drive) Clean() Cleaned {
	var c Cleaned
	rel := func(p string) string {
		r, err := filepath.Rel(d.Root, p)
		if err != nil {
			return p
		}
		return filepath.ToSlash(r)
	}
	remove := func(p string) {
		err := removeFile(p)
		if errors.Is(err, fs.ErrNotExist) {
			return // gone already: macOS removes a file's "._" partner with it
		}
		if err != nil {
			c.Failed = append(c.Failed, rel(p)+": "+reason(err))
			return
		}
		c.Removed = append(c.Removed, rel(p))
	}
	// The drive's top: junk files only.
	if entries, err := os.ReadDir(d.Root); err == nil {
		for _, e := range entries {
			if p := filepath.Join(d.Root, e.Name()); isJunk(p, e) {
				remove(p)
			}
		}
	}
	// The music path: every folder from the drive's top down to the music
	// folder (hardfi holds a ._music or .DS_Store too), then all of it.
	dir := d.Root
	for _, part := range d.Profile.MusicDir {
		dir = filepath.Join(dir, part)
		if dir == d.Music {
			break
		}
		if entries, err := os.ReadDir(dir); err == nil {
			for _, e := range entries {
				if p := filepath.Join(dir, e.Name()); isJunk(p, e) {
					remove(p)
				}
			}
		}
	}
	// On a player's share, the music folder is its top, and the player's whole
	// library is below it: not walked (slow over Wi-Fi, and not ours to tidy).
	// The albums written lost their ._ files as they were written (D75).
	if !d.Profile.Share {
		_ = filepath.WalkDir(d.Music, func(p string, e fs.DirEntry, err error) error {
			if err != nil {
				return nil // unreadable: leave it
			}
			if isJunk(p, e) {
				remove(p)
			}
			return nil
		})
	}
	// System folders at the top.
	for _, name := range junkDirs {
		p := filepath.Join(d.Root, name)
		if st, err := os.Lstat(p); err != nil || !st.IsDir() {
			continue
		}
		if err := os.RemoveAll(p); err != nil {
			c.system(name, err)
			continue
		}
		c.Removed = append(c.Removed, name)
	}
	// The Trash, if it has no files in it but junk.
	p := filepath.Join(d.Root, trashDir)
	if st, err := os.Lstat(p); err == nil && st.IsDir() {
		_ = filepath.WalkDir(p, func(path string, e fs.DirEntry, err error) error {
			if err == nil && !e.IsDir() && !isJunk(path, e) {
				c.TrashFiles++
			}
			return nil
		})
		if c.TrashFiles == 0 {
			if err := os.RemoveAll(p); err != nil {
				c.system(trashDir, err)
			} else {
				c.Removed = append(c.Removed, trashDir)
			}
		}
	}
	return c
}

// system notes a system folder at the drive's top that couldn't be removed:
// Protected when the computer refuses, else Failed.
func (c *Cleaned) system(name string, err error) {
	if errors.Is(err, fs.ErrPermission) {
		c.Protected = append(c.Protected, name)
		return
	}
	c.Failed = append(c.Failed, name+": "+reason(err))
}

// reason is an error without the path it names.
func reason(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}
