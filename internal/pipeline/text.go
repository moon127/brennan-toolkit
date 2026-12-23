package pipeline

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/moon127/brennan-toolkit/internal/device"
	"github.com/moon127/brennan-toolkit/internal/idfile"
)

// Plural is n words: "1 track", "2 tracks".
func Plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return Count(n) + " " + word + "s"
}

// Count writes n with thousands separators: 12,345.
func Count(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// Size is b bytes for people: "3.2 MB".
func Size(b int64) string {
	units := []string{"bytes", "KB", "MB", "GB", "TB"}
	v, i := float64(b), 0
	for v >= 1000 && i < len(units)-1 {
		v /= 1000
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d bytes", b)
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

// Describe says where a result's details came from.
func Describe(r idfile.Result) string {
	switch r.Source {
	case idfile.FromMusicBrainz:
		s := "MusicBrainz (" + strings.Join(nonEmpty(r.Release.Title, r.Release.Artist, r.Release.Year, r.Release.Genre), ", ") + ")"
		switch {
		case r.Release.Year == "" && r.Release.Genre == "":
			s += ", with the year and genre from its tags"
		case r.Release.Year == "":
			s += ", with the year from its tags"
		case r.Release.Genre == "":
			s += ", with the genre from its tags"
		}
		if r.Note != "" {
			s += "; " + r.Note
		}
		return s
	case idfile.FromFallback:
		return "its tags, with year 1970 and genre Unknown where it has none"
	}
	return "its tags"
}

// nonEmpty is ss without its empty strings.
func nonEmpty(ss ...string) []string {
	var out []string
	for _, s := range ss {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// ErrNoAnswer: a question went unanswered (the input ended), so the task stopped.
var ErrNoAnswer = errors.New("stopped: no answer was given")

// Duration is how long something took, for people: "2 min 5 s".
func Duration(d time.Duration) string {
	m := int(d.Round(time.Minute).Minutes())
	days, hours, mins := m/(24*60), m/60%24, m%60
	switch {
	case days > 0:
		return fmt.Sprintf("%d d %d h", days, hours)
	case hours > 0:
		return fmt.Sprintf("%d h %d min", hours, mins)
	case mins == 0:
		return "under 1 min"
	}
	return fmt.Sprintf("%d min", mins)
}

// FolderSuffix is a folder-name ending as it goes on folder names: in square brackets
// ("DL" becomes "[DL]"), so it's read back as a suffix, not as part of the
// album's title or a disc number ("CD3"). "" for none.
func FolderSuffix(p device.Profile, text string) (string, error) {
	inner := strings.TrimSpace(strings.NewReplacer("[", " ", "]", " ").Replace(text))
	if inner == "" {
		return "", nil
	}
	if p.AlbumDir(device.Album{Artist: "A", Title: "B", Suffix: inner}) == p.AlbumDir(device.Album{Artist: "A", Title: "B"}) {
		return "", fmt.Errorf("has nothing the %s can show in a folder name: use plain letters (A to Z) or digits", p.Name)
	}
	s := strings.TrimSpace(text)
	if !bracketed.MatchString(s) {
		s = "[" + inner + "]"
	}
	return s, nil
}

var bracketed = regexp.MustCompile(`^(?:\[[^\[\]]*\]\s*)+$`)
