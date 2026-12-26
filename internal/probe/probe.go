// Package probe reads what's inside an audio file with ffprobe (D3): its codec,
// quality, length, tags, cover art and whether it's DRM-protected (SC-4, SC-5).
package probe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/moon127/brennan-toolkit/internal/ffmpeg"
	"github.com/moon127/brennan-toolkit/internal/layout"
)

// Info is what ffprobe found in one file.
type Info struct {
	Format   string // container, ffprobe's format_name, e.g. "mov,mp4,m4a,3gp,3g2,mj2"
	Codec    string // the audio stream's codec, e.g. "alac", "aac", "mp3", "flac", "pcm_s16le"
	Duration time.Duration
	BitRate  int64 // bits per second: the audio stream's, or the file's overall
	// StreamBitRate: BitRate is the audio stream's own, not the whole file's
	// (which includes any cover art; FLAC gives no stream bit rate).
	StreamBitRate bool
	SampleRate    int
	Channels      int
	BitsPerSample int  // 0 when the codec doesn't say (lossy codecs)
	Protected     bool // DRM: an Apple FairPlay codec tag (SC-5)
	HasCover      bool // an attached picture
	CoverStream   int  // which video stream it is, counting from 0 (ffmpeg's 0:v:N)
	HasVideo      bool // a video stream that isn't an attached picture: a music video
	AudioStreams  int  // how many audio streams; only the first is read
	Tags          Tags
	// Raw is every tag, from the file and its audio stream (the file's win),
	// keys in lower case, empty values left out: what a tag writer must keep.
	Raw map[string]string
}

// Lossless reports whether the codec keeps everything (so converting it to MP3
// loses something, and to WAV doesn't).
func (i Info) Lossless() bool {
	if strings.HasPrefix(i.Codec, "pcm_") {
		return true
	}
	switch i.Codec {
	case "flac", "alac", "wavpack", "ape", "wmalossless", "tta":
		return true
	}
	return false
}

// Tags are the tags the toolkit uses, read from the file's and the audio
// stream's tags (Ogg keeps them on the stream). Text is valid UTF-8: old
// Latin-1 tags are read as Windows-1252.
type Tags struct {
	Title, Artist, AlbumArtist, Album, Genre string
	Year                                     int // 0 when unknown
	Track, TrackTotal, Disc, DiscTotal       int // 0 when unknown
	Compilation                              bool
	// Position is the track's side position on a record ("A1", "B6.1"): from
	// a VINYLPOSITION tag, or a track number tag that holds one (VinylFlow
	// writes either). "" when there's none.
	Position string
}

// ErrNoAudio means ffprobe read the file but found no audio stream in it.
var ErrNoAudio = errors.New("no audio stream")

// ErrCantRun means ffprobe itself couldn't be started (missing, not
// executable): no file was looked at, so nothing can be said about any of them.
var ErrCantRun = errors.New("ffprobe can't be run")

// Prober runs ffprobe.
type Prober struct {
	FFprobe string        // path to ffprobe
	Runner  ffmpeg.Runner // nil means ffmpeg.Exec
}

// Probe inspects one file. A file ffprobe can't read is an error: for an .m4a
// that usually means DRM the codec tag didn't show (SC-5), which the library
// scan decides.
func (p Prober) Probe(ctx context.Context, path string) (Info, error) {
	r := p.Runner
	if r == nil {
		r = ffmpeg.Exec{}
	}
	// "file:" so a name like "concat:x" or "-y" can't be taken for a protocol or
	// an option. string_validation=ignore passes tag bytes that aren't UTF-8
	// through as they are (by default ffprobe replaces them with U+FFFD), so old
	// Latin-1 tags can be read.
	out, err := ffmpeg.Output(ctx, r, p.FFprobe,
		"-v", "error", "-print_format", "json=string_validation=ignore",
		"-show_format", "-show_streams", "file:"+path)
	if err != nil {
		if cantStart(err) && ctx.Err() == nil {
			return Info{}, fmt.Errorf("%w: %w", ErrCantRun, err)
		}
		return Info{}, err
	}
	return parse(out)
}

// cantStart: ffprobe is missing or not allowed to run. Other failures (too
// many open files, a slow exit) are about this one file and don't stop a scan.
func cantStart(err error) bool {
	var notFound *exec.Error
	return errors.As(err, &notFound) || errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission)
}

type stream struct {
	CodecType     string            `json:"codec_type"`
	CodecName     string            `json:"codec_name"`
	CodecTag      string            `json:"codec_tag_string"`
	SampleRate    string            `json:"sample_rate"`
	Channels      int               `json:"channels"`
	BitsPerSample int               `json:"bits_per_sample"`
	BitsPerRaw    string            `json:"bits_per_raw_sample"`
	BitRate       string            `json:"bit_rate"`
	Duration      string            `json:"duration"`
	Disposition   map[string]int    `json:"disposition"`
	Tags          map[string]string `json:"tags"`
}

type output struct {
	Streams []stream `json:"streams"`
	Format  struct {
		FormatName string            `json:"format_name"`
		Duration   string            `json:"duration"`
		BitRate    string            `json:"bit_rate"`
		Tags       map[string]string `json:"tags"`
	} `json:"format"`
}

