// Package transfer plans how library albums go onto a player: which can go, the
// folder and file names they get there (from the device profile), and the info
// file each carries (D31). It decides; package drive writes.
//
// For now an album goes only if the player can play every track as it is.
// Albums that need converting are listed with the reason, and converting them
// on the way comes with the encoder (EN-10). Copy-protected and unreadable
// tracks are left out, and the rest of the album goes (SY-12).
package transfer

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/drive"
	"github.com/moon127/brennan-toolkit/internal/layout"
	"github.com/moon127/brennan-toolkit/internal/library"
)

// Options control a plan.
type Options struct {
	// Numbered names tracks "NN Title" (the old tools' style) instead of the
	// player's own "Title" (LY-10).
	Numbered bool
}

// Item is one album folder to write: a whole album, or one disc of it.
type Item struct {
	Source *library.Album
	Disc   int // the part's disc; 0 for a single-disc album
	Album  drive.Album
	Left   []Left // tracks of this album left out (listed on its first part)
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
	dirs := make(layout.Taken)
	seen := map[string]bool{}
	for _, a := range albums {
		if seen[a.Dir] { // the same folder, given twice
			continue
		}
		seen[a.Dir] = true
		kept, left := leaveOut(a)
		if reason := refuse(kept, p); reason != "" {
			if len(kept.Tracks) == 0 && len(left) > 0 {
				reason = "has no tracks that can be added: " + left[0].Reason
			}
			plan.Refused = append(plan.Refused, Refused{Source: a, Reason: reason})
			continue
		}
		parts := kept.Parts()
		for i, part := range parts {
			dir := dirs.ClaimDir(p.AlbumDir(device.Album{Artist: a.Artist, Title: a.Title,
				Compilation: a.Compilation, Disc: part.Disc, Suffix: a.Suffix}))
			it := Item{Source: a, Disc: part.Disc, Album: drive.Album{Dir: dir,
				Info: info(a, part, len(parts), len(left) == 0, p), Files: files(a, part, p, opt)}}
			if i == 0 {
				it.Left = left
			}
			plan.Items = append(plan.Items, it)
		}
	}
	return plan
}

// leaveOut splits off the tracks that can't be added in any form: copy-
// protected ones, and ones ffprobe couldn't read.
func leaveOut(a *library.Album) (*library.Album, []Left) {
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
		default:
			kept.Tracks = append(kept.Tracks, t)
		}
	}
	return &kept, left
}

// refuse says why an album can't go as it is, or "".
func refuse(a *library.Album, p device.Profile) string {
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
		switch {
		case t.Size > maxFAT32File:
			why = "track over 4 GB, too big for a FAT32 drive|tracks over 4 GB, too big for a FAT32 drive"
		case !p.Shows(t.Title()) || (a.Compilation && !p.Shows(t.Artist())):
			why = "track whose name has no letters the JB7 can show (it shows plain A to Z), which needs a romanised name in its tags|" +
				"tracks whose names have no letters the JB7 can show (it shows plain A to Z), which need romanised names in their tags"
		case !p.Plays(filepath.Ext(t.Name)):
			f := formatName(t)
			why = fmt.Sprintf("%s track, which needs converting|%s tracks, which need converting", f, f)
		case strings.EqualFold(filepath.Ext(t.Name), ".wav") && !cdWAV(t.Info.Codec, t.Info.SampleRate, t.Info.Channels):
			f := wavFormat(t)
			why = fmt.Sprintf("WAV track that isn't CD quality (%s), which needs converting|"+
				"WAV tracks that aren't CD quality (%s), which need converting", f, f)
		default:
			continue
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

// files names a part's tracks for the player, in play order.
func files(a *library.Album, part library.Part, p device.Profile, opt Options) []drive.File {
	taken := make(layout.Taken)
	if p.IDFile != "" {
		taken.Add(p.IDFile)
	}
	out := make([]drive.File, 0, len(part.Tracks))
	for i, t := range part.Tracks {
		name := taken.ClaimFile(p.TrackFile(device.Track{Title: t.Title(), Artist: t.Artist(), Number: i + 1,
			Compilation: a.Compilation, Numbered: opt.Numbered, Ext: filepath.Ext(t.Name)}))
		out = append(out, drive.File{Source: t.Path, Name: name, Size: t.Size})
	}
	return out
}

// info is the part's info file: the source's own, when it's a single-disc
// album with all its tracks whose info file fits (a JB7 backup's id file, kept
// as the JB7 wrote it), or one made from the tags (ID-1, ID-3).
func info(a *library.Album, part library.Part, parts int, whole bool, p device.Profile) []byte {
	if p.IDFile == "" {
		return nil
	}
	if parts == 1 && whole {
		if b, err := os.ReadFile(filepath.Join(a.Dir, p.IDFile)); err == nil && fits(b, len(part.Tracks), p) {
			return b
		}
	}
	in := device.Info{Artist: a.Artist, Title: a.Title, Compilation: a.Compilation}
	if part.Disc > 0 {
		in.Title += fmt.Sprintf(" CD%d", part.Disc)
	}
	for _, t := range part.Tracks {
		if in.Year == "" && t.Info.Tags.Year > 0 {
			in.Year = strconv.Itoa(t.Info.Tags.Year)
		}
		if in.Genre == "" {
			in.Genre = t.Info.Tags.Genre
		}
		in.Tracks = append(in.Tracks, device.InfoTrack{Artist: t.Artist(), Title: t.Title()})
	}
	return p.IDText(in)
}

// fits: an info file to keep as it is: plain ASCII when the profile needs it,
// with the three header lines and one line per track.
func fits(b []byte, tracks int, p device.Profile) bool {
	if len(b) == 0 || len(b) > 1<<20 {
		return false
	}
	if p.ASCIIOnly && strings.IndexFunc(string(b), func(r rune) bool { return r >= 0x80 }) >= 0 {
		return false
	}
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(string(b), "\r", ""), "\n"), "\n")
	return len(lines) == 3+tracks
}
