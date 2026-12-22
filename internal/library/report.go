package library

import (
	"encoding/csv"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// ProtectedTrack is one line of the DRM list (SC-9).
type ProtectedTrack struct {
	Artist, Album, Track, Path string
	// Maybe: ffprobe couldn't read it, so it may be protected or just damaged.
	Maybe bool
}

// Protected lists every DRM-protected track, and every iTunes file that may be
// (SC-9), in album order.
func (l *Library) Protected() []ProtectedTrack {
	var out []ProtectedTrack
	for _, a := range l.Albums {
		for _, t := range a.Tracks {
			if t.Protected || t.MaybeProtected {
				out = append(out, ProtectedTrack{Artist: a.Artist, Album: a.Title, Track: t.Title(), Path: t.Path,
					Maybe: !t.Protected})
			}
		}
	}
	return out
}

// WriteProtectedCSV writes the DRM list as CSV, with a header row, for a
// spreadsheet or a re-download checklist.
func WriteProtectedCSV(w io.Writer, tracks []ProtectedTrack) error {
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{"Artist", "Album", "Track", "Status", "File"}); err != nil {
		return err
	}
	for _, t := range tracks {
		status := "protected"
		if t.Maybe {
			status = "unreadable: protected or damaged"
		}
		// A leading = + - @ would make a spreadsheet run the cell as a formula.
		row := []string{noFormula(t.Artist), noFormula(t.Album), noFormula(t.Track), status, noFormula(t.Path)}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func noFormula(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// Summary counts the library's tracks by codec and by file type (SC-7).
type Summary struct {
	Tracks   int
	Albums   int
	Artists  int
	Size     int64
	Duration time.Duration
	Codecs   []CodecCount // most tracks first
	Types    []TypeCount  // most tracks first
}

// CodecCount is one row of the codec table.
type CodecCount struct {
	Codec        string // "unreadable" for files ffprobe couldn't read
	Tracks       int
	MinBitRate   int64 // bits per second; 0 when no file said
	MaxBitRate   int64
	Compressible bool // lossless: an MP3 copy would be much smaller
}

// TypeCount is one row of the file-type table.
type TypeCount struct {
	Ext            string // "mp3", "m4a", ...
	Tracks         int
	Protected      int
	MaybeProtected int
}

// Summarise counts the library.
func (l *Library) Summarise() Summary {
	s := Summary{Albums: len(l.Albums), Artists: len(l.Artists())}
	codecs := map[string]*CodecCount{}
	types := map[string]*TypeCount{}
	for _, a := range l.Albums {
		for _, t := range a.Tracks {
			s.Tracks++
			s.Size += t.Size
			s.Duration += t.Info.Duration
			name := t.Info.Codec
			if t.Err != nil || name == "" {
				name = "unreadable"
			}
			c := codecs[name]
			if c == nil {
				c = &CodecCount{Codec: name, Compressible: t.Err == nil && t.Info.Lossless()}
				codecs[name] = c
			}
			c.Tracks++
			if br := t.Info.BitRate; br > 0 {
				if c.MinBitRate == 0 || br < c.MinBitRate {
					c.MinBitRate = br
				}
				c.MaxBitRate = max(c.MaxBitRate, br)
			}
			ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(t.Name), "."))
			ty := types[ext]
			if ty == nil {
				ty = &TypeCount{Ext: ext}
				types[ext] = ty
			}
			ty.Tracks++
			if t.Protected {
				ty.Protected++
			}
			if t.MaybeProtected {
				ty.MaybeProtected++
			}
		}
	}
	for _, c := range codecs {
		s.Codecs = append(s.Codecs, *c)
	}
	for _, t := range types {
		s.Types = append(s.Types, *t)
	}
	slices.SortFunc(s.Codecs, func(a, b CodecCount) int {
		if a.Tracks != b.Tracks {
			return b.Tracks - a.Tracks
		}
		return strings.Compare(a.Codec, b.Codec)
	})
	slices.SortFunc(s.Types, func(a, b TypeCount) int {
		if a.Tracks != b.Tracks {
			return b.Tracks - a.Tracks
		}
		return strings.Compare(a.Ext, b.Ext)
	})
	return s
}
