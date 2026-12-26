// Package device describes the players Brennan Toolkit writes to: where music
// goes, which formats they play, and how albums and tracks are named (D16). The
// engine stays device-neutral and asks a Profile; the B2, B3 and BB1 get their
// own profiles later (D17).
package device

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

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
	// Lossless is the format a lossless track the player can't play becomes,
	// to keep it lossless (as an encode format name: "cdwav", or "flac" for a
	// player that plays FLAC but not, say, Apple Lossless). Lossy ones become
	// MP3, which every player plays.
	Lossless string
	// AlbumSeparator goes between artist and album in a folder name (and between
	// artist and title in a compilation's track names).
	AlbumSeparator string
	// VariousArtists is the artist name for compilations.
	VariousArtists string
	// Replace maps characters the player can't use to what replaces them, applied
	// to every folder and file name it gets.
	Replace map[rune]string
	// LongNamesOnly: the player finds files only through FAT long-name entries,
	// so a track name an OS would store as a short name alone gets its number
	// in front, which makes it long (plan §2.0).
	LongNamesOnly bool
	// ASCIIOnly: names and the IDFile are spelled in plain ASCII ("Bjork"), as
	// the player's own CD database is (plan §2.0.1).
	ASCIIOnly bool
	// IDFile names the album information file the player reads; "" for none.
	IDFile string
	// LineEnd ends every line of the IDFile.
	LineEnd string

	// Nested: albums go in an artist folder, "Artist/Album", not one
	// "Artist   Album" folder.
	Nested bool
	// TrackSeparator goes between artist and title in a compilation's track
	// names; "" means AlbumSeparator.
	TrackSeparator string
	// Numbered: the player plays tracks in the order of their names, so every
	// track name starts with its number ("01 Title").
	Numbered bool
	// DiscFormat names one disc of several, after the album's title (a
	// fmt verb for the number).
	DiscFormat string
	// MaxName is the longest name the player takes, in UTF-16 units (FAT's
	// own limit, layout.MaxNameUnits, when 0).
	MaxName int
	// MakeMusicDir: the toolkit may make the MusicDir folders when they're
	// missing (never for the JB7, D15).
	MakeMusicDir bool
	// Paced: the player plays in the order files were written, so they're
	// written one at a time, in order, with an optional pause (the JB7).
	Paced bool
	// Load is the player's menu that reads the drive's new albums in.
	Load string
	// Cover is the name of the album's picture written beside its tracks
	// (a JPEG), or "" for none; CoverSide is the most pixels it may be across
	// and down (a bigger one is made smaller).
	Cover     string
	CoverSide int
	// MaxDrive is the biggest drive the player reads, in bytes (0: no limit
	// known), and MBR says it reads only drives with the Master Boot Record
	// partition scheme: a drive that breaks either is warned about.
	MaxDrive uint64
	MBR      bool
	// Guide is the title of the docs page for adding albums, named in
	// warnings.
	Guide string
	// Share: the drive is the player's own network share, whose top is its
	// music folder (MusicDir is empty): it must be on a network drive, isn't
	// checked as a USB drive is (FAT32, size, scheme), and isn't ejected (D75).
	Share bool
	// Tested names the player of the profile its rules were tried on ("BB1"),
	// and Untried the ones they haven't been yet ("B2, B3 or B3+"), so the app
	// and add say so; Untried is "" when every player it names was tried.
	Tested, Untried string
}

// JB7 is the Brennan JB7, as its own backups show (plan §2.0.1, D19).
func JB7() Profile {
	return Profile{
		ID:             "jb7",
		Name:           "Brennan JB7",
		MusicDir:       []string{"hardfi", "music"},
		Formats:        []string{"wav", "mp3"},
		Lossless:       "cdwav",
		AlbumSeparator: "   ", // three spaces (LY-1)
		VariousArtists: "Various",
		Replace:        map[rune]string{'_': "-"}, // the JB7 doesn't support "_" (LY-2)
		LongNamesOnly:  true,
		ASCIIOnly:      true,
		IDFile:         "id",
		LineEnd:        "\r\r\n", // CR CR LF, as the JB7 writes (ID-1)
		DiscFormat:     " CD%d",
		Paced:          true,
		Load:           "USB Functions > Restore Music",
		Guide:          "Add albums to your JB7",
	}
}

