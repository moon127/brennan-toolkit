package encode

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/moon127/brennan-toolkit/internal/ffmpeg"
	"github.com/moon127/brennan-toolkit/internal/probe"
)

func TestTarget(t *testing.T) {
	for _, c := range []struct {
		t         Target
		ext, name string
	}{
		{Target{Format: MP3}, ".mp3", "MP3 320k"},
		{Target{Format: MP3, Bitrate: 192}, ".mp3", "MP3 192k"},
		{Target{Format: CDWAV}, ".wav", "CD-quality WAV"},
	} {
		if c.t.Ext() != c.ext || c.t.String() != c.name {
			t.Errorf("%+v: %q %q", c.t, c.t.Ext(), c.t.String())
		}
	}
}

func TestEstimate(t *testing.T) {
	minute := probe.Info{Duration: time.Minute}
	if got := Estimate(minute, 1, Target{Format: CDWAV}); got != 60*cdBytesPerSecond+cdBytesPerSecond+44 {
		t.Errorf("WAV minute: %d", got)
	}
	mp3 := Estimate(minute, 1, Target{Format: MP3})
	if want := int64(60 * 40000); mp3 < want || mp3 > want+want/20 {
		t.Errorf("MP3 320k minute: %d, want about %d", mp3, want)
	}
	art := minute
	art.HasCover = true
	if Estimate(art, 1, Target{Format: MP3}) <= mp3 {
		t.Error("cover art not allowed for")
	}
	if Estimate(minute, 1, Target{Format: MP3, Bitrate: 128}) >= mp3 {
		t.Error("128k not smaller")
	}
	if got := Estimate(probe.Info{}, 1000, Target{Format: CDWAV}); got != 12000 {
		t.Errorf("unknown length, WAV: %d", got)
	}
	if got := Estimate(probe.Info{}, 1000, Target{Format: MP3}); got != 3000 {
		t.Errorf("unknown length, MP3: %d", got)
	}
	if got := Estimate(probe.Info{Format: "aac", Duration: time.Hour}, 1000, Target{Format: MP3}); got != 3000 {
		t.Errorf("guessed length: %d, want it ignored", got)
	}
	// Big art: what's left of the source after its audio.
	big := probe.Info{Duration: time.Minute, HasCover: true, BitRate: 1_000_000}
	audio := int64(60 * 1_000_000 / 8)
	if got := Estimate(big, audio+8<<20, Target{Format: MP3}); got < 60*40000+8<<20 {
		t.Errorf("8 MB of art: %d", got)
	}
}

func TestArgs(t *testing.T) {
	stereo := probe.Info{Channels: 2}
	mono := probe.Info{Channels: 1}
	wav := strings.Join(Args("in.flac", "out.wav", stereo, Target{Format: CDWAV}, true), " ")
	for _, want := range []string{"-n -ch_layout stereo -i file:in.flac -map 0:a:0 ", "-map_metadata -1", "+bitexact",
		"aresample=osr=44100:ochl=stereo:osf=s16:dither_method=triangular -c:a pcm_s16le -f wav file:out.wav"} {
		if !strings.Contains(wav, want) {
			t.Errorf("WAV args lack %q:\n%s", want, wav)
		}
	}
	if mp3m := strings.Join(Args("a", "b", mono, Target{Format: MP3}, false), " "); strings.Contains(mp3m, "ch_layout") {
		t.Errorf("mono isn't relabelled:\n%s", mp3m)
	}
	if strings.Contains(wav, "0:v") || strings.Contains(wav, "rmvol") {
		t.Errorf("WAV args: no art, and stereo isn't lifted:\n%s", wav)
	}
	mp3 := strings.Join(Args("-y.m4a", "out.mp3", mono, Target{Format: MP3, Bitrate: 256}, true), " ")
	for _, want := range []string{"-i file:-y.m4a", "-map 0:v:0 -c:v copy -disposition:v:0 attached_pic",
		"-map_metadata:g 0:s:a:0 -map_metadata:g 0:g", "aresample=osr=44100:ochl=stereo:rmvol=" + sqrt2, "-c:a libmp3lame -b:a 256k",
		"-id3v2_version 3 -f mp3 file:out.mp3"} {
		if !strings.Contains(mp3, want) {
			t.Errorf("MP3 args lack %q:\n%s", want, mp3)
		}
	}
	if s := strings.Join(Args("a", "b", stereo, Target{Format: MP3}, false), " "); strings.Contains(s, "0:v") || !strings.Contains(s, "320k") {
		t.Errorf("MP3 args without art, default rate:\n%s", s)
	}
	third := probe.Info{Channels: 2, HasCover: true, CoverStream: 2}
	if s := strings.Join(Args("a", "b", third, Target{Format: MP3}, true), " "); !strings.Contains(s, "-map 0:v:2 -c:v copy -disposition:v:0 attached_pic") {
		t.Errorf("cover from the third video stream:\n%s", s)
	}
}

