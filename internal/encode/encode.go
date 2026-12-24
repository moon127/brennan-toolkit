// Package encode converts audio files with ffmpeg (EN-*, D32, D33): to MP3, or
// to CD-format WAV for a player that needs it (EN-7), and, for the music library
// on a computer, to FLAC or AAC. Each conversion writes a new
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
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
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
	// FLAC is lossless: the same audio, sample rate, channels and bit depth,
	// with the tags and cover art. It's checked bit for bit against the source.
	FLAC Format = "flac"
	// AAC is AAC-LC in an .m4a at a constant bit rate, keeping the channels,
	// the tags and cover art; a sample rate over 48 kHz is brought down.
	AAC Format = "aac"
)

// Lossy: the target loses something of the source.
func (f Format) Lossy() bool { return f == MP3 || f == AAC }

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
	switch t.Format {
	case CDWAV:
		return ".wav"
	case FLAC:
		return ".flac"
	case AAC:
		return ".m4a"
	}
	return ".mp3"
}

// String names the target for people: "MP3 320k", "CD-quality WAV", "FLAC",
// "AAC 256k".
func (t Target) String() string {
	switch t.Format {
	case CDWAV:
		return "CD-quality WAV"
	case FLAC:
		return "FLAC"
	case AAC:
		return fmt.Sprintf("AAC %dk", t.bitrate())
	}
	return fmt.Sprintf("MP3 %dk", t.bitrate())
}

// aacRate is the sample rate an AAC keeps: the source's, up to 48 kHz; above
// that, 44.1 kHz for the CD family (88.2, 176.4 kHz) and 48 kHz otherwise.
func aacRate(in int) int {
	switch {
	case in <= 48000:
		return in
	case in%44100 == 0:
		return 44100
	}
	return 48000
}

// KeepsExactly: FLAC holds this source's samples exactly. It holds integer
// samples of up to 24 bits; floating-point and 32-bit audio would be changed.
func KeepsExactly(in probe.Info) bool {
	switch in.Codec {
	case "pcm_f32le", "pcm_f64le", "pcm_f32be", "pcm_f64be", "pcm_s32le", "pcm_s32be", "pcm_s64le":
		return false
	}
	return in.BitsPerSample <= 24
}

// cdBytesPerSecond: 44,100 samples a second, 2 channels, 2 bytes each.
const cdBytesPerSecond = 44100 * 2 * 2

// wavHeader is the size of a plain WAV header (RIFF, fmt and data).
const wavHeader = 44

// Estimate is about how big a file converts to, for the space checks: a little
// over where the length is known. The cover art, copied as it is into an MP3,
// is taken as what's left of the source once its audio is counted (at least
// 64 KB), or 1 MB when the audio's bit rate isn't known. Without a length, or with one ffprobe only guessed, it's a
// multiple of the source's size, enough for a 128k lossy source: as WAV it's 11
// times the size, as a 320k MP3 two and a half. The real sizes are checked
// again once the files are made.
func Estimate(in probe.Info, size int64, t Target) int64 {
	secs := in.Duration.Seconds()
	if t.Format == FLAC {
		// About 60% of the uncompressed audio; a lossless source is already
		// about that, so no more than its size, and its art comes along.
		raw := int64(secs * float64(in.SampleRate*in.Channels*((max(in.BitsPerSample, 16)+7)/8)))
		if raw <= 0 {
			return size
		}
		return min(size, raw*6/10+64<<10)
	}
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
		art := int64(1 << 20) // a guess, when the audio's share isn't known
		if in.StreamBitRate && in.BitRate > 0 {
			art = max(64<<10, size-int64(secs*float64(in.BitRate)/8))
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
	} else { // tags and art go into MP3, FLAC and AAC alike
		if art {
			args = append(args, "-map", "0:v:"+strconv.Itoa(in.CoverStream), "-c:v", "copy", "-disposition:v:0", "attached_pic")
		}
		// Tags from the file and from its audio stream (where Ogg keeps them).
		args = append(args, "-map_metadata:g", "0:s:a:0", "-map_metadata:g", "0:g")
	}
	return append(append(args, audioArgs(in, t)...), "file:"+out)
}