// B2 is the Brennan B2, B3, B3+ and BB1, which run the same software (plan
// §2.8, D64): albums in b2Export/music/Artist/Album, as their own exports,
// tracks named "01 Title", no id files, and FLAC and M4A played as they are.
func B2() Profile {
	return Profile{
		ID:             "b2",
		Name:           "Brennan B2, B3, B3+ or BB1",
		MusicDir:       []string{"b2Export", "music"},
		Formats:        []string{"flac", "mp3", "wav", "m4a"},
		Lossless:       "flac",
		VariousArtists: "Various Artists",
		TrackSeparator: " - ",
		Nested:         true,
		Numbered:       true,
		DiscFormat:     " (Disc %d)",
		MaxName:        175, // Brennan: names "should not exceed 175 characters"
		MakeMusicDir:   true,
		Cover:          "cover.jpg", // as the player's own export has it (Q-B2-5)
		CoverSide:      500,         // Brennan: "jpg and not very much bigger than 500x500"
		MaxDrive:       2 << 40,     // Brennan: "2TB or less" (2 TiB, MBR's limit, takes any drive sold as 2 TB)
		MBR:            true,
		Guide:          "Put music on your B2, B3, B3+ or BB1",
		// Brennan's "Music Transfer & Backing Up" page; to check on the BB1 (L-B1).
		Load: "USB Functions > Import USB C (on a B3 or BB1, with the drive in USB A: USB Functions > Browse USB A, " +
			"choose the drive's b2Export folder, then Next)",
		Tested:  "BB1", // D74
		Untried: "B2, B3 or B3+",
	}
}

// B2Share is the same players written to over the network: the share their
// NAS mode offers (Settings & Tools > Maintenance > Start NAS), "music", holds the
// same Artist/Album folders as b2Export/music (L-B5, D75).
func B2Share() Profile {
	p := B2()
	p.ID = "b2-share"
	p.MusicDir = nil
	p.MakeMusicDir = false
	p.MaxDrive, p.MBR = 0, false
	p.Share = true
	p.Load = "Scan Disk, under Settings & Tools > Maintenance (on a B2, under Settings)"
	p.Tested, p.Untried = "", "B2, B3, B3+ or BB1" // not yet run on a real share (L-B6)
	return p
}

// Profiles lists every supported player.
func Profiles() []Profile { return []Profile{JB7(), B2(), B2Share()} }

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
	if p.ASCIIOnly {
		s = asciiName(s)
	}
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

// asciiName spells a name part in plain ASCII for a file name. A "/" in the
// tag is dropped, as Clean would, but one that comes from spelling a symbol
// ("÷", the "⁄" in "½") becomes "-", so "+-=÷×" keeps its five marks
// ("+-=-x") and "½" isn't read as "12". A name that is "÷" alone, such as Ed
// Sheeran's album, is "Divide": "-" would be taken for his album "-".
func asciiName(s string) string {
	s = layout.FixEncoding(s)
	if layout.Clean(s) == "÷" {
		return "Divide"
	}
	// NFKC first, so a full-width "／" is the tag's own slash too.
	s = strings.ReplaceAll(norm.NFKC.String(s), "/", "")
	return strings.ReplaceAll(layout.ASCII(s, ""), "/", "-")
}

// maxSuffixUnits caps an album suffix such as "[DL]", so it can't crowd out the
// artist and title.
const maxSuffixUnits = 64

// budget is the room for a name's variable parts, after its fixed parts and
// the room Taken may need for a " (2)" mark.
func (p Profile) budget(fixed ...string) int {
	return cmp.Or(p.MaxName, layout.MaxNameUnits) - layout.MarkRoom - layout.Units(strings.Join(fixed, ""))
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

// AlbumPath is the album's folder under MusicDir, as path segments: one for the
// JB7 ("Artist   Album"), two for a Nested player ("Artist", "Album").
func (p Profile) AlbumPath(a Album) []string {
	if !p.Nested {
		return []string{p.AlbumDir(a)}
	}
	return []string{p.ArtistDir(a), p.titleDir(a)}
}

// ArtistDir is a Nested player's artist folder for the album: its artist, or
// VariousArtists for a compilation.
func (p Profile) ArtistDir(a Album) string {
	if a.Compilation {
		return p.VariousArtists
	}
	// No room for a " (2)" mark: an artist's albums share its folder.
	return layout.Finish(fit(p.part(a.Artist, UnknownArtist), p.budget()+layout.MarkRoom, UnknownArtist), "")
}

// titleDir is a Nested player's album folder: the title, the disc and suffix.
func (p Profile) titleDir(a Album) string {
	tail := p.tail(a)
	return layout.Finish(fit(p.part(a.Title, UnknownAlbum), p.budget(tail), UnknownAlbum)+tail, "")
}

// tail is what follows an album's title in its folder name: the disc, then the
// suffix.
func (p Profile) tail(a Album) string {
	tail := ""
	if a.Disc > 0 {
		tail = fmt.Sprintf(cmp.Or(p.DiscFormat, " CD%d"), a.Disc)
	}
	if s := layout.Fit(p.part(a.Suffix, ""), maxSuffixUnits); s != "" {
		tail += " " + s
	}
	return tail
}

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
	tail := p.tail(a)
	artist, title = fitPair(artist, title, p.budget(p.AlbumSeparator, tail), UnknownArtist, UnknownAlbum)
	return layout.Finish(artist+p.AlbumSeparator+title+tail, "")
}

