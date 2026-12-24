// Package transfer plans how library albums go onto a player: which can go, the
// folder and file names they get there (from the device profile), and the info
// file each carries (D31). It decides; package drive writes.
//
// Tracks the player can't play as they are are converted on the way (EN-10,
// D32), as Options.As says; with no As, the album is listed with the reason
// instead. Copy-protected and unreadable tracks are left out, and the rest of
// the album goes (SY-12).
package transfer

import (
	"cmp"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/drive"
	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/idfile"
	"github.com/moon127/brennan-toolkit/internal/layout"
	"github.com/moon127/brennan-toolkit/internal/library"
)

// Options control a plan.
type Options struct {
	// Numbered names tracks "NN Title" (the old tools' style) instead of the
	// player's own "Title" (LY-10).
	Numbered bool
	// As says what tracks become on the way.
	As As
	// Bitrate is the MP3 bit rate, in kbit/s; 0 means encode.DefaultBitrate.
	Bitrate int
	// NoInfo writes no info file (no JB7 "id" file) with the albums.
	NoInfo bool
	// Suffix goes after each album folder's name ("Artist   Album [DL]"), for
	// albums that don't already have one from their source folder (LY-4).
	Suffix string

	plain map[string]bool // each WAV's header, read once a plan (Make sets it)
}

// isPlain reads a WAV's header once a plan: target is asked about each track
// several times, and a library may be on a slow network drive.
func (o Options) isPlain(path string) bool {
	if o.plain == nil {
		return plainWAV(path)
	}
	p, ok := o.plain[path]
	if !ok {
		p = plainWAV(path)
		o.plain[path] = p
	}
	return p
}

// As says which tracks are converted on the way, and to what.
type As string

const (
	// AsIs converts nothing: an album with a track the player can't play as it
	// is isn't added.
	AsIs As = ""
	// AsAuto copies the tracks the player plays as they are (MP3, CD-quality
	// WAV), and converts the rest to MP3. A CD-quality WAV that isn't plain
	// (encode.PlainWAV) is rewritten as a CD WAV, under every As but AsIs.
	AsAuto As = "auto"
	// AsMP3 copies MP3s and converts everything else to MP3, CD-quality WAVs too.
	AsMP3 As = "mp3"
	// AsWAV copies the tracks the player plays as they are, and converts the rest
	// to CD-quality WAV.
	AsWAV As = "wav"
	// AsBest copies the tracks the player plays as they are, converts lossless
	// ones it can't play to its lossless format (device.Profile.Lossless: CD WAV
	// for the JB7), so they stay lossless, and the rest (lossy: AAC, Ogg) to
	// MP3, where WAV would take five times the space and sound no better.
	AsBest As = "best"
)

// target says what a track becomes: convert is false for a track copied as it
// is; ok is false for one that can't go.
func (o Options) target(t *library.Track, p device.Profile) (tg encode.Target, convert, ok bool) {
	ext := strings.ToLower(filepath.Ext(t.Name))
	// Judged by what's inside, not only the name: an ".mp3" holding AAC is converted.
	plays := p.Plays(ext) && map[string]bool{".mp3": t.Info.Codec == "mp3",
		".wav":  cdWAV(t.Info.Codec, t.Info.SampleRate, t.Info.Channels),
		".flac": t.Info.Codec == "flac", // for a player that plays FLAC (D53)
		".m4a":  t.Info.Codec == "aac" || t.Info.Codec == "alac"}[ext]
	mp3 := encode.Target{Format: encode.MP3, Bitrate: o.Bitrate}
	cd := encode.Target{Format: encode.CDWAV}
	switch {
	case o.As == AsMP3 && ext == ".mp3" && plays:
		return tg, false, true
	case o.As == AsMP3:
		return mp3, true, true
	case plays && ext == ".wav" && o.As != AsIs && !o.isPlain(t.Path):
		// CD audio with extra chunks or an extended header: rewritten with the
		// plain header the JB7 writes; the audio comes out bit for bit.
		return cd, true, true
	case plays:
		return tg, false, true
	case o.As == AsAuto:
		return mp3, true, true
	case o.As == AsWAV:
		return cd, true, true
	case o.As == AsBest && t.Info.Lossless() && p.Lossless == string(encode.FLAC) && !encode.KeepsExactly(t.Info):
		// Floating-point or 32-bit audio, which FLAC can't hold exactly: CD-quality WAV, dithered.
		return cd, true, true
	case o.As == AsBest && t.Info.Lossless() && p.Lossless != "":
		return encode.Target{Format: encode.Format(p.Lossless)}, true, true
	case o.As == AsBest:
		return mp3, true, true
	}
	return tg, false, false
}