// audioArgs convert the audio to the target, up to the output's name.
func audioArgs(in probe.Info, t Target) []string {
	switch t.Format {
	case FLAC: // as it is: ffmpeg keeps the rate, channels and bit depth
		return []string{"-c:a", "flac", "-f", "flac"}
	case AAC:
		var af []string
		if r := aacRate(in.SampleRate); r != in.SampleRate {
			af = []string{"-af", "aresample=osr=" + strconv.Itoa(r)}
		}
		return append(af, "-c:a", "aac", "-b:a", strconv.Itoa(t.bitrate())+"k", "-movflags", "+faststart", "-f", "ipod")
	}
	channels := in.Channels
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
// 96 kHz so the resampler and the channel options are used, and writes nothing.
// It finds an ffmpeg that can't convert before anything is written.
func (e Encoder) Check(ctx context.Context, targets []Target) error {
	r := e.Runner
	if r == nil {
		r = ffmpeg.Exec{}
	}
	for _, t := range targets {
		// Mono, and stereo given as Args gives it (-ch_layout, which ffmpeg
		// before 5.1 doesn't know).
		for _, in := range [][]string{{"-f", "lavfi", "-i", "anullsrc=r=96000:cl=mono"},
			{"-ch_layout", "stereo", "-f", "lavfi", "-i", "anullsrc=r=96000:cl=stereo"}} {
			channels := 1
			if len(in) > 4 {
				channels = 2
			}
			args := append(append([]string{"-hide_banner", "-nostdin", "-v", "error"}, in...), "-t", "0.1")
			args = append(args, audioArgs(probe.Info{Channels: channels, SampleRate: 96000}, t)...)
			args = append(args[:len(args)-2], "-f", "null", "-") // in place of the -f
			if err := r.Run(ctx, ffmpeg.Cmd{Name: e.FFmpeg, Args: args}); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return fmt.Errorf("%w (to %s): %w", ErrTooOld, t, err)
			}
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
	// Strict is for a copy that may replace its original (shrink): a decode
	// error fails it (ffmpeg's -xerror; without it, ffmpeg skips what it can't
	// read and exits 0), cover art that can't be copied fails it rather than
	// being left out, and the check also needs the original's tags and art.
	Strict bool
}

// ErrMetadata is a copy that lacks some of its original's tags or its art.
var ErrMetadata = errors.New("the copy hasn't all its original's tags and cover art")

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
	art := t.Format != CDWAV && in.HasCover
	err := r.Run(ctx, ffmpeg.Cmd{Name: e.FFmpeg, Args: e.args(src, out, in, t, art)})
	if err != nil && art && ctx.Err() == nil && !e.Strict {
		_ = os.Remove(out) // try again without the art; a leftover would stop -n
		err = r.Run(ctx, ffmpeg.Cmd{Name: e.FFmpeg, Args: e.args(src, out, in, t, false)})
	}
	if err != nil {
		return 0, err
	}
	if err := e.Verify(ctx, src, in, out, t); err != nil {
		return 0, err
	}
	st, err := os.Stat(out)
	if err != nil {
		return 0, err
	}
	return st.Size(), nil
}

// args are Args, with -xerror when strict.
func (e Encoder) args(src, out string, in probe.Info, t Target, art bool) []string {
	a := Args(src, out, in, t, art)
	if e.Strict {
		a = slices.Insert(a, slices.Index(a, "-n")+1, "-xerror")
	}
	return a
}

// Verify reads a converted file back: the format it should be, as long as the
// source, and for FLAC the very same audio as src, sample for sample. A file
// that passes can stand in for its source.
func (e Encoder) Verify(ctx context.Context, src string, in probe.Info, out string, t Target) error {
	got, err := e.Probe.Probe(ctx, out)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w: %w", ErrCheck, err)
	}
	codec := map[Format]string{MP3: "mp3", CDWAV: "pcm_s16le", FLAC: "flac", AAC: "aac"}[t.Format]
	rate, channels := 44100, 2
	switch t.Format {
	case FLAC:
		rate, channels = in.SampleRate, in.Channels
	case AAC:
		rate, channels = aacRate(in.SampleRate), in.Channels
	}
	if got.Codec != codec || got.SampleRate != rate || got.Channels != channels {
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
	if e.Strict && t.Format != CDWAV {
		if err := sameMetadata(in, got); err != nil {
			return err
		}
	}
	switch t.Format {
	case CDWAV:
		return plainWAV(out)
	case FLAC:
		return e.same(ctx, src, out)
	}
	return nil
}

// sameMetadata: the copy has each tag its original has, and its cover art.
func sameMetadata(in, got probe.Info) error {
	a, b := in.Tags, got.Tags
	var missing []string
	for _, f := range []struct {
		name string
		ok   bool
	}{
		{"title", a.Title == "" || a.Title == b.Title},
		{"artist", a.Artist == "" || a.Artist == b.Artist},
		{"album artist", a.AlbumArtist == "" || a.AlbumArtist == b.AlbumArtist},
		{"album", a.Album == "" || a.Album == b.Album},
		{"genre", a.Genre == "" || a.Genre == b.Genre},
		{"year", a.Year == 0 || a.Year == b.Year},
		{"track number", a.Track == 0 || a.Track == b.Track},
		{"disc number", a.Disc == 0 || a.Disc == b.Disc},
		{"cover art", !in.HasCover || got.HasCover},
	} {
		if !f.ok {
			missing = append(missing, f.name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w: its %s", ErrMetadata, strings.Join(missing, ", "))
	}
	return nil
}

// same: src and out hold the same audio, sample for sample. Each is decoded to
// 24-bit PCM (exact for the sources FLAC takes, KeepsExactly) and hashed.
func (e Encoder) same(ctx context.Context, src, out string) error {
	a, err := e.audioHash(ctx, src)
	if err != nil {
		return err
	}
	b, err := e.audioHash(ctx, out)
	if err != nil {
		return err
	}
	if !bytes.Equal(a, b) {
		return fmt.Errorf("%w: its audio isn't the same as the original's", ErrCheck)
	}
	return nil
}

func (e Encoder) audioHash(ctx context.Context, path string) ([]byte, error) {
	return AudioHash(ctx, e.Runner, e.FFmpeg, path)
}

// AudioHash decodes the file's first audio stream to 24-bit PCM and hashes
// it, so two files with the same hash hold the same sound, sample for sample
// (for sources up to 24 bits). Any damage in the sound is an error. A nil
// runner means ffmpeg.Exec.
func AudioHash(ctx context.Context, r ffmpeg.Runner, ff, path string) ([]byte, error) {
	return audioHash(ctx, r, ff, path, true)
}

// AudioHashAnyway is AudioHash passing over damage (a broken frame in an old
// MP3): what decodes is hashed, the same way each time.
func AudioHashAnyway(ctx context.Context, r ffmpeg.Runner, ff, path string) ([]byte, error) {
	return audioHash(ctx, r, ff, path, false)
}

func audioHash(ctx context.Context, r ffmpeg.Runner, ff, path string, strict bool) ([]byte, error) {
	if r == nil {
		r = ffmpeg.Exec{}
	}
	w := &pcmHash{h: sha256.New()}
	args := []string{"-hide_banner", "-nostdin", "-v", "error"}
	if strict {
		args = append(args, "-xerror")
	}
	err := r.Run(ctx, ffmpeg.Cmd{Name: ff, Stdout: w, Args: append(args, "-i", "file:"+path, "-map", "0:a:0", "-map_metadata", "-1", "-fflags", "+bitexact", "-flags:a", "+bitexact",
		"-c:a", "pcm_s24le", "-f", "wav", "pipe:1")})
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: couldn't read back %s: %w", ErrCheck, path, err)
	}
	if !w.found || w.n == 0 {
		return nil, fmt.Errorf("%w: no audio read back from %s", ErrCheck, path)
	}
	return w.h.Sum(nil), nil
}

// pcmHash hashes a WAV stream's audio: what follows its data chunk's header.
// The header before it isn't hashed: it may name the channels differently.
type pcmHash struct {
	h     hash.Hash
	head  []byte
	found bool
	n     int64 // audio bytes hashed
}

func (p *pcmHash) Write(b []byte) (int, error) {
	if p.found {
		p.n += int64(len(b))
		return p.h.Write(b)
	}
	p.head = append(p.head, b...)
	for off := 12; len(p.head) >= off+8; {
		size := binary.LittleEndian.Uint32(p.head[off+4 : off+8])
		if bytes.Equal(p.head[off:off+4], []byte("data")) {
			p.found = true
			p.n += int64(len(p.head) - off - 8)
			p.h.Write(p.head[off+8:])
			p.head = nil
			break
		}
		if size > 1<<20 { // no header chunk is that big
			return 0, errors.New("not a WAV stream")
		}
		off += 8 + int(size+size%2)
	}
	return len(b), nil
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
				if ctx.Err() != nil {
					continue // a job handed out as another failed: don't start it
				}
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
		// select picks at random when both are ready, so check for a stop
		// first: no job is handed out after a failure is known.
		if ctx.Err() != nil {
			break
		}
		select {
		case next <- i:
		case <-ctx.Done():
			break feed
		}
	}
	close(next)
	wg.Wait()
	if first == nil && ctx.Err() != nil { // cancelled from outside: some jobs may not have run
		first = ctx.Err()
	}
	return sizes, first
}