func TestCheck(t *testing.T) {
	r := &fakeRunner{run: func(context.Context, []string) error { return nil }}
	e := Encoder{FFmpeg: "ffmpeg", Runner: r}
	if err := e.Check(context.Background(), []Target{{Format: MP3}, {Format: CDWAV}}); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 2 {
		t.Fatalf("calls %q", r.calls)
	}
	mp3 := strings.Join(r.calls[0], " ")
	if !strings.Contains(mp3, "-f lavfi -i anullsrc=r=48000:cl=mono -t 0.1 -af aresample=osr=44100:ochl=stereo:rmvol=") ||
		!strings.HasSuffix(mp3, "-c:a libmp3lame -b:a 320k -id3v2_version 3 -f null -") {
		t.Errorf("MP3 check: %s", mp3)
	}
	if wav := strings.Join(r.calls[1], " "); !strings.HasSuffix(wav, "-c:a pcm_s16le -f null -") {
		t.Errorf("WAV check: %s", wav)
	}
	e.Runner = &fakeRunner{run: func(context.Context, []string) error { return errors.New("Option 'ochl' not found") }}
	if err := e.Check(context.Background(), []Target{{Format: MP3}}); !errors.Is(err, ErrTooOld) || !strings.Contains(err.Error(), "ochl") {
		t.Errorf("old ffmpeg: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	e.Runner = &fakeRunner{run: func(ctx context.Context, _ []string) error { return ctx.Err() }}
	if err := e.Check(ctx, []Target{{Format: MP3}}); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}

// decodable must match the decoders our ffmpeg build has (less the image ones,
// which are for cover art).
func TestDecodableMatchesTheBuild(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "ffmpeg", "build.sh"))
	if err != nil {
		t.Fatal(err)
	}
	var built []string
	for _, line := range strings.Split(string(b), "\n") {
		// TrimSpace: a Windows checkout may give the script CRLF line endings.
		if list, ok := strings.CutPrefix(strings.TrimSpace(line), "DECODERS="); ok {
			built = strings.Split(list, ",")
		}
	}
	want := map[string]bool{}
	for _, d := range built {
		switch d {
		case "mjpeg", "png", "bmp":
		case "mp3float", "mp2float": // other decoders for codecs ffprobe calls mp3 and mp2
		default:
			want[d] = true
		}
	}
	if len(want) == 0 || !maps.Equal(want, decodable) {
		t.Errorf("build.sh decodes %v\nencode.decodable has %v", slices.Sorted(maps.Keys(want)), slices.Sorted(maps.Keys(decodable)))
	}
	if !CanDecode("alac") || CanDecode("adpcm_ima_wav") {
		t.Error("CanDecode")
	}
}

// fakeRunner writes the output file named by the last argument, or fails.
type fakeRunner struct {
	mu    sync.Mutex
	calls [][]string
	run   func(ctx context.Context, args []string) error
}

func (f *fakeRunner) Run(ctx context.Context, c ffmpeg.Cmd) error {
	f.mu.Lock()
	f.calls = append(f.calls, c.Args)
	f.mu.Unlock()
	if f.run != nil {
		return f.run(ctx, c.Args)
	}
	return writeOut(c.Args, wavBytes(100))
}

