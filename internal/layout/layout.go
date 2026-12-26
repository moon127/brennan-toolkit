// Package layout holds device-neutral naming helpers: cleaning tag text into
// FAT32-safe name parts, fitting names to FAT32's length limit, keeping names
// unique, and reading track numbers, disc prefixes and "Artist   Album" folder
// names (LY-3, LY-5..LY-8). Device rules, such as the JB7's three-space album
// folders and its ban on "_", live in package device (D16).
//
// Names are built from parts: each tag value goes through Clean on its own, the
// parts are shortened with Fit, joined, and finished with Finish. Cleaning the
// parts before joining matters: dropping "/" from "AC / DC" after joining would
// leave two spaces, which reads back as an "Artist   Album" separator.
package layout

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/unicode/norm"
)

// MaxNameUnits is FAT32's limit for one long file name, in UTF-16 code units.
const MaxNameUnits = 255

// MarkRoom is the room name builders leave for Taken's " (2)" mark (up to
// " (9999)"), so making a name unique never cuts its end.
const MarkRoom = 7

// fatIllegal are the characters FAT32 doesn't allow in names. They're dropped,
// as the JB7 itself does ("What Do I Do Now?" becomes "What Do I Do Now.wav").
const fatIllegal = `"*/:<>?\|`

// reserved are names Windows can't create on any drive, with or without an
// extension ("NUL.tar.gz" counts as NUL).
var reserved = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true,
	"COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true,
	"LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
	"COM¹": true, "COM²": true, "COM³": true, "LPT¹": true, "LPT²": true, "LPT³": true,
}

// Clean turns one tag value into a safe name part (LY-8):
//   - text that isn't valid UTF-8 is read as Windows-1252, which is what old ID3v1
//     tags hold ("Bj\xf6rk" becomes "Björk");
//   - it's normalised to NFC, so macOS's decomposed names match;
//   - FAT32-illegal characters, control characters and invisible format
//     characters (byte-order marks, zero-width and direction marks) are dropped;
//   - whitespace is collapsed to single spaces and trimmed, so no part can fake a
//     separator made of spaces.
//
// The result can be empty: the caller picks a stand-in such as "Unknown Artist".
func Clean(s string) string {
	s = norm.NFC.String(FixEncoding(s))
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.IsSpace(r):
			b.WriteRune(' ')
		case keepFormat(r):
			b.WriteRune(r)
		case unicode.Is(unicode.Cc, r), unicode.Is(unicode.Cf, r), r == utf8.RuneError,
			strings.ContainsRune(fatIllegal, r):
			// dropped
		default:
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// keepFormat: the invisible characters that change what text means, so stay:
// zero-width joiner and non-joiner (emoji sequences, Persian and Indic spelling)
// and the tag characters of subdivision flags such as England's.
func keepFormat(r rune) bool {
	return r == '\u200c' || r == '\u200d' || (r >= 0xe0020 && r <= 0xe007f)
}

// FixEncoding reads each byte that isn't part of valid UTF-8 as Windows-1252, and
// keeps the valid parts: "Björk\xff" becomes "Björkÿ", not "BjÃ¶rkÿ". Old ID3v1
// and some Vorbis tags are Latin-1; ffprobe passes them through as raw bytes
// when asked to (probe does).
func FixEncoding(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			r = charmap.Windows1252.DecodeByte(s[i])
		}
		b.WriteRune(r)
		i += size
	}
	return b.String()
}

// Units is the length of s in UTF-16 code units, as FAT32 counts it.
func Units(s string) int { return len(utf16.Encode([]rune(s))) }

// Fit shortens s to at most n UTF-16 units without splitting a character, and
// trims any space or dot left at the cut.
func Fit(s string, n int) string {
	if Units(s) <= n {
		return s
	}
	used := 0
	for i, r := range s {
		w := utf16.RuneLen(r)
		if used+w > n {
			return strings.TrimRight(s[:i], " .")
		}
		used += w
	}
	return s
}