// Item is one album folder to write: a whole album, or one disc of it.
type Item struct {
	Source *library.Album
	Disc   int // the part's disc; 0 for a single-disc album
	Album  drive.Album
	Left   []Left // tracks of this album left out (listed on its first part)
	// Convert lists the files converted on the way. Album.Files[c.File] has the
	// name of the converted file, and its Source and Size are the original's and
	// an estimate until the conversion has been done.
	Convert []Convert
	// Part is the album's tracks going into this folder.
	Part library.Part
	// KeptInfo: Album.Info is the album's own info file, kept as it is (ID-2).
	KeptInfo bool
	// CoverFrom are the tracks whose own cover may become Album.Cover (the
	// first that's a JPEG), when the profile writes one and no picture in the
	// album's folder will do.
	CoverFrom []string
}

// Convert is one file converted on the way.
type Convert struct {
	File   int // index in Album.Files
	Track  *library.Track
	Target encode.Target
}

// Left is a track left out of an album, and why.
type Left struct {
	Track  *library.Track
	Reason string
}

// Refused is an album that can't go as it is, and why.
type Refused struct {
	Source *library.Album
	Reason string
}

// Plan is what goes, and what doesn't.
type Plan struct {
	Items   []Item
	Refused []Refused
}

// Size is the bytes the plan writes.
func (p Plan) Size() int64 {
	var n int64
	for _, it := range p.Items {
		n += it.Album.Size()
	}
	return n
}

// Make plans the albums for the profile's player, in the order given.
func Make(albums []*library.Album, p device.Profile, opt Options) Plan {
	var plan Plan
	opt.plain = map[string]bool{}
	dirs := make(layout.Taken)
	seen := map[string]bool{}
	for _, a := range albums {
		if seen[a.Dir] { // the same folder, given twice
			continue
		}
		seen[a.Dir] = true
		kept, left := leaveOut(a, p, opt)
		if reason := refuse(kept, p, opt); reason != "" {
			if len(kept.Tracks) == 0 && len(left) > 0 {
				reason = "has no tracks that can be added: " + left[0].Reason
			}
			plan.Refused = append(plan.Refused, Refused{Source: a, Reason: reason})
			continue
		}
		parts := kept.Parts()
		for i, part := range parts {
			dir := dirs.ClaimDir(strings.Join(p.AlbumPath(device.Album{Artist: a.Artist, Title: a.Title,
				Compilation: a.Compilation, Disc: part.Disc, Suffix: cmp.Or(a.Suffix, opt.Suffix)}), "/"))
			fs, conv := files(a, part, p, opt)
			in, kept := info(a, part, len(parts), p, opt)
			it := Item{Source: a, Disc: part.Disc, Album: drive.Album{Dir: dir, Info: in, Files: fs}, Convert: conv,
				Part: part, KeptInfo: kept}
			if p.Cover != "" {
				it.Album.Cover, it.CoverFrom = cover(a, part, p.Cover)
			}
			if i == 0 {
				it.Left = left
			}
			plan.Items = append(plan.Items, it)
		}
	}
	return plan
}

// cover finds the picture for a part's folder on a player that shows one
// (Profile.Cover): a JPEG in the part's own folder (a disc's), else in the
// album's, named as a cover ideally (library.FolderImages); or else a track
// whose tags hold one. Our ffmpeg makes no pictures, so a PNG isn't used.
func cover(a *library.Album, part library.Part, name string) (drive.File, []string) {
	dirs := []string{a.Dir}
	if len(part.Tracks) > 0 {
		if d := filepath.Dir(part.Tracks[0].Path); d != a.Dir {
			dirs = []string{d, a.Dir}
		}
	}
	for _, dir := range dirs {
		for _, img := range library.FolderImages(dir) {
			path := filepath.Join(dir, img)
			// A plain file (not a link to a big scan, nor a pipe), within the limit.
			if st, err := os.Stat(path); err == nil && st.Mode().IsRegular() && st.Size() <= library.MaxFolderImage && isJPEG(path) {
				return drive.File{Source: path, Name: name, Size: st.Size()}, nil
			}
		}
	}
	var from []string
	for _, t := range part.Tracks {
		if t.Info.HasCover {
			from = append(from, t.Path)
		}
	}
	if from == nil {
		return drive.File{}, nil
	}
	return drive.File{Name: name}, from // its Source once it's taken out
}

// isJPEG: the file starts as a JPEG does.
func isJPEG(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close() //nolint:errcheck // read-only
	b := make([]byte, 3)
	_, err = io.ReadFull(f, b)
	return err == nil && b[0] == 0xff && b[1] == 0xd8 && b[2] == 0xff
}

