package probe

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/moon127/brennan-toolkit/internal/ffmpeg"
)

type fakeRunner struct {
	out  string
	err  error
	args []string
}

func (f *fakeRunner) Run(_ context.Context, c ffmpeg.Cmd) error {
	f.args = c.Args
	if c.Stdout != nil {
		_, _ = c.Stdout.Write([]byte(f.out))
	}
	return f.err
}

const alacJSON = `{"streams":[
 {"codec_type":"audio","codec_name":"alac","codec_tag_string":"alac","sample_rate":"44100","channels":2,
  "bits_per_sample":0,"bits_per_raw_sample":"24","bit_rate":"1411200","duration":"183.5",
  "tags":{"handler_name":"SoundHandler"}},
 {"codec_type":"video","codec_name":"mjpeg","disposition":{"attached_pic":1}}],
 "format":{"format_name":"mov,mp4,m4a","duration":"183.500000","bit_rate":"1500000",
  "tags":{"title":"White Flag","ARTIST":"Dido","album_artist":"Dido","album":"Life For Rent",
   "track":"1/11","disc":"1/2","date":"2003-09-29","genre":"Pop","compilation":"0"}}}`

func TestParseALAC(t *testing.T) {
	r := &fakeRunner{out: alacJSON}
	info, err := Prober{FFprobe: "ffprobe", Runner: r}.Probe(context.Background(), "-x/a.m4a")
	if err != nil {
		t.Fatal(err)
	}
	want := Info{Format: "mov,mp4,m4a", Codec: "alac", AudioStreams: 1, Duration: 183500 * time.Millisecond, BitRate: 1411200, StreamBitRate: true,
		SampleRate: 44100, Channels: 2, BitsPerSample: 24, HasCover: true,
		Tags: Tags{Title: "White Flag", Artist: "Dido", AlbumArtist: "Dido", Album: "Life For Rent", Genre: "Pop",
			Year: 2003, Track: 1, TrackTotal: 11, Disc: 1, DiscTotal: 2}}
	raw := info.Raw
	info.Raw = nil
	if !reflect.DeepEqual(info, want) {
		t.Errorf("got  %+v\nwant %+v", info, want)
	}
	// Every tag, keys in lower case, the file's before the stream's.
	wantRaw := map[string]string{"title": "White Flag", "artist": "Dido", "album_artist": "Dido", "album": "Life For Rent",
		"track": "1/11", "disc": "1/2", "date": "2003-09-29", "genre": "Pop", "compilation": "0", "handler_name": "SoundHandler"}
	if !maps.Equal(raw, wantRaw) {
		t.Errorf("Raw = %v, want %v", raw, wantRaw)
	}
	if !info.Lossless() {
		t.Error("ALAC is lossless")
	}
	// The path goes in as file:..., so it can't be read as an option or protocol.
	if last := r.args[len(r.args)-1]; last != "file:-x/a.m4a" {
		t.Errorf("path argument %q", last)
	}
	// Raw tag bytes, so Latin-1 tags aren't turned into U+FFFD by ffprobe.
	if !strings.Contains(strings.Join(r.args, " "), "json=string_validation=ignore") {
		t.Errorf("args %q", r.args)
	}
}

// DRM-protected iTunes files show Apple's codec tag.
func TestParseProtected(t *testing.T) {
	for _, tag := range []string{"drms", "drma", "enca", "DRMS"} {
		info, err := parse([]byte(`{"streams":[{"codec_type":"audio","codec_name":"aac","codec_tag_string":"` + tag + `"}],"format":{}}`))
		if err != nil || !info.Protected {
			t.Errorf("%s: info %+v, %v: want Protected", tag, info, err)
		}
	}
	// A protected second audio stream counts too.
	info, err := parse([]byte(`{"streams":[{"codec_type":"audio","codec_name":"aac","codec_tag_string":"mp4a"},
	 {"codec_type":"audio","codec_name":"aac","codec_tag_string":"drms"}],"format":{}}`))
	if err != nil || !info.Protected {
		t.Errorf("second stream: %+v, %v", info, err)
	}
	if info, _ := parse([]byte(`{"streams":[{"codec_type":"audio","codec_tag_string":"mp4a"}],"format":{}}`)); info.Protected {
		t.Error("mp4a isn't protected")
	}
}

// When several keys could hold a tag, the first in the list wins, every time.
func TestTagPriority(t *testing.T) {
	for range 100 {
		tg := readTags(map[string]string{"ORIGINALDATE": "1971", "DATE": "2011", "year": "1999",
			"albumartist": "B", "ALBUM_ARTIST": "A", "tracknumber": "9", "track": "3"})
		if tg.Year != 2011 || tg.AlbumArtist != "A" || tg.Track != 3 {
			t.Fatalf("tags %+v", tg)
		}
	}
}