// drmTags are the codec tags of protected audio: Apple's FairPlay (drms, drma)
// and ISO common encryption (enca).
var drmTags = map[string]bool{"drms": true, "drma": true, "enca": true}

func parse(raw []byte) (Info, error) {
	// ffprobe passes non-UTF-8 tag bytes straight through; Go's JSON decoder would
	// turn them into U+FFFD. JSON's own syntax is ASCII, so fixing the bytes first
	// is safe.
	var o output
	if err := json.Unmarshal([]byte(layout.FixEncoding(string(raw))), &o); err != nil {
		return Info{}, fmt.Errorf("ffprobe output: %w", err)
	}
	var info Info
	var audio *stream
	videos := 0
	for i := range o.Streams {
		s := &o.Streams[i]
		switch s.CodecType {
		case "audio":
			info.AudioStreams++
			if audio == nil {
				audio = s
			}
			if drmTags[strings.ToLower(s.CodecTag)] {
				info.Protected = true
			}
		case "video":
			if s.Disposition["attached_pic"] != 1 {
				info.HasVideo = true
			} else if !info.HasCover {
				info.HasCover, info.CoverStream = true, videos
			}
			videos++
		}
	}
	if audio == nil {
		return Info{}, ErrNoAudio
	}
	info.Format = o.Format.FormatName
	info.Codec = audio.CodecName
	info.SampleRate = atoi(audio.SampleRate)
	info.Channels = audio.Channels
	info.BitsPerSample = audio.BitsPerSample
	if info.BitsPerSample == 0 {
		info.BitsPerSample = atoi(audio.BitsPerRaw)
	}
	info.BitRate = int64(atoi(audio.BitRate))
	info.StreamBitRate = info.BitRate > 0
	if info.BitRate == 0 {
		info.BitRate = int64(atoi(o.Format.BitRate))
	}
	info.Duration = seconds(o.Format.Duration)
	if info.Duration == 0 {
		info.Duration = seconds(audio.Duration)
	}
	info.Tags = readTags(o.Format.Tags, audio.Tags)
	info.Raw = rawTags(o.Format.Tags, audio.Tags)
	return info, nil
}

func atoi(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func seconds(s string) time.Duration {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(f) || f < 0 || f > 1e9 {
		return 0
	}
	return time.Duration(f * float64(time.Second))
}

// readTags merges tag maps, matching keys in any case. For each tag, the keys
// are tried in order (so "date" beats "originaldate"), each in every map,
// earlier maps first.
func readTags(maps ...map[string]string) Tags {
	lower := make([]map[string]string, len(maps))
	for i, m := range maps {
		lower[i] = map[string]string{}
		for k, v := range m {
			if v = strings.TrimSpace(v); v != "" {
				lower[i][strings.ToLower(k)] = v
			}
		}
	}
	get := func(keys ...string) string {
		for _, want := range keys {
			for _, m := range lower {
				if v, ok := m[want]; ok {
					return v
				}
			}
		}
		return ""
	}
	var t Tags
	t.Title = get("title")
	t.Artist = get("artist")
	t.AlbumArtist = get("album_artist", "album artist", "albumartist")
	t.Album = get("album")
	t.Genre = get("genre")
	t.Year = year(get("date", "year", "originaldate"))
	track := get("track", "tracknumber")
	t.Track, t.TrackTotal = numberOf(track)
	t.Position = strings.TrimSpace(get("vinylposition"))
	if t.Position == "" && t.Track == 0 {
		if p, _, _ := strings.Cut(track, "/"); strings.ContainsAny(p, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") {
			t.Position = strings.TrimSpace(p) // checked when the album is read
		}
	}
	if n := atoi(get("tracktotal", "totaltracks")); n > 0 {
		t.TrackTotal = n
	}
	t.Disc, t.DiscTotal = numberOf(get("disc", "discnumber", "tpa"))
	if n := atoi(get("disctotal", "totaldiscs")); n > 0 {
		t.DiscTotal = n
	}
	switch strings.ToLower(get("compilation", "itunescompilation", "tcmp")) {
	case "1", "true", "yes":
		t.Compilation = true
	}
	return t
}

// rawTags merges tag maps, keys in lower case; earlier maps win.
func rawTags(tagMaps ...map[string]string) map[string]string {
	raw := map[string]string{}
	for _, m := range tagMaps {
		// Sorted, so of two keys differing only in case the same one always wins
		// (upper case first).
		for _, k := range slices.Sorted(maps.Keys(m)) {
			v := m[k]
			lk := strings.ToLower(k)
			if _, ok := raw[lk]; !ok && strings.TrimSpace(v) != "" {
				raw[lk] = v
			}
		}
	}
	return raw
}

// numberOf reads "3", "3/12" or "03 of 12".
func numberOf(s string) (n, total int) {
	s = strings.ReplaceAll(s, " of ", "/")
	a, b, _ := strings.Cut(s, "/")
	return atoi(a), atoi(b)
}

// year reads the year from "2003", "2003-05-12" or "2003-05-12T00:00:00Z".
func year(s string) int {
	if len(s) < 4 {
		return 0
	}
	y := atoi(s[:4])
	if y < 1000 {
		return 0
	}
	return y
}