// Finish makes a joined name usable as one file or folder name: no leading dots
// or spaces (macOS and Linux hide dot names, and "._" names are AppleDouble
// clutter), no trailing dots or spaces, not a Windows reserved name, and within
// MaxNameUnits. ext ("mp3", or "" for a folder) is kept whole. Callers fit the
// parts first, so the cut here is only a backstop.
func Finish(name, ext string) string {
	name = strings.TrimLeft(name, " .")
	name = strings.TrimRight(name, " .")
	if name == "" {
		name = "Unknown"
	}
	first, rest, _ := strings.Cut(name, ".")
	if reserved[strings.ToUpper(strings.TrimRight(first, " "))] {
		name = strings.TrimRight(first, " ") + "-"
		if rest != "" {
			name += "." + rest
		}
	}
	if ext == "" {
		return Fit(name, MaxNameUnits)
	}
	ext = "." + ext
	return Fit(name, MaxNameUnits-Units(ext)) + ext
}

// Taken records the names already used in one folder, compared as FAT32 (and
// macOS) compare them: ignoring case. The zero value is not usable; use
// make(Taken).
type Taken map[string]bool

func key(s string) string { return cases.Fold().String(norm.NFC.String(s)) }

// Add records a name already in the folder.
func (t Taken) Add(name string) { t[key(name)] = true }

// ClaimFile claims a file name such as "Intro.mp3", keeping its extension
// after any " (2)" mark.
func (t Taken) ClaimFile(file string) string {
	if i := strings.LastIndexByte(file, '.'); i > 0 {
		return t.Claim(file[:i], file[i+1:])
	}
	return t.Claim(file, "")
}

// ClaimDir claims a folder name. Dots in it are not an extension.
func (t Taken) ClaimDir(dir string) string { return t.Claim(dir, "") }

// Claim returns name+"."+ext (or name, when ext is empty) if it's free, or else
// the first free "name (2).ext", "name (3).ext", ..., and records it. So two
// tracks called "Intro" never overwrite each other. name is finished first
// (see Finish), so the result is always a usable name. A name with "/" in it
// ("Artist/Album", a Nested player's folders) is claimed in its last part:
// only that is finished, cut to fit and marked.
func (t Taken) Claim(name, ext string) string {
	up := ""
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		up, name = name[:i+1], name[i+1:]
	}
	name = Finish(name, "")
	dot := ""
	if ext != "" {
		dot = "." + ext
	}
	for n := 1; ; n++ {
		mark := ""
		if n > 1 {
			mark = " (" + strconv.Itoa(n) + ")"
		}
		candidate := up + Fit(name, MaxNameUnits-Units(mark+dot)) + mark + dot
		if !t[key(candidate)] {
			t[key(candidate)] = true
			return candidate
		}
	}
}

// HasTrackNumber reports whether a file name starts with a track number: digits
// followed by one of " . - _ )" (LY-5). "1-01 Title.m4a" (disc-track) counts.
func HasTrackNumber(name string) bool {
	stem := name
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		stem = name[:i]
	}
	i := 0
	for i < len(stem) && stem[i] >= '0' && stem[i] <= '9' {
		i++
	}
	if i == 0 || i == len(stem) {
		return false
	}
	return strings.IndexByte(" .-_)", stem[i]) >= 0
}

var leadingNumber = regexp.MustCompile(`^\d+\s+`)

// StripTrackNumber removes a leading "NN " track number (LY-6).
func StripTrackNumber(name string) string {
	return leadingNumber.ReplaceAllString(name, "")
}

var discPrefix = regexp.MustCompile(`^(\d+)-(\d+\s.*)$`)

// ParseDiscPrefix splits iTunes' "D-NN Title.ext" into the disc number and
// "NN Title.ext" (LY-3). ok is false if there's no such prefix.
func ParseDiscPrefix(name string) (disc int, rest string, ok bool) {
	m := discPrefix.FindStringSubmatch(name)
	if m == nil {
		return 0, name, false
	}
	d, err := strconv.Atoi(m[1])
	if err != nil || d == 0 {
		return 0, name, false
	}
	return d, m[2], true
}