// An ID3v2.2 tag's disc number reaches ffprobe as "TPA".
func TestID3v22Disc(t *testing.T) {
	if tg := readTags(map[string]string{"TPA": "2/3"}); tg.Disc != 2 || tg.DiscTotal != 3 {
		t.Errorf("tags %+v", tg)
	}
}

// ffprobe that can't even start says so, so a scan doesn't blame the files.
func TestProbeCantRun(t *testing.T) {
	p := Prober{FFprobe: filepath.Join(t.TempDir(), "no-ffprobe")}
	_, err := p.Probe(context.Background(), "x.m4a")
	if !errors.Is(err, ErrCantRun) {
		t.Fatalf("err = %v, want ErrCantRun", err)
	}
	// Other failures to run are about one file, not ffprobe.
	if cantStart(errors.New("too many open files")) || !cantStart(&exec.Error{Name: "ffprobe", Err: exec.ErrNotFound}) || !cantStart(fs.ErrPermission) {
		t.Error("cantStart misclassifies")
	}
	// A cancelled run isn't "can't run".
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.Probe(ctx, "x.m4a"); errors.Is(err, ErrCantRun) {
		t.Errorf("cancelled: %v", err)
	}
}

// Ogg keeps tags on the stream; the file's own tags win where both have one.
func TestParseStreamTagsAndFallbacks(t *testing.T) {
	info, err := parse([]byte(`{"streams":[{"codec_type":"audio","codec_name":"vorbis","bit_rate":"",
	 "duration":"2.5","tags":{"TITLE":"Stream title","ARTIST":"Stream artist","TRACKNUMBER":"4",
	 "TRACKTOTAL":"9","DISCNUMBER":"2","DISCTOTAL":"3","ALBUMARTIST":"AA","itunescompilation":"1"}}],
	 "format":{"format_name":"ogg","bit_rate":"128000","tags":{"title":"Format title"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	tg := info.Tags
	if tg.Title != "Format title" || tg.Artist != "Stream artist" || tg.AlbumArtist != "AA" ||
		tg.Track != 4 || tg.TrackTotal != 9 || tg.Disc != 2 || tg.DiscTotal != 3 || !tg.Compilation {
		t.Errorf("tags %+v", tg)
	}
	if info.BitRate != 128000 || info.StreamBitRate || info.Duration != 2500*time.Millisecond {
		t.Errorf("bit rate %d, duration %v: want the file's rate and the stream's length", info.BitRate, info.Duration)
	}
	if info.Lossless() {
		t.Error("Vorbis isn't lossless")
	}
}

// Raw Latin-1 bytes from an ID3v1 tag survive as the right characters.
func TestParseLatin1Tag(t *testing.T) {
	raw := []byte("{\"streams\":[{\"codec_type\":\"audio\",\"codec_name\":\"mp3\"}],\"format\":{\"tags\":{\"artist\":\"Bj\xf6rk\",\"title\":\"Caf\xe9\"}}}")
	info, err := parse(raw)
	if err != nil || info.Tags.Artist != "Björk" || info.Tags.Title != "Café" {
		t.Fatalf("tags %+v, %v", info.Tags, err)
	}
}

func TestParseErrors(t *testing.T) {
	if _, err := parse([]byte(`{"streams":[{"codec_type":"video"}],"format":{}}`)); !errors.Is(err, ErrNoAudio) {
		t.Errorf("no audio: %v", err)
	}
	if _, err := parse([]byte(`not json`)); err == nil {
		t.Error("bad JSON should be an error")
	}
	if _, err := (Prober{FFprobe: "ffprobe", Runner: &fakeRunner{err: errors.New("boom")}}).Probe(context.Background(), "x"); err == nil {
		t.Error("a failed run should be an error")
	}
}

func TestNumbers(t *testing.T) {
	for in, want := range map[string][2]int{"3": {3, 0}, "3/12": {3, 12}, "03 of 12": {3, 12}, "": {0, 0}, "x/y": {0, 0}, "-1": {0, 0}} {
		if n, total := numberOf(in); n != want[0] || total != want[1] {
			t.Errorf("numberOf(%q) = %d, %d", in, n, total)
		}
	}
	for in, want := range map[string]int{"2003": 2003, "2003-05-12": 2003, "2003-05-12T00:00:00Z": 2003, "03": 0, "abcd": 0, "0099": 0} {
		if got := year(in); got != want {
			t.Errorf("year(%q) = %d", in, got)
		}
	}
	for in, want := range map[string]time.Duration{"1.5": 1500 * time.Millisecond, "": 0, "N/A": 0, "-3": 0, "1e12": 0, "nan": 0, "NaN": 0} {
		if got := seconds(in); got != want {
			t.Errorf("seconds(%q) = %v", in, got)
		}
	}
	for _, c := range []string{"pcm_s16le", "flac", "wavpack", "ape", "wmalossless", "tta"} {
		if !(Info{Codec: c}).Lossless() {
			t.Errorf("%s should be lossless", c)
		}
	}
}

// With a real ffprobe on this machine (CI may have none), read real files.
func TestProbeRealFiles(t *testing.T) {
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("no ffprobe on PATH")
	}
	p := Prober{FFprobe: ffprobe}
	ctx := context.Background()

	m4a, err := p.Probe(ctx, filepath.Join("testdata", "tagged.m4a"))
	if err != nil {
		t.Fatal(err)
	}
	if m4a.Codec != "aac" || m4a.Tags.Title != "White Flag" || m4a.Tags.Track != 1 || m4a.Tags.TrackTotal != 11 ||
		m4a.Tags.Year != 2003 || m4a.Duration < 250*time.Millisecond || m4a.HasCover {
		t.Errorf("tagged.m4a: %+v", m4a)
	}

	mp3, err := p.Probe(ctx, filepath.Join("testdata", "compilation.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	if mp3.Codec != "mp3" || mp3.Tags.Title != "Ça Plane Pour Moi" || !mp3.Tags.Compilation || !mp3.HasCover || mp3.Tags.Year != 1977 {
		t.Errorf("compilation.mp3: %+v", mp3)
	}

	// A Latin-1 tag (bytes that aren't UTF-8) reads correctly through real ffprobe.
	latin, err := p.Probe(ctx, filepath.Join("testdata", "latin1.flac"))
	if err != nil {
		t.Fatal(err)
	}
	if latin.Tags.Artist != "Björk" || latin.Tags.Title != "Café" || latin.Tags.Year != 2011 {
		t.Errorf("latin1.flac tags %+v", latin.Tags)
	}

	// The cover image has no audio.
	if _, err := p.Probe(ctx, filepath.Join("..", "..", "ffmpeg", "testdata", "cover.jpg")); !errors.Is(err, ErrNoAudio) {
		t.Errorf("cover.jpg: %v, want ErrNoAudio", err)
	}
	// A file that isn't audio at all fails with ffprobe's own explanation.
	_, err = p.Probe(ctx, "probe.go")
	if err == nil || !strings.Contains(err.Error(), "ffprobe") {
		t.Errorf("probe.go: %v", err)
	}
}

// The cover is the attached picture, which needn't be the first video stream
// (an .mp4 can hold a video track as well).
func TestParseCoverAfterAVideo(t *testing.T) {
	js := `{"streams":[{"codec_type":"audio","codec_name":"aac","channels":2},
 {"codec_type":"video","codec_name":"h264","disposition":{"attached_pic":0}},
 {"codec_type":"video","codec_name":"png","disposition":{"attached_pic":1}},
 {"codec_type":"video","codec_name":"mjpeg","disposition":{"attached_pic":1}}],"format":{"format_name":"mov"}}`
	info, err := Prober{FFprobe: "ffprobe", Runner: &fakeRunner{out: js}}.Probe(context.Background(), "a.mp4")
	if err != nil || !info.HasCover || info.CoverStream != 1 || !info.HasVideo || info.AudioStreams != 1 {
		t.Errorf("%+v %v", info, err)
	}
	// A track with only a cover isn't a video; a second audio stream is counted.
	js = `{"streams":[{"codec_type":"audio","codec_name":"alac","channels":2},{"codec_type":"audio","codec_name":"aac"},
 {"codec_type":"video","codec_name":"png","disposition":{"attached_pic":1}}],"format":{"format_name":"mov"}}`
	info, err = Prober{FFprobe: "ffprobe", Runner: &fakeRunner{out: js}}.Probe(context.Background(), "b.m4a")
	if err != nil || !info.HasCover || info.HasVideo || info.AudioStreams != 2 || info.Codec != "alac" {
		t.Errorf("%+v %v", info, err)
	}
}

func TestRawTags(t *testing.T) {
	// The file's tags win over the stream's; empty values are left out; keys
	// that differ only in case are settled the same way every time.
	got := rawTags(map[string]string{"TITLE": "A", "title": "B", "Empty": " "}, map[string]string{"title": "C", "Lang": "eng"})
	if want := map[string]string{"title": "A", "lang": "eng"}; !maps.Equal(got, want) {
		t.Errorf("rawTags = %v, want %v", got, want)
	}
}

// A record's side position: VinylFlow's VINYLPOSITION (ID3's TXXX reaches
// ffprobe by its name), or a track tag holding one; a number isn't one.
func TestPosition(t *testing.T) {
	for _, c := range []struct {
		tags  map[string]string
		pos   string
		track int
	}{
		{map[string]string{"VINYLPOSITION": "B2", "track": "5/7"}, "B2", 5},
		{map[string]string{"track": "A1"}, "A1", 0},
		{map[string]string{"TRACKNUMBER": "C3/9"}, "C3", 0},
		{map[string]string{"track": "3"}, "", 3},
		{map[string]string{"track": "x"}, "", 0},
	} {
		if tg := readTags(c.tags); tg.Position != c.pos || tg.Track != c.track {
			t.Errorf("%v: %+v", c.tags, tg)
		}
	}
}