// Track identifies a track file on the player.
type Track struct {
	Title       string
	Artist      string // the track's own artist, used in compilations
	Number      int    // track number (its place in the play order): used when Numbered, or to make a name long
	Compilation bool
	Numbered    bool   // "NN Title" (the old tools' style) instead of the JB7's own
	Ext         string // e.g. "mp3", with or without the dot
	Total       int    // the tracks in its folder: 100 or more gives three-digit numbers
}

// TrackFile is the track's file name, the JB7's own style by default (LY-10):
// "Title.mp3", or "Track Artist   Title.mp3" on a compilation. Numbered gives
// "NN Title.mp3"; play order comes from copy order either way (D5). Titles can
// repeat ("Intro"), so claim the result among the album's other names with
// layout.Taken.ClaimFile.
func (p Profile) TrackFile(t Track) string {
	if p.Numbered {
		t.Numbered, t.Number = true, max(t.Number, 1)
	}
	name := p.trackFile(t)
	if p.LongNamesOnly && layout.ShortNameOnly(name) {
		t.Numbered = true
		t.Number = max(t.Number, 1)
		name = p.trackFile(t)
	}
	return name
}

func (p Profile) trackFile(t Track) string {
	title := p.part(t.Title, UnknownTrack)
	head := ""
	if t.Numbered && t.Number > 0 {
		head = fmt.Sprintf("%0*d ", map[bool]int{true: 3, false: 2}[p.Numbered && t.Total >= 100], t.Number)
	}
	ext := p.part(strings.ToLower(strings.TrimPrefix(t.Ext, ".")), "")
	dot := ""
	if ext != "" {
		dot = "." + ext
	}
	var name string
	if artist := p.part(t.Artist, ""); t.Compilation && artist != "" {
		sep := cmp.Or(p.TrackSeparator, p.AlbumSeparator)
		artist, title = fitPair(artist, title, p.budget(head, sep, dot), UnknownArtist, UnknownTrack)
		name = artist + sep + title
	} else {
		name = fit(title, p.budget(head, dot), UnknownTrack)
	}
	return layout.Finish(head+name, ext)
}

// Info is what an album's IDFile says: the album, then its tracks in play order.
type Info struct {
	Artist      string // album artist; ignored for compilations
	Title       string
	Year        string // may be ""
	Genre       string // may be ""
	Compilation bool
	Tracks      []InfoTrack
}

// InfoTrack is one track line of an IDFile.
type InfoTrack struct {
	Artist string // the track's own artist, written on compilations
	Title  string
}

// Shows reports whether the player can show s: false when s has text, but none
// the profile can write (a Japanese or Cyrillic name on an ASCII-only player).
func (p Profile) Shows(s string) bool {
	if !p.ASCIIOnly || strings.Trim(layout.Clean(layout.FixEncoding(s)), ". ") == "" {
		return true
	}
	return p.part(s, "") != ""
}

// InfoLine is s as one line of an info file: mended (FixEncoding), in plain
// ASCII when the profile needs it, with line breaks, control and format
// characters (a byte-order mark, say) and runs of spaces made single spaces,
// trimmed; standIn when nothing is left.
func (p Profile) InfoLine(s, standIn string) string {
	// Spacing first, so a line separator or byte-order mark isn't spelled "?".
	s = strings.Join(strings.FieldsFunc(layout.FixEncoding(s), func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
	}), " ")
	if p.ASCIIOnly {
		if s == "÷" {
			s = "Divide" // as in names (asciiName)
		}
		s = strings.TrimSpace(layout.ASCII(s, "?"))
	}
	if s == "" {
		return standIn
	}
	return s
}

// IDText is the album's IDFile, byte for byte as the JB7 writes its own (ID-1,
// plan §2.0.1): "Artist / Album" (or "Various / Album"), year, genre, then one
// line per track ("Track Artist / Title" on a compilation), every line ending
// LineEnd. Text keeps "/" and "?" as the JB7 does; line breaks and other control
// characters become spaces. Nil when the profile has no IDFile.
func (p Profile) IDText(in Info) []byte {
	if p.IDFile == "" {
		return nil
	}
	text := p.InfoLine
	artist := text(in.Artist, UnknownArtist)
	if in.Compilation {
		artist = p.VariousArtists
	}
	var b strings.Builder
	line := func(s string) { b.WriteString(s + p.LineEnd) }
	line(artist + " / " + text(in.Title, UnknownAlbum))
	line(text(in.Year, ""))
	line(text(in.Genre, ""))
	for _, t := range in.Tracks {
		title := text(t.Title, UnknownTrack)
		if a := text(t.Artist, ""); in.Compilation && a != "" {
			title = a + " / " + title
		}
		line(title)
	}
	return []byte(b.String())
}