func writeOut(args []string, b []byte) error {
	return os.WriteFile(strings.TrimPrefix(args[len(args)-1], "file:"), b, 0o644)
}

func wavBytes(data int) []byte {
	b := make([]byte, 44+data)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+data)) //nolint:gosec // small
	binary.LittleEndian.PutUint32(b[40:], uint32(data))   //nolint:gosec // small
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16) // fmt chunk size
	binary.LittleEndian.PutUint16(b[20:], 1)  // PCM
	copy(b[36:], "data")
	return b
}

func TestPlainWAV(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, b []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if !PlainWAV(write("plain.wav", wavBytes(8))) {
		t.Error("plain WAV not plain")
	}
	ext := wavBytes(8)
	binary.LittleEndian.PutUint16(ext[20:], 0xFFFE) // WAVE_FORMAT_EXTENSIBLE
	list := wavBytes(8)
	copy(list[36:], "LIST")
	trailing := append(wavBytes(8), []byte("id3 \x00\x00\x00\x00")...)
	streamed := wavBytes(8)
	binary.LittleEndian.PutUint32(streamed[4:], 0xFFFFFFFF)
	binary.LittleEndian.PutUint32(streamed[40:], 0xFFFFFFFF)
	for name, b := range map[string][]byte{"ext.wav": ext, "list.wav": list, "short.wav": []byte("RIFF"),
		"trailing.wav": trailing, "streamed.wav": streamed} {
		if PlainWAV(write(name, b)) {
			t.Errorf("%s counted as plain", name)
		}
	}
	if PlainWAV(filepath.Join(dir, "missing.wav")) {
		t.Error("missing file counted as plain")
	}
}

// fakeProbe reports the same details for every file, or an error.
type fakeProbe struct {
	info probe.Info
	err  error
}

func (f fakeProbe) Probe(context.Context, string) (probe.Info, error) { return f.info, f.err }

var cdInfo = probe.Info{Codec: "pcm_s16le", SampleRate: 44100, Channels: 2, Duration: 3 * time.Second}

func TestEncode(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "1.wav")
	r := &fakeRunner{}
	e := Encoder{FFmpeg: "ffmpeg", Runner: r, Probe: fakeProbe{info: cdInfo}}
	n, err := e.Encode(context.Background(), "in.flac", probe.Info{Duration: 3 * time.Second, HasCover: true}, out, Target{Format: CDWAV})
	if err != nil || n != 144 {
		t.Fatalf("Encode: %d, %v", n, err)
	}
	if len(r.calls) != 1 || slices.Contains(r.calls[0], "0:v:0") {
		t.Errorf("calls: %q", r.calls)
	}
}

// A raw stream's length is only ffprobe's guess: it isn't held against the result.
func TestEncodeGuessedLength(t *testing.T) {
	out := filepath.Join(t.TempDir(), "1.wav")
	long := cdInfo
	long.Duration = time.Hour
	e := Encoder{FFmpeg: "ffmpeg", Runner: &fakeRunner{}, Probe: fakeProbe{info: long}}
	if _, err := e.Encode(context.Background(), "in.aac", probe.Info{Duration: time.Minute, Format: "aac"}, out, Target{Format: CDWAV}); err != nil {
		t.Error(err)
	}
}

func TestEncodeRetriesWithoutArt(t *testing.T) {
	out := filepath.Join(t.TempDir(), "1.mp3")
	r := &fakeRunner{run: func(_ context.Context, args []string) error {
		if err := writeOut(args, []byte("partial")); err != nil {
			return err
		}
		if slices.Contains(args, "0:v:0") {
			return errors.New("art can't go in an MP3")
		}
		return nil
	}}
	mp3 := probe.Info{Codec: "mp3", SampleRate: 44100, Channels: 2, Duration: 3 * time.Second}
	e := Encoder{FFmpeg: "ffmpeg", Runner: r, Probe: fakeProbe{info: mp3}}
	if _, err := e.Encode(context.Background(), "in.m4a", probe.Info{HasCover: true}, out, Target{Format: MP3}); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 2 || slices.Contains(r.calls[1], "0:v:0") {
		t.Errorf("calls: %q", r.calls)
	}
}

