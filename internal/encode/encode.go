// Package encode converts audio files with ffmpeg (EN-*, D32): to MP3, or to
// CD-format WAV for a player that needs it (EN-7). Each conversion writes a new
// file, which is checked before it counts: a failed, cancelled or unchecked
// conversion leaves nothing behind (EN-9).
//
// The arguments were settled against our own ffmpeg build: a CD-quality source
// comes out bit for bit; a mono one is copied to both channels at its own level
// (ffmpeg's default mixes it 3 dB down); 5.1 is mixed down to stereo; tags and
// cover art go into MP3s; a WAV for a player has the plain 44-byte header and no
// tags, as the JB7 writes its own.
package encode

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/moon127/brennan-toolkit/internal/ffmpeg"
	"github.com/moon127/brennan-toolkit/internal/probe"
)

// Format is what a file becomes.
type Format string

const (
	// MP3 is a constant-bit-rate MP3 at 44.1 kHz stereo, keeping tags and cover art.
	MP3 Format = "mp3"
	// CDWAV is a WAV exactly as a CD holds it: 16-bit PCM, 44.1 kHz, stereo, with
	// a plain 44-byte header and nothing else (EN-7).
	CDWAV Format = "cdwav"
)

// Bitrates are the MP3 bit rates offered, in kbit/s (EN-2).
var Bitrates = []int{128, 160, 192, 224, 256, 320}

// DefaultBitrate is the MP3 bit rate when none is chosen.
const DefaultBitrate = 320

// Target is a format, and for MP3 its bit rate.
type Target struct {
	Format  Format
	Bitrate int // kbit/s, for MP3; 0 means DefaultBitrate
}

func (t Target) bitrate() int {
	if t.Bitrate == 0 {
		return DefaultBitrate
	}
	return t.Bitrate
}

// Ext is the file extension the target's files get.
func (t Target) Ext() string {
	if t.Format == CDWAV {
		return ".wav"
	}
	return ".mp3"
}

// String names the target for people: "MP3 320k", "CD-quality WAV".
func (t Target) String() string {
	if t.Format == CDWAV {
		return "CD-quality WAV"
	}
	return fmt.Sprintf("MP3 %dk", t.bitrate())
}

// cdBytesPerSecond: 44,100 samples a second, 2 channels, 2 bytes each.
const cdBytesPerSecond = 44100 * 2 * 2

// wavHeader is the size of a plain WAV header (RIFF, fmt and data).
const wavHeader = 44

// Estimate is about how big a file converts to, for the space checks: a little
// over where the length is known. The cover art, copied as it is into an MP3,
// is taken as what's left of the source once its audio is counted, and at
// least 1 MB. Without a length, or with one ffprobe only guessed, it's a
// multiple of the source's size, enough for a 128k lossy source: as WAV it's 11
// times the size, as a 320k MP3 two and a half. The real sizes are checked
// again once the files are made.
func Estimate(in probe.Info, size int64, t Target) int64 {
	secs := in.Duration.Seconds()
	if secs <= 0 || LengthGuessed(in) {
		if t.Format == CDWAV {
			return 12 * size
		}
		return 3 * size
	}
	if t.Format == CDWAV {
		return int64(secs*cdBytesPerSecond) + cdBytesPerSecond + wavHeader // a second over
	}
	n := int64(secs*float64(t.bitrate())*1000/8) + 64<<10 // tags and padding
	if in.HasCover {
		art := int64(1 << 20)
		if in.BitRate > 0 {
			art = max(art, size-int64(secs*float64(in.BitRate)/8))
		}
		n += art
	}
	return n
}

// LengthGuessed: a raw stream (ADTS AAC, MP3 without an index) stores no
// length, so ffprobe guesses one from the bit rate, sometimes minutes out.
func LengthGuessed(in probe.Info) bool {
	return in.Format == "aac" || in.Format == "mp3"
}

// decodable are the audio codecs, as ffprobe names them, that our ffmpeg build
// decodes (ffmpeg/build.sh's DECODERS; a test keeps the two in step). ffprobe
// can name more: a voice recorder's ADPCM WAV, or AC-3 in an .mp4.
var decodable = map[string]bool{
	"pcm_s8": true, "pcm_u8": true, "pcm_s16le": true, "pcm_s16le_planar": true, "pcm_s24le": true,
	"pcm_s32le": true, "pcm_s64le": true, "pcm_f32le": true, "pcm_f64le": true, "pcm_s16be": true,
	"pcm_s24be": true, "pcm_s32be": true, "pcm_f32be": true, "pcm_f64be": true, "pcm_alaw": true,
	"pcm_mulaw": true, "flac": true, "alac": true, "aac": true, "aac_latm": true, "mp3": true, "mp2": true,
	"vorbis": true, "opus": true, "wmav1": true, "wmav2": true, "wmapro": true, "wmalossless": true,
	"ape": true, "wavpack": true,
}