// leaveOut splits off the tracks that can't be added in any form: copy-
// protected ones, ones ffprobe couldn't read, and ones that need converting
// but are in a codec our ffmpeg can't decode.
func leaveOut(a *library.Album, p device.Profile, opt Options) (*library.Album, []Left) {
	kept := *a
	kept.Tracks = nil
	var left []Left
	for _, t := range a.Tracks {
		switch {
		case t.Protected:
			left = append(left, Left{t, "copy-protected (DRM)"})
		case t.MaybeProtected:
			left = append(left, Left{t, "possibly copy-protected (DRM): it couldn't be read"})
		case t.Err != nil:
			left = append(left, Left{t, "couldn't be read"})
		case opt.As != AsIs && needsDecoder(t, p, opt):
			left = append(left, Left{t, fmt.Sprintf("in a format that can't be converted (%s)", t.Info.Codec)})
		default:
			kept.Tracks = append(kept.Tracks, t)
		}
	}
	return &kept, left
}

// refuse says why an album can't go as it is, or "".
func refuse(a *library.Album, p device.Profile, opt Options) string {
	if len(a.Tracks) == 0 {
		return "no tracks"
	}
	if !p.Shows(a.Title) || (!a.Compilation && !p.Shows(a.Artist)) {
		return "its name has no letters the JB7 can show (it shows plain A to Z): give it a romanised artist and album name in its tags"
	}
	// Each reason has a singular and a plural form, split by "|".
	need := map[string]int{}
	var order []string
	for _, t := range a.Tracks {
		var why string
		tg, convert, ok := opt.target(t, p)
		switch {
		case outSize(t, tg, convert) > maxFAT32File:
			why = "track over 4 GB, too big for a FAT32 drive|tracks over 4 GB, too big for a FAT32 drive"
		case !p.Shows(t.Title()) || (a.Compilation && !p.Shows(t.Artist())):
			why = "track whose name has no letters the JB7 can show (it shows plain A to Z), which needs a romanised name in its tags|" +
				"tracks whose names have no letters the JB7 can show (it shows plain A to Z), which need romanised names in their tags"
		case ok:
			continue
		case !p.Plays(filepath.Ext(t.Name)):
			f := formatName(t)
			why = fmt.Sprintf("%s track, which needs converting|%s tracks, which need converting", f, f)
		case strings.EqualFold(filepath.Ext(t.Name), ".wav"):
			f := wavFormat(t)
			why = fmt.Sprintf("WAV track that isn't CD quality (%s), which needs converting|"+
				"WAV tracks that aren't CD quality (%s), which need converting", f, f)
		default: // named as a format the player plays, but holding another
			f, c := formatName(t), t.Info.Codec
			why = fmt.Sprintf("%s track that holds %s, which needs converting|%s tracks that hold %s, which need converting", f, c, f, c)
		}
		if need[why] == 0 {
			order = append(order, why)
		}
		need[why]++
	}
	if len(order) == 0 {
		return ""
	}
	parts := make([]string, len(order))
	for i, why := range order {
		one, many, _ := strings.Cut(why, "|")
		if need[why] == 1 {
			parts[i] = "1 " + one
		} else {
			parts[i] = fmt.Sprintf("%d %s", need[why], many)
		}
	}
	return "has " + strings.Join(parts, "; ")
}

// plainWAV reads a WAV's header (a variable, for tests).
var plainWAV = encode.PlainWAV

// needsDecoder: the track is to be converted, from a codec we can't decode.
func needsDecoder(t *library.Track, p device.Profile, opt Options) bool {
	_, convert, _ := opt.target(t, p)
	return convert && !encode.CanDecode(t.Info.Codec)
}

// outSize is the size of the file a track becomes: an estimate when it's
// converted.
func outSize(t *library.Track, tg encode.Target, convert bool) int64 {
	if convert {
		return encode.Estimate(t.Info, t.Size, tg)
	}
	return t.Size
}

// maxFAT32File is the largest file FAT32 can hold: 4 GiB less a byte.
const maxFAT32File = 1<<32 - 1

// cdWAV: 16-bit, 44.1 kHz stereo PCM, which the JB7 itself writes (EN-7).
func cdWAV(codec string, rate, channels int) bool {
	return codec == "pcm_s16le" && rate == 44100 && channels == 2
}