var (
	twoOrMoreSpaces = regexp.MustCompile(` {2,}`)
	bracketSuffix   = regexp.MustCompile(`\s*\[[^\[\]]*\]\s*$`)
)

// ParseAlbumDir splits an "Artist   Album" folder name on its first run of two or
// more spaces and strips trailing "[...]" suffixes such as "[DL]" from the album
// (LY-7). A name with no such run is returned as both artist and album.
func ParseAlbumDir(dir string) (artist, album string) {
	dir = strings.TrimSpace(dir)
	parts := twoOrMoreSpaces.Split(dir, 2)
	if len(parts) != 2 {
		return dir, dir
	}
	album = parts[1]
	for {
		s := bracketSuffix.ReplaceAllString(album, "")
		if s == album {
			break
		}
		album = s
	}
	return strings.TrimSpace(parts[0]), strings.TrimSpace(album)
}

// ShortNameOnly reports whether an operating system may store name on a FAT
// drive as an 8.3 short name alone, with no long-name (LFN) entry. macOS and
// Windows do that for a name that fits 8.3 and is all one case in each part,
// recording the case in a flag: "intro.mp3", "ABBA.mp3" and "1979.mp3" get no LFN,
// while "Hunter.mp3" and "Here With Me.mp3" do (seen on a FAT32 image written by
// macOS, plan §2.0). A device that finds names only through LFN entries, as the
// JB7 does, can't see such a file.
//
// Letters outside ASCII count as fitting: whether an OS writes an LFN for them
// depends on its code page, so a caller that must have an LFN treats them as
// risky.
func ShortNameOnly(name string) bool {
	base, ext, dotted := strings.Cut(name, ".")
	if base == "" || strings.Contains(ext, ".") || (dotted && ext == "") {
		return false
	}
	return fitsShort(base, 8) && fitsShort(ext, 3)
}

// fitsShort: s has at most n characters, all allowed in a short name, and its
// letters are all upper case or all lower case.
func fitsShort(s string, n int) bool {
	if utf8.RuneCountInString(s) > n {
		return false
	}
	upper, lower := false, false
	for _, r := range s {
		switch {
		case r < 0x20 || strings.ContainsRune(" \"*+,/:;<=>?[\\]|.", r):
			return false
		case unicode.IsUpper(r):
			upper = true
		case unicode.IsLower(r):
			lower = true
		}
	}
	return !upper || !lower
}

// asciiFor spells letters and marks that don't decompose into ASCII.
var asciiFor = map[rune]string{
	'ß': "ss", 'ẞ': "SS", 'æ': "ae", 'Æ': "AE", 'œ': "oe", 'Œ': "OE", 'ø': "o", 'Ø': "O",
	'đ': "d", 'Đ': "D", 'ð': "d", 'Ð': "D", 'þ': "th", 'Þ': "Th", 'ł': "l", 'Ł': "L",
	'ı': "i", 'ħ': "h", 'Ħ': "H", 'ŋ': "n", 'Ŋ': "N", 'ĸ': "k",
	'‘': "'", '’': "'", '‚': "'", '′': "'", '“': `"`, '”': `"`, '„': `"`, '″': `"`,
	'‐': "-", '‑': "-", '‒': "-", '–': "-", '—': "-", '―': "-", '−': "-",
	'…': "...", '•': "-", '·': "-", '×': "x", '÷': "/", '⁄': "/", '∕': "/", '«': `"`, '»': `"`, '‹': "'", '›': "'",
	'\u00a0': " ", '\u2009': " ", '\u202f': " ", '©': "(c)", '®': "(R)", '™': "(TM)",
	'½': "1/2", '¼': "1/4", '¾': "3/4", '¹': "1", '²': "2", '³': "3", '°': " deg", '€': "EUR", '£': "GBP",
}