// CanDecode: our ffmpeg can convert audio in this codec.
func CanDecode(codec string) bool { return decodable[codec] }

// sqrt2 lifts a mono source to its own level in each channel: ffmpeg copies a
// mono channel to left and right at -3 dB (1/sqrt 2).
const sqrt2 = "1.4142135623730951"

// Args are ffmpeg's arguments to convert src to out. art copies the source's
// cover into an MP3. Paths are given as "file:", so a name such as "concat:x"
// or "-y" can't be taken for a protocol or an option.
func Args(src, out string, in probe.Info, t Target, art bool) []string {
	args := []string{"-hide_banner", "-nostdin", "-v", "error", "-n"}
	if in.Channels == 2 {
		// Two channels are taken as left and right, whatever the file says: a WAV
		// marked, say, front-left and centre (some editors write that) would
		// otherwise be refused by the resampler.
		args = append(args, "-ch_layout", "stereo")
	}
	args = append(args, "-i", "file:"+src, "-map", "0:a:0")
	if t.Format == CDWAV {
		args = append(args, "-map_metadata", "-1")
	} else {
		if art {
			args = append(args, "-map", "0:v:"+strconv.Itoa(in.CoverStream), "-c:v", "copy", "-disposition:v:0", "attached_pic")
		}
		// Tags from the file and from its audio stream (where Ogg keeps them).
		args = append(args, "-map_metadata:g", "0:s:a:0", "-map_metadata:g", "0:g")
	}
	return append(append(args, audioArgs(in.Channels, t)...), "file:"+out)
}

// audioArgs convert the audio to the target, up to the output's name.
func audioArgs(channels int, t Target) []string {
	resample := "aresample=osr=44100:ochl=stereo"
	if t.Format == CDWAV {
		// s16 with triangular dither when the source has more bits; none is added
		// to a 16-bit source, which comes out bit for bit.
		resample += ":osf=s16:dither_method=triangular"
	}
	if channels == 1 {
		resample += ":rmvol=" + sqrt2
	}
	if t.Format == CDWAV {
		return []string{"-fflags", "+bitexact", "-flags:a", "+bitexact", "-af", resample, "-c:a", "pcm_s16le", "-f", "wav"}
	}
	return []string{"-af", resample, "-c:a", "libmp3lame", "-b:a", strconv.Itoa(t.bitrate()) + "k", "-id3v2_version", "3", "-f", "mp3"}
}

// ErrTooOld is an ffmpeg that can't do the conversions: an old version (the
// resampler options need 5.1 or later) or one built without LAME.
var ErrTooOld = errors.New("this ffmpeg can't convert as Brennan Toolkit needs")

// Check runs each target's conversion on a moment of generated silence, mono at
// 48 kHz so the resampler and the channel options are used, and writes nothing.
// It finds an ffmpeg that can't convert before anything is written.
func (e Encoder) Check(ctx context.Context, targets []Target) error {
	r := e.Runner
	if r == nil {
		r = ffmpeg.Exec{}
	}
	for _, t := range targets {
		args := append([]string{"-hide_banner", "-nostdin", "-v", "error", "-f", "lavfi", "-i",
			"anullsrc=r=48000:cl=mono", "-t", "0.1"}, audioArgs(1, t)...)
		args = append(args[:len(args)-2], "-f", "null", "-") // in place of -f mp3/wav
		if err := r.Run(ctx, ffmpeg.Cmd{Name: e.FFmpeg, Args: args}); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("%w (to %s): %w", ErrTooOld, t, err)
		}
	}
	return nil
}

// Prober reads a file's audio details (probe.Prober is the real one).
type Prober interface {
	Probe(ctx context.Context, path string) (probe.Info, error)
}

// Encoder runs conversions.
type Encoder struct {
	FFmpeg string        // path to ffmpeg
	Runner ffmpeg.Runner // nil means ffmpeg.Exec
	Probe  Prober        // checks each result
}

// ErrCheck is a conversion whose result failed its check.
var ErrCheck = errors.New("the converted file failed its check")

// Encode converts src, whose details are in, to the new file out, and returns
// out's size. If ffmpeg can't copy the cover art into an MP3, it converts again
// without it. On any error, out is removed.
func (e Encoder) Encode(ctx context.Context, src string, in probe.Info, out string, t Target) (int64, error) {
	n, err := e.encode(ctx, src, in, out, t)
	if err != nil {
		if rmErr := os.Remove(out); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			err = fmt.Errorf("%w (and %s couldn't be removed: %w)", err, out, rmErr)
		}
	}
	return n, err
}