func TestEncodeFails(t *testing.T) {
	ctx := context.Background()
	wavOut := func(t *testing.T) string { return filepath.Join(t.TempDir(), "1.wav") }
	fails := func(_ context.Context, args []string) error {
		_ = writeOut(args, []byte("partial"))
		return errors.New("broken")
	}
	for _, c := range []struct {
		name  string
		run   func(context.Context, []string) error
		probe fakeProbe
		in    probe.Info
		want  string
	}{
		{"ffmpeg fails", fails, fakeProbe{info: cdInfo}, probe.Info{}, "broken"},
		{"art and no art both fail", fails, fakeProbe{info: cdInfo}, probe.Info{HasCover: true}, "broken"},
		{"unreadable result", nil, fakeProbe{err: errors.New("garbage")}, probe.Info{}, "failed its check: garbage"},
		{"wrong format", nil, fakeProbe{info: probe.Info{Codec: "pcm_s24le", SampleRate: 96000, Channels: 2}}, probe.Info{}, "pcm_s24le, 96000 Hz"},
		{"cut short", nil, fakeProbe{info: cdInfo}, probe.Info{Duration: time.Minute}, "3s long, and the original 1m0s"},
		{"too long", nil, fakeProbe{info: probe.Info{Codec: "pcm_s16le", SampleRate: 44100, Channels: 2, Duration: time.Hour}}, probe.Info{Duration: time.Minute}, "1h0m0s long"},
		{"not a plain header", func(_ context.Context, args []string) error {
			b := wavBytes(100)
			copy(b[36:], "LIST")
			return writeOut(args, b)
		}, fakeProbe{info: cdInfo}, probe.Info{}, "plain 44-byte"},
		{"too short for a header", func(_ context.Context, args []string) error {
			return writeOut(args, []byte("RIFF"))
		}, fakeProbe{info: cdInfo}, probe.Info{}, "failed its check"},
	} {
		t.Run(c.name, func(t *testing.T) {
			out := wavOut(t)
			e := Encoder{FFmpeg: "ffmpeg", Runner: &fakeRunner{run: c.run}, Probe: c.probe}
			_, err := e.Encode(ctx, "in.flac", c.in, out, Target{Format: CDWAV})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %v, want %q", err, c.want)
			}
			if _, err := os.Stat(out); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("output left behind: %v", err)
			}
		})
	}
	t.Run("output vanishes", func(t *testing.T) {
		out := wavOut(t)
		e := Encoder{FFmpeg: "ffmpeg", Runner: &fakeRunner{}, Probe: removing{out}}
		if _, err := e.Encode(ctx, "in.flac", probe.Info{}, out, Target{Format: MP3}); err == nil {
			t.Error("no error")
		}
	})
	t.Run("output can't be removed", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "dir")
		r := &fakeRunner{run: func(context.Context, []string) error {
			if err := os.MkdirAll(filepath.Join(out, "x"), 0o755); err != nil {
				return err
			}
			return errors.New("broken")
		}}
		e := Encoder{FFmpeg: "ffmpeg", Runner: r, Probe: fakeProbe{info: cdInfo}}
		if _, err := e.Encode(ctx, "in.flac", probe.Info{}, out, Target{Format: CDWAV}); err == nil || !strings.Contains(err.Error(), "couldn't be removed") {
			t.Errorf("error %v", err)
		}
	})
	t.Run("cancelled while checking", func(t *testing.T) {
		cctx, cancel := context.WithCancel(ctx)
		e := Encoder{FFmpeg: "ffmpeg", Runner: &fakeRunner{}, Probe: cancelling{cancel}}
		if _, err := e.Encode(cctx, "in.flac", probe.Info{}, wavOut(t), Target{Format: CDWAV}); !errors.Is(err, context.Canceled) {
			t.Errorf("error %v", err)
		}
	})
}