// ASCII spells s in plain ASCII, as the JB7's own CD database does ("Bjork",
// "Motorhead", "Sigur Ros", plan §2.0.1): accents are dropped, letters such as
// "ß" and "ø" spelled out, typographic quotes and dashes made plain. A character
// with no ASCII spelling (Japanese, say) becomes missing, which may be "".
func ASCII(s, missing string) string {
	var b strings.Builder
	for _, r := range norm.NFKD.String(s) {
		switch {
		case r < utf8.RuneSelf:
			b.WriteRune(r)
		case unicode.Is(unicode.Mn, r):
			// an accent, split off its letter by NFKD
		case asciiFor[r] != "":
			b.WriteString(asciiFor[r])
		default:
			b.WriteString(missing)
		}
	}
	return b.String()
}

// Position is a track's place on a record: its side (1 for A, 2 for B…;
// Repeat 1 for a double-A single's "AA"), its number on that side, and a part
// within it ("B6.1", "A1a"), 0 if none.
type Position struct{ Side, Repeat, Number, Part int }

// Less: in the order the record plays.
func (p Position) Less(q Position) bool {
	return cmp.Or(cmp.Compare(p.Side, q.Side), cmp.Compare(p.Repeat, q.Repeat),
		cmp.Compare(p.Number, q.Number), cmp.Compare(p.Part, q.Part)) < 0
}

// Positions as Discogs, and so vinyl recording programs (VinylFlow, say),
// write them: a side's letter, maybe repeated ("AA1"), a number, and a part:
// "B6.1", "B6-1", "A1a", "B4-a", "B4.a" (VinylFlow's forms). A tag's value may
// be any of these, any side, or a side alone ("A"). A file name is held to
// less, as it's also just a name: sides A to L with a number ("A1-Title"),
// and only a numbered part ("B6.1-Title"), so "A1-1999" is A1's "1999".
var (
	tagPosition  = regexp.MustCompile(`^([A-Z]+)(\d{1,2})?(?:[.\-]?([a-z])|[.\-](\d{1,2}))?$`)
	namePosition = regexp.MustCompile(`^([A-L]+)(\d{1,2})(?:\.(\d{1,2}))?`)
)

// ParsePosition reads s, all of it, as a side position (a tag's value).
func ParsePosition(s string) (Position, bool) {
	s = strings.TrimSpace(s)
	m := tagPosition.FindStringSubmatch(s)
	if m == nil {
		return Position{}, false
	}
	p, ok := side(m[1])
	p.Number, _ = strconv.Atoi(m[2])
	switch {
	case m[3] != "":
		p.Part = int(m[3][0]-'a') + 1
	case m[4] != "":
		p.Part, _ = strconv.Atoi(m[4])
	}
	return p, ok
}

// side reads a side's letters: one, maybe repeated ("AB" is no side).
func side(letters string) (Position, bool) {
	if strings.Trim(letters, letters[:1]) != "" || len(letters) > 2 {
		return Position{}, false
	}
	return Position{Side: int(letters[0]-'A') + 1, Repeat: len(letters) - 1}, true
}

// positionSeparator follows a position in a file name: "A1-Title",
// "A1 - Title", "A1. Title".
var positionSeparator = regexp.MustCompile(`^(?:\s*-\s*|\.\s+)`)

// NamePosition reads a side position at the start of a file name (without
// its extension), and the title after it: "A1-Here With Me" is A1 and "Here
// With Me". ok is false when the name doesn't start that way.
func NamePosition(stem string) (p Position, title string, ok bool) {
	m := namePosition.FindStringSubmatchIndex(stem)
	if m == nil {
		return Position{}, stem, false
	}
	if p, ok = side(stem[m[2]:m[3]]); !ok {
		return Position{}, stem, false
	}
	p.Number, _ = strconv.Atoi(stem[m[4]:m[5]])
	if m[6] >= 0 {
		p.Part, _ = strconv.Atoi(stem[m[6]:m[7]])
	}
	sep := positionSeparator.FindString(stem[m[1]:])
	if sep == "" || m[1]+len(sep) == len(stem) {
		return Position{}, stem, false
	}
	return p, stem[m[1]+len(sep):], true
}