func (e Encoder) encode(ctx context.Context, src string, in probe.Info, out string, t Target) (int64, error) {
	r := e.Runner
	if r == nil {
		r = ffmpeg.Exec{}
	}
	art := t.Format == MP3 && in.HasCover
	err := r.Run(ctx, ffmpeg.Cmd{Name: e.FFmpeg, Args: Args(src, out, in, t, art)})
	if err != nil && art && ctx.Err() == nil {
		_ = os.Remove(out) // try again without the art; a leftover would stop -n
		err = r.Run(ctx, ffmpeg.Cmd{Name: e.FFmpeg, Args: Args(src, out, in, t, false)})
	}
	if err != nil {
		return 0, err
	}
	if err := e.check(ctx, in, out, t); err != nil {
		return 0, err
	}
	st, err := os.Stat(out)
	if err != nil {
		return 0, err
	}
	return st.Size(), nil
}

// check reads the result back: the format it should be, as long as the source.
func (e Encoder) check(ctx context.Context, in probe.Info, out string, t Target) error {
	got, err := e.Probe.Probe(ctx, out)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w: %w", ErrCheck, err)
	}
	codec := map[Format]string{MP3: "mp3", CDWAV: "pcm_s16le"}[t.Format]
	if got.Codec != codec || got.SampleRate != 44100 || got.Channels != 2 {
		return fmt.Errorf("%w: it's %s, %d Hz, %d channels", ErrCheck, got.Codec, got.SampleRate, got.Channels)
	}
	if in.Duration > 0 && !LengthGuessed(in) {
		diff := got.Duration - in.Duration
		if diff < 0 {
			diff = -diff
		}
		if diff > time.Second+in.Duration/200 { // MP3 adds a few ms; more is a cut-short file
			return fmt.Errorf("%w: it's %s long, and the original %s", ErrCheck,
				got.Duration.Round(time.Millisecond), in.Duration.Round(time.Millisecond))
		}
	}
	if t.Format == CDWAV {
		return plainWAV(out)
	}
	return nil
}

// PlainWAV: the file is a plain WAV as the JB7 writes it: the 44-byte header
// (RIFF, a 16-byte PCM fmt chunk, then data) and the audio, with nothing else
// before or after it, and sizes that add up (a streamed WAV's don't). A file
// that can't be read isn't plain.
func PlainWAV(path string) bool { return plainWAV(path) == nil }

// plainWAV: the 44-byte header a CD-format WAV should have, with the data
// straight after it.
func plainWAV(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	h := make([]byte, wavHeader)
	if _, err := io.ReadFull(f, h); err != nil {
		return fmt.Errorf("%w: %w", ErrCheck, err)
	}
	if !bytes.Equal(h[0:4], []byte("RIFF")) || !bytes.Equal(h[8:16], []byte("WAVEfmt ")) ||
		binary.LittleEndian.Uint32(h[16:20]) != 16 || binary.LittleEndian.Uint16(h[20:22]) != 1 ||
		!bytes.Equal(h[36:40], []byte("data")) {
		return fmt.Errorf("%w: it hasn't a plain 44-byte WAV header", ErrCheck)
	}
	data := int64(binary.LittleEndian.Uint32(h[40:44]))
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if int64(binary.LittleEndian.Uint32(h[4:8])) != 36+data || st.Size() != wavHeader+data+data%2 {
		return fmt.Errorf("%w: its sizes don't add up, or something follows the audio", ErrCheck)
	}
	return nil
}

// Job is one file to convert.
type Job struct {
	Source string
	Info   probe.Info
	Out    string
	Target Target
}

// Workers is how many conversions run at once: one per processor, as ffmpeg
// uses one for audio.
func Workers() int { return max(1, runtime.NumCPU()) }

// All converts the jobs, workers at a time, calling done (from one goroutine
// at a time) after each finishes, with its index and new size. It stops at the
// first error, which it returns; outputs already made are left for the caller,
// which owns the folder they're in.
func (e Encoder) All(ctx context.Context, jobs []Job, workers int, done func(i int, size int64)) ([]int64, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	sizes := make([]int64, len(jobs))
	next := make(chan int)
	var mu sync.Mutex
	var first error
	var wg sync.WaitGroup
	for range min(max(1, workers), len(jobs)) {
		wg.Go(func() {
			for i := range next {
				n, err := e.Encode(ctx, jobs[i].Source, jobs[i].Info, jobs[i].Out, jobs[i].Target)
				mu.Lock()
				if err != nil {
					if first == nil {
						first = fmt.Errorf("%s: %w", jobs[i].Source, err)
						cancel()
					}
				} else if first == nil {
					sizes[i] = n
					if done != nil {
						done(i, n)
					}
				}
				mu.Unlock()
			}
		})
	}
feed:
	for i := range jobs {
		select {
		case next <- i:
		case <-ctx.Done():
			break feed
		}
	}
	close(next)
	wg.Wait()
	if first == nil && ctx.Err() != nil { // cancelled before any job began
		first = ctx.Err()
	}
	return sizes, first
}