// removing is a prober that deletes the file it's asked about, and approves it.
type removing struct{ path string }

func (r removing) Probe(context.Context, string) (probe.Info, error) {
	_ = os.Remove(r.path)
	return probe.Info{Codec: "mp3", SampleRate: 44100, Channels: 2}, nil
}

type cancelling struct{ cancel func() }

func (c cancelling) Probe(context.Context, string) (probe.Info, error) {
	c.cancel()
	return probe.Info{}, context.Canceled
}

func jobs(dir string, n int) []Job {
	js := make([]Job, n)
	for i := range js {
		js[i] = Job{Source: fmt.Sprintf("in%d.flac", i), Out: filepath.Join(dir, fmt.Sprintf("%d.wav", i)), Target: Target{Format: CDWAV}}
	}
	return js
}

func TestAll(t *testing.T) {
	dir := t.TempDir()
	e := Encoder{FFmpeg: "ffmpeg", Runner: &fakeRunner{}, Probe: fakeProbe{info: cdInfo}}
	var done []int
	sizes, err := e.All(context.Background(), jobs(dir, 5), 3, func(i int, n int64) {
		done = append(done, i)
		if n != 144 {
			t.Errorf("size %d", n)
		}
	})
	if err != nil || len(done) != 5 || !slices.Equal(sizes, []int64{144, 144, 144, 144, 144}) {
		t.Errorf("All: %v, %v, %v", sizes, done, err)
	}
	if Workers() < 1 {
		t.Error("no workers")
	}
	if _, err := e.All(context.Background(), nil, 0, nil); err != nil {
		t.Errorf("no jobs: %v", err)
	}
}

func TestAllStopsAtFirstError(t *testing.T) {
	dir := t.TempDir()
	var started atomic.Int32
	r := &fakeRunner{run: func(ctx context.Context, args []string) error {
		started.Add(1)
		if strings.Contains(strings.Join(args, " "), "in1.flac") {
			return errors.New("broken")
		}
		<-ctx.Done() // the others wait until the failure cancels them
		return fmt.Errorf("ffmpeg: %w", ctx.Err())
	}}
	e := Encoder{FFmpeg: "ffmpeg", Runner: r, Probe: fakeProbe{info: cdInfo}}
	_, err := e.All(context.Background(), jobs(dir, 20), 2, nil)
	if err == nil || !strings.Contains(err.Error(), "in1.flac: broken") {
		t.Errorf("error %v", err)
	}
	if n := started.Load(); n > 3 {
		t.Errorf("%d conversions started after the failure", n)
	}
}

func TestAllCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	e := Encoder{FFmpeg: "ffmpeg", Runner: &fakeRunner{}, Probe: fakeProbe{info: cdInfo}}
	if _, err := e.All(ctx, jobs(t.TempDir(), 3), 1, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("error %v", err)
	}
}

// realTools finds an ffmpeg to test against: $BRENNAN_TEST_FFMPEG (a folder),
// our own build in ffmpeg/out, or the one on PATH. With none, the test is
// skipped, unless $BRENNAN_REQUIRE_FFMPEG is set (CI sets it where it installs
// ffmpeg, so these tests can't quietly stop running).
func realTools(t *testing.T) (ff, fp string) {
	t.Helper()
	skip := t.Skip
	if os.Getenv("BRENNAN_REQUIRE_FFMPEG") != "" {
		skip = t.Fatal
	}
	exe := map[bool]string{true: ".exe"}[runtime.GOOS == "windows"]
	var dirs []string
	if d := os.Getenv("BRENNAN_TEST_FFMPEG"); d != "" {
		dirs = append(dirs, d)
	}
	if outs, _ := filepath.Glob(filepath.Join("..", "..", "ffmpeg", "out", "*", "bin")); len(outs) > 0 {
		dirs = append(dirs, outs...)
	}
	for _, d := range dirs {
		ff, fp = filepath.Join(d, "ffmpeg"+exe), filepath.Join(d, "ffprobe"+exe)
		if exec.Command(ff, "-version").Run() == nil && exec.Command(fp, "-version").Run() == nil {
			return ff, fp
		}
	}
	var err error
	if ff, err = exec.LookPath("ffmpeg"); err != nil {
		skip("no ffmpeg")
	}
	if fp, err = exec.LookPath("ffprobe"); err != nil {
		skip("no ffprobe")
	}
	return ff, fp
}