func wavFormat(t *library.Track) string {
	bits := t.Info.BitsPerSample
	if bits == 0 {
		bits = 16
	}
	ch := map[int]string{1: "mono", 2: "stereo"}[t.Info.Channels]
	if ch == "" {
		ch = fmt.Sprintf("%d channels", t.Info.Channels)
	}
	return fmt.Sprintf("%d-bit, %s kHz, %s", bits, strconv.FormatFloat(float64(t.Info.SampleRate)/1000, 'f', -1, 64), ch)
}

func formatName(t *library.Track) string {
	if ext := strings.TrimPrefix(filepath.Ext(t.Name), "."); ext != "" {
		return strings.ToUpper(ext)
	}
	return "unknown-format"
}

// files names a part's tracks for the player, in play order, and lists the
// ones to convert.
func files(a *library.Album, part library.Part, p device.Profile, opt Options) ([]drive.File, []Convert) {
	taken := make(layout.Taken)
	if p.IDFile != "" {
		taken.Add(p.IDFile)
	}
	out := make([]drive.File, 0, len(part.Tracks))
	var conv []Convert
	for i, t := range part.Tracks {
		ext := filepath.Ext(t.Name)
		tg, convert, _ := opt.target(t, p) // refuse has checked every track can go
		if convert {
			ext = tg.Ext()
			conv = append(conv, Convert{File: i, Track: t, Target: tg})
		}
		name := taken.ClaimFile(p.TrackFile(device.Track{Title: t.Title(), Artist: t.Artist(), Number: i + 1,
			Compilation: a.Compilation, Numbered: opt.Numbered, Ext: ext, Total: len(part.Tracks)}))
		out = append(out, drive.File{Source: t.Path, Name: name, Size: outSize(t, tg, convert)})
	}
	return out, conv
}

// info is the part's info file: the source's own, when it's a single-disc
// album whose info file fits (a JB7 backup's id file, or one made with
// brennan idfile, perhaps edited by hand), with only the lines of the tracks
// being written; or one made from the tags (ID-1, ID-3).
func info(a *library.Album, part library.Part, parts int, p device.Profile, opt Options) ([]byte, bool) {
	if p.IDFile == "" || opt.NoInfo {
		return nil, false
	}
	if parts == 1 {
		if b, err := os.ReadFile(filepath.Join(a.Dir, p.IDFile)); err == nil && Unfit(b, len(a.Tracks)) == "" {
			return keepLines(b, a, part, p), true
		}
	}
	return p.IDText(idfile.Tags(a, part)), false
}

// keepLines is an album's own info file (with a line for each of its tracks)
// cut to the tracks being written: its three header lines, then the line of
// each track in part. Each line is cleaned as IDText cleans the lines it makes
// (Profile.InfoLine: plain ASCII, single spaces, stand-ins for an empty album
// or track line) and written with the profile's line end (the JB7's CR CR LF,
// whatever a text editor saved it with).
func keepLines(b []byte, a *library.Album, part library.Part, p device.Profile) []byte {
	lines := infoLines(b)
	keep := []string{
		p.InfoLine(lines[0], device.UnknownArtist+" / "+device.UnknownAlbum),
		p.InfoLine(lines[1], ""),
		p.InfoLine(lines[2], ""),
	}
	for _, t := range part.Tracks {
		if i := slices.Index(a.Tracks, t); i >= 0 {
			keep = append(keep, p.InfoLine(lines[3+i], device.UnknownTrack))
		}
	}
	return []byte(strings.Join(keep, p.LineEnd) + p.LineEnd)
}

// infoLines splits an info file at its line ends (LF, with any CRs before it:
// the JB7's CR CR LF, Windows' CR LF, or plain LF), leaving out blank lines at
// the end. A CR inside a line stays, for InfoLine to make a space.
func infoLines(b []byte) []string {
	lines := strings.Split(strings.TrimRight(string(b), "\r\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, "\r")
	}
	return lines
}

// Unfit says why an album's own info file can't be used for it, or "" when it
// can: it must be UTF-8 text under 1 MB with the three header lines and one line
// per track (tracks: the album's number of tracks). Its text needn't be plain
// ASCII: keepLines spells it so for a player that needs it.
func Unfit(b []byte, tracks int) string {
	switch n := len(infoLines(b)); {
	case len(b) == 0:
		return "it's empty"
	case len(b) > 1<<20:
		return "it's over 1 MB"
	case !utf8.Valid(b):
		return "it isn't saved as UTF-8 text (choose UTF-8 when saving it in a text editor)"
	case n != 3+tracks:
		return fmt.Sprintf("it has %s, and the album needs %d: the artist and album, the year, the genre "+
			"(those two lines may be empty, but must be there), then one line for each of its %s",
			count(n, "line"), 3+tracks, count(tracks, "track"))
	}
	return ""
}

// count: "1 track", "2 tracks".
func count(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}
