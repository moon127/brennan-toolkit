// Package device describes the players Brennan Toolkit writes to: where music
// goes, which formats they play, and how albums and tracks are named (D16). The
// engine stays device-neutral and asks a Profile; the B2, B3 and BB1 get their
// own profiles later (D17).
package device

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/moon127/brennan-toolkit/internal/layout"
)

// Stand-ins for empty tags, so a name never loses its artist or album part.
const (
	UnknownArtist = "Unknown Artist"
	UnknownAlbum  = "Unknown Album"
	UnknownTrack  = "Unknown Track"
)

// Profile is one player's rules. Get one from JB7 or ByID: each call returns a
// fresh copy, so changing one can't change it for anyone else.
type Profile struct {
	// ID names the profile in settings and on the command line, e.g. "jb7".
	ID string
	// Name is the player's name as users know it, e.g. "Brennan JB7".
	Name string
	// MusicDir is the path to the album folders, from the drive's root. The player
	// itself must create it (D15): the toolkit only writes inside an existing one.
	MusicDir []string
	// Formats are the file extensions the player plays, lower case, without dots.
	Formats []string
	// AlbumSeparator goes between artist and album in a folder name (and between
	// artist and title in a compilation's track names).
	AlbumSeparator string
	// VariousArtists is the artist name for compilations.
	VariousArtists string
	// Replace maps characters the player can't use to what replaces them, applied
	// to every folder and file name it gets.
	Replace map[rune]string
}

// JB7 is the Brennan JB7, as its own backups show (plan §2.0.1, D19).
func JB7() Profile {
	return Profile{
		ID:             "jb7",
		Name:           "Brennan JB7",
		MusicDir:       []string{"hardfi", "music"},
		Formats:        []string{"wav", "mp3"},
		AlbumSeparator: "   ", // three spaces (LY-1)
		VariousArtists: "Various",
		Replace:        map[rune]string{'_': "-"}, // the JB7 doesn't support "_" (LY-2)
	}
}

// Profiles lists every supported player.
func Profiles() []Profile { return []Profile{JB7()} }

// ByID returns the profile with this ID.
func ByID(id string) (Profile, bool) {
	for _, p := range Profiles() {
		if p.ID == id {
			return p, true
		}
	}
	return Profile{}, false
}

// Plays reports whether the player plays files with this extension (with or
// without the dot, any case).
func (p Profile) Plays(ext string) bool {
	return slices.Contains(p.Formats, strings.ToLower(strings.TrimPrefix(ext, ".")))
}

// MusicPath is MusicDir under root.
func (p Profile) MusicPath(root string) string {
	return filepath.Join(append([]string{root}, p.MusicDir...)...)
}

// part cleans one tag value for this player: layout.Clean, then its
// replacements (cleaned again, in case a replacement is a space). A value that
// cleans to nothing, or only dots, becomes the stand-in.
func (p Profile) part(s, standIn string) string {
	var b strings.Builder
	for _, r := range layout.Clean(s) {
		if rep, ok := p.Replace[r]; ok {
			b.WriteString(rep)
		} else {
			b.WriteRune(r)
		}
	}
	if c := layout.Clean(b.String()); strings.Trim(c, ". ") != "" {
		return c
	}
	return standIn
}

// maxSuffixUnits caps an album suffix such as "[DL]", so it can't crowd out the
// artist and title.
const maxSuffixUnits = 64

// budget is the room for a name's variable parts, after its fixed parts and
// the room Taken may need for a " (2)" mark.
func budget(fixed ...string) int {
	return layout.MaxNameUnits - layout.MarkRoom - layout.Units(strings.Join(fixed, ""))
}

// fit shortens s to n units; if that leaves only dots or spaces, it's the
// stand-in (shortened too) instead, so a part never disappears.
func fit(s string, n int, standIn string) string {
	if f := layout.Fit(s, n); strings.Trim(f, ". ") != "" || standIn == "" {
		return f
	}
	return layout.Fit(standIn, n)
}

// fitPair shortens a and b so that both fit in n units, cutting b (the title)
// first but leaving it at least half, then a.
func fitPair(a, b string, n int, standInA, standInB string) (string, string) {
	if layout.Units(a)+layout.Units(b) <= n {
		return a, b
	}
	b = fit(b, max(n-layout.Units(a), n/2), standInB)
	a = fit(a, n-layout.Units(b), standInA)
	return a, b
}

// Album identifies an album folder on the player.
type Album struct {
	Artist      string // album artist; ignored for compilations
	Title       string
	Compilation bool
	Disc        int    // 0 for a single-disc album; otherwise this disc's number (LY-3)
	Suffix      string // optional, e.g. "[DL]" (LY-4)
}

// AlbumPath is the album's folder under MusicDir, as path segments (one for the
// JB7). A player with nested Artist/Album folders returns two.
func (p Profile) AlbumPath(a Album) []string { return []string{p.AlbumDir(a)} }

// AlbumDir is the album's folder name: "Artist   Album", "Various   Album" for a
// compilation, plus " CD<n>" for one disc of several and an optional suffix
// (LY-1..LY-4). A long name is shortened in the title, then the artist, so the
// disc number and suffix (up to 64 units) always survive. Claim it among the
// folder's other names with layout.Taken.ClaimDir.
func (p Profile) AlbumDir(a Album) string {
	artist := p.part(a.Artist, UnknownArtist)
	if a.Compilation {
		artist = p.VariousArtists
	}
	title := p.part(a.Title, UnknownAlbum)
	tail := ""
	if a.Disc > 0 {
		tail = fmt.Sprintf(" CD%d", a.Disc)
	}
	if s := layout.Fit(p.part(a.Suffix, ""), maxSuffixUnits); s != "" {
		tail += " " + s
	}
	artist, title = fitPair(artist, title, budget(p.AlbumSeparator, tail), UnknownArtist, UnknownAlbum)
	return layout.Finish(artist+p.AlbumSeparator+title+tail, "")
}

// Track identifies a track file on the player.
type Track struct {
	Title       string
	Artist      string // the track's own artist, used in compilations
	Number      int    // track number, used only when Numbered
	Compilation bool
	Numbered    bool   // "NN Title" (the old tools' style) instead of the JB7's own
	Ext         string // e.g. "mp3", with or without the dot
}

// TrackFile is the track's file name, the JB7's own style by default (LY-10):
// "Title.mp3", or "Track Artist   Title.mp3" on a compilation. Numbered gives
// "NN Title.mp3"; play order comes from copy order either way (D5). Titles can
// repeat ("Intro"), so claim the result among the album's other names with
// layout.Taken.ClaimFile.
func (p Profile) TrackFile(t Track) string {
	title := p.part(t.Title, UnknownTrack)
	head := ""
	if t.Numbered && t.Number > 0 {
		head = fmt.Sprintf("%02d ", t.Number)
	}
	ext := p.part(strings.ToLower(strings.TrimPrefix(t.Ext, ".")), "")
	dot := ""
	if ext != "" {
		dot = "." + ext
	}
	var name string
	if artist := p.part(t.Artist, ""); t.Compilation && artist != "" {
		artist, title = fitPair(artist, title, budget(head, p.AlbumSeparator, dot), UnknownArtist, UnknownTrack)
		name = artist + p.AlbumSeparator + title
	} else {
		name = fit(title, budget(head, dot), UnknownTrack)
	}
	return layout.Finish(head+name, ext)
}