func makeTone(t *testing.T, ff, path string, args ...string) {
	t.Helper()
	all := append([]string{"-v", "error", "-y"}, args...)
	if b, err := exec.Command(ff, append(all, path)...).CombinedOutput(); err != nil {
		t.Fatalf("making %s: %v %s", path, err, b)
	}
}

// samples reads a plain WAV's 16-bit samples.
func samples(t *testing.T, path string) []int16 {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := make([]int16, (len(b)-44)/2)
	for i := range s {
		s[i] = int16(binary.LittleEndian.Uint16(b[44+2*i:])) //nolint:gosec // reinterpreting the bits
	}
	return s
}

func TestRealConversions(t *testing.T) {
	ff, fp := realTools(t)
	ctx := context.Background()
	dir := t.TempDir()
	pr := probe.Prober{FFprobe: fp}
	e := Encoder{FFmpeg: ff, Probe: pr}
	conv := func(t *testing.T, src string, tg Target) (string, probe.Info) {
		t.Helper()
		in, err := pr.Probe(ctx, src)
		if err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, filepath.Base(src)+tg.Ext())
		if _, err := e.Encode(ctx, src, in, out, tg); err != nil {
			t.Fatalf("%s → %s: %v", src, tg, err)
		}
		got, err := pr.Probe(ctx, out)
		if err != nil {
			t.Fatal(err)
		}
		return out, got
	}

	t.Run("CD quality comes out bit for bit", func(t *testing.T) {
		ref := filepath.Join(dir, "ref.wav")
		makeTone(t, ff, ref, "-f", "lavfi", "-i", "sine=f=440:d=2", "-ac", "2", "-c:a", "pcm_s16le",
			"-fflags", "+bitexact", "-flags:a", "+bitexact", "-map_metadata", "-1")
		flac := filepath.Join(dir, "cd.flac")
		makeTone(t, ff, flac, "-i", ref, "-c:a", "flac", "-metadata", "title=Hunter")
		out, _ := conv(t, flac, Target{Format: CDWAV})
		a, _ := os.ReadFile(ref)
		b, _ := os.ReadFile(out)
		if string(a) != string(b) {
			t.Errorf("not bit for bit: %d and %d bytes", len(a), len(b))
		}
	})

	t.Run("24-bit 96 kHz mono becomes CD stereo at its own level", func(t *testing.T) {
		src := filepath.Join(dir, "hires.flac")
		makeTone(t, ff, src, "-f", "lavfi", "-i", "sine=f=440:r=96000:d=2", "-c:a", "flac", "-sample_fmt", "s32")
		out, got := conv(t, src, Target{Format: CDWAV})
		if got.Codec != "pcm_s16le" || got.SampleRate != 44100 || got.Channels != 2 {
			t.Errorf("got %+v", got)
		}
		s := samples(t, out)
		var peakL, peakR int16
		for i := 0; i+1 < len(s); i += 2 {
			peakL, peakR = max(peakL, s[i]), max(peakR, s[i+1])
		}
		// lavfi's sine peaks at 1/8 of full scale: 4096.
		// Dither is per channel, so the two can differ by a step or so.
		if peakL < 4050 || peakL > 4140 || peakL-peakR > 2 || peakR-peakL > 2 {
			t.Errorf("peaks %d and %d, want about 4096 in each", peakL, peakR)
		}
	})

	t.Run("a CD WAV with a LIST chunk is rewritten bit for bit, with the plain header", func(t *testing.T) {
		ref := filepath.Join(dir, "plainref.wav")
		makeTone(t, ff, ref, "-f", "lavfi", "-i", "sine=f=440:d=2", "-ac", "2", "-c:a", "pcm_s16le",
			"-fflags", "+bitexact", "-flags:a", "+bitexact", "-map_metadata", "-1")
		tagged := filepath.Join(dir, "tagged.wav")
		makeTone(t, ff, tagged, "-i", ref, "-c:a", "copy", "-metadata", "title=Unravel", "-metadata", "artist=Bjork")
		if PlainWAV(tagged) {
			t.Fatal("ffmpeg wrote no LIST chunk, so this tests nothing")
		}
		out, _ := conv(t, tagged, Target{Format: CDWAV})
		a, _ := os.ReadFile(ref)
		b, _ := os.ReadFile(out)
		if string(a) != string(b) || !PlainWAV(out) {
			t.Errorf("not the plain bit-for-bit copy: %d and %d bytes", len(a), len(b))
		}
	})

	t.Run("two channels marked as other than left and right are taken as stereo, bit for bit", func(t *testing.T) {
		ref := filepath.Join(dir, "sidesref.wav")
		makeTone(t, ff, ref, "-f", "lavfi", "-i", "sine=f=440:d=1", "-ac", "2", "-c:a", "pcm_s16le",
			"-fflags", "+bitexact", "-flags:a", "+bitexact", "-map_metadata", "-1")
		plain, err := os.ReadFile(ref)
		if err != nil {
			t.Fatal(err)
		}
		// The same audio in a WAVE_FORMAT_EXTENSIBLE header marked side-left and
		// side-right (0x600).
		fmtExt := make([]byte, 40)
		binary.LittleEndian.PutUint16(fmtExt[0:], 0xFFFE)
		copy(fmtExt[2:16], plain[22:36]) // channels, rate, byte rate, block align, bits
		binary.LittleEndian.PutUint16(fmtExt[16:], 22)
		binary.LittleEndian.PutUint16(fmtExt[18:], 16)
		binary.LittleEndian.PutUint32(fmtExt[20:], 0x600)
		copy(fmtExt[24:], []byte{1, 0, 0, 0, 0, 0, 0x10, 0, 0x80, 0, 0, 0xAA, 0, 0x38, 0x9B, 0x71}) // PCM GUID
		audio := plain[44:]
		var b []byte
		b = append(b, "RIFF\x00\x00\x00\x00WAVEfmt "...)
		b = binary.LittleEndian.AppendUint32(b, 40)
		b = append(b, fmtExt...)
		b = append(b, "data"...)
		b = binary.LittleEndian.AppendUint32(b, uint32(len(audio))) //nolint:gosec // small
		b = append(b, audio...)
		binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8)) //nolint:gosec // small
		sides := filepath.Join(dir, "sides.wav")
		if err := os.WriteFile(sides, b, 0o644); err != nil {
			t.Fatal(err)
		}
		out, _ := conv(t, sides, Target{Format: CDWAV})
		if got, _ := os.ReadFile(out); string(got) != string(plain) {
			t.Errorf("not the plain bit-for-bit copy: %d and %d bytes", len(got), len(plain))
		}
	})

	t.Run("5.1 is mixed down to stereo", func(t *testing.T) {
		src := filepath.Join(dir, "six.flac")
		makeTone(t, ff, src, "-f", "lavfi", "-i", "sine=d=1", "-af", "aformat=channel_layouts=5.1", "-c:a", "flac")
		if _, got := conv(t, src, Target{Format: CDWAV}); got.Channels != 2 {
			t.Errorf("channels %d", got.Channels)
		}
	})

	t.Run("MP3 keeps tags and cover art", func(t *testing.T) {
		src := filepath.Join("..", "..", "ffmpeg", "testdata", "alac-jpeg-art.m4a")
		tagged := filepath.Join(dir, "tagged.m4a")
		makeTone(t, ff, tagged, "-i", src, "-map", "0", "-c", "copy", "-disposition:v:0", "attached_pic",
			"-metadata", "title=Jóga", "-metadata", "artist=Björk")
		_, got := conv(t, tagged, Target{Format: MP3, Bitrate: 192})
		if got.Codec != "mp3" || got.SampleRate != 44100 || got.Channels != 2 || !got.HasCover ||
			got.Tags.Title != "Jóga" || got.Tags.Artist != "Björk" {
			t.Errorf("got %+v", got)
		}
		if got.BitRate < 180000 || got.BitRate > 200000 {
			t.Errorf("bit rate %d, want 192k", got.BitRate)
		}
	})

	t.Run("lossy formats convert", func(t *testing.T) {
		for _, f := range []string{"aac-png-art.m4a", "opus.ogg", "vorbis.ogg", "wma.wma", "wavpack.wv", "f64.caf", "s16.aiff"} {
			src := filepath.Join("..", "..", "ffmpeg", "testdata", f)
			if _, got := conv(t, src, Target{Format: MP3}); got.Codec != "mp3" {
				t.Errorf("%s: %+v", f, got)
			}
		}
	})

	t.Run("raw AAC, whose length ffprobe can only guess", func(t *testing.T) {
		// Noise that gets louder and quieter: the bit rate varies, so a length
		// guessed from it is out by seconds.
		// Our build can't write ADTS (it writes only what we ship), so this file
		// needs a full ffmpeg.
		src := filepath.Join(dir, "raw.aac")
		full, err := exec.LookPath("ffmpeg")
		if err != nil || exec.Command(full, "-v", "error", "-y", "-f", "lavfi", "-i", "sine=f=440:d=120",
			"-af", "volume='mod(floor(t/10),2)':eval=frame", "-c:a", "aac", "-b:a", "128k", "-f", "adts", src).Run() != nil {
			t.Skip("no ffmpeg that writes ADTS")
		}
		in, err := pr.Probe(ctx, src)
		if err != nil {
			t.Fatal(err)
		}
		if _, got := conv(t, src, Target{Format: MP3}); got.Duration > 121*time.Second {
			t.Errorf("converted to %s (ffprobe guessed the source at %s)", got.Duration, in.Duration)
		}
	})

	t.Run("Ogg tags, which are on the stream, reach the MP3", func(t *testing.T) {
		src := filepath.Join(dir, "tagged.opus.ogg")
		full, err := exec.LookPath("ffmpeg")
		if err != nil || exec.Command(full, "-v", "error", "-y", "-f", "lavfi", "-i", "sine=d=1", "-c:a", "libopus",
			"-metadata", "title=Hoppípolla", "-metadata", "artist=Sigur Rós", src).Run() != nil {
			t.Skip("no ffmpeg that writes Opus")
		}
		if _, got := conv(t, src, Target{Format: MP3}); got.Tags.Title != "Hoppípolla" || got.Tags.Artist != "Sigur Rós" {
			t.Errorf("tags %+v", got.Tags)
		}
	})

	t.Run("the ffmpeg can convert", func(t *testing.T) {
		if err := e.Check(ctx, []Target{{Format: MP3}, {Format: CDWAV}}); err != nil {
			t.Error(err)
		}
	})

	t.Run("a name like an option or protocol", func(t *testing.T) {
		src := filepath.Join(dir, "-y concat:x.flac")
		makeTone(t, ff, "file:"+src, "-f", "lavfi", "-i", "sine=d=1", "-c:a", "flac")
		if _, got := conv(t, src, Target{Format: MP3}); got.Codec != "mp3" {
			t.Errorf("got %+v", got)
		}
	})

	t.Run("cancel leaves nothing", func(t *testing.T) {
		src := filepath.Join(dir, "long.flac")
		makeTone(t, ff, src, "-f", "lavfi", "-i", "sine=d=600", "-c:a", "flac")
		in, err := pr.Probe(ctx, src)
		if err != nil {
			t.Fatal(err)
		}
		cctx, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
		defer cancel()
		out := filepath.Join(dir, "long.wav")
		if _, err := e.Encode(cctx, src, in, out, Target{Format: CDWAV}); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("error %v", err)
		}
		if _, err := os.Stat(out); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("partial output left: %v", err)
		}
	})
}
