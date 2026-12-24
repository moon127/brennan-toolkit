package tagwrite

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/probe"
)

// decoder hashes files' decoded sound with a real ffmpeg.
func decoder(ff string) func(context.Context, string) ([]byte, error) {
	return func(ctx context.Context, path string) ([]byte, error) { return encode.AudioHash(ctx, nil, ff, path) }
}

// realTools finds an ffmpeg to make fixtures with and an ffprobe to read
// them, as encode's tests do: $BRENNAN_TEST_FFMPEG, our own build in
// ffmpeg/out, or the one on PATH.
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
	outs, _ := filepath.Glob(filepath.Join("..", "..", "ffmpeg", "out", "*", "bin"))
	for _, d := range append(dirs, outs...) {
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

func run(t *testing.T, ff string, args ...string) {
	t.Helper()
	if b, err := exec.Command(ff, append([]string{"-nostdin", "-v", "error", "-y"}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg %q: %v %s", args, err, b)
	}
}

// tinyJPEG is an 8x8 JPEG; tinyPNG a 1x1 PNG.
var (
	tinyJPEG, _ = base64.StdEncoding.DecodeString("/9j/4AAQSkZJRgABAgAAAQABAAD//gAQTGF2YzYyLjExLjEwMAD/2wBDAAgQEBMQExYWFhYWFhoYGhsbGxoaGhobGxsdHR0iIiIdHR0bGx0dICAiIiUmJSMjIiMmJigoKDAwLi44ODpFRVP/xABLAAEBAAAAAAAAAAAAAAAAAAAACAEBAAAAAAAAAAAAAAAAAAAAABABAAAAAAAAAAAAAAAAAAAAABEBAAAAAAAAAAAAAAAAAAAAAP/AABEIAAgACAMBIgACEQADEQD/2gAMAwEAAhEDEQA/AJ/AAAAAAAAAAAAAAAAAAAAAAAH/2Q==")
	tinyPNG     = []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 0x0d, 'I', 'H', 'D', 'R', 0, 0, 0, 1, 0, 0, 0, 1, 8, 2, 0, 0, 0,
		0x90, 0x77, 0x53, 0xde, 0, 0, 0, 0x0c, 'I', 'D', 'A', 'T', 0x08, 0xd7, 0x63, 0xf8, 0xcf, 0xc0, 0, 0, 0x03, 0x01, 0x01, 0,
		0x18, 0xdd, 0x8d, 0xb0, 0, 0, 0, 0, 'I', 'E', 'N', 'D', 0xae, 0x42, 0x60, 0x82}
)

func write(t *testing.T, path string, b []byte) {
	t.Helper()
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// sound is the file's bytes after its tags.
func sound(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if isFLAC(path) {
		_, n, err = parseFLAC(b)
	} else {
		_, n, err = parseID3(b)
	}
	if err != nil {
		t.Fatal(err)
	}
	return b[n:]
}

// flacItems is a FLAC file's metadata, sorted, so two can be compared as sets.
func flacItems(t *testing.T, path string) []string {
	t.Helper()
	b, _ := os.ReadFile(path)
	ft, _, err := parseFLAC(b)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, bl := range ft.blocks {
		if bl.typ != flacVorbisComment {
			out = append(out, string(rune('0'+bl.typ))+":"+string(bl.body))
		}
	}
	for _, c := range ft.comments {
		out = append(out, "c:"+string(c))
	}
	sort.Strings(out)
	return out
}

// makeFLAC makes a FLAC with a seek table, and sets its comments and
// pictures as given (repeats allowed), as another tagger would.
func makeFLAC(t *testing.T, ff, path string, comments []string, pics ...[]byte) {
	t.Helper()
	run(t, ff, "-f", "lavfi", "-i", "sine=f=440:r=44100:d=3", "-c:a", "flac", "-sample_fmt", "s16", path)
	b, _ := os.ReadFile(path)
	ft, n, err := parseFLAC(b)
	if err != nil {
		t.Fatal(err)
	}
	// A seek table, as most encoders write: one point, at the start.
	seek := flacBlock{typ: 3, body: []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x10, 0}}
	ft.blocks = slices.Insert(ft.blocks, 1, seek)
	ft.comments = nil
	for _, c := range comments {
		ft.comments = append(ft.comments, []byte(c))
	}
	for _, p := range pics {
		ft.blocks = append(ft.blocks, flacBlock{typ: flacPicture, body: p})
	}
	head, err := ft.bytes()
	if err != nil {
		t.Fatal(err)
	}
	write(t, path, append(head, b[n:]...))
}

// flacPic is a FLAC picture block's body of a type, with a description.
func flacPic(typ uint32, desc string) []byte {
	body := (&flacTags{}).addPicture(picture{mime: "image/png", data: tinyPNG, width: 1, height: 1})
	body[3] = byte(typ)
	at := 8 + int(body[7]) // after the MIME type's length and text
	out := append([]byte{}, body[:at]...)
	out = append(out, 0, 0, 0, byte(len(desc)))
	out = append(out, desc...)
	return append(out, body[at+4:]...)
}

func TestRealFLAC(t *testing.T) {
	ff, fp := realTools(t)
	ctx := context.Background()
	dir := t.TempDir()
	src := filepath.Join(dir, "01 Help.flac")
	front, back := flacPic(3, "Front"), flacPic(4, "Back")
	makeFLAC(t, ff, src, []string{"TITLE=Help", "ARTIST=Lennon", "ARTIST=McCartney", "ALBUM=Help!", "COMPILATION=1",
		"TRACKNUMBER=1/14", "DATE=1965-08-06", "REPLAYGAIN_TRACK_GAIN=-3.1 dB", "ALBUM ARTIST=Various", "LYRICS=Help me"}, front, back)
	before := flacItems(t, src)
	audio := sound(t, src)
	orig, _ := os.ReadFile(src)
	pr := probe.Prober{FFprobe: fp}
	in, err := pr.Probe(ctx, src)
	if err != nil {
		t.Fatal(err)
	}
	w := Writer{Probe: pr, Decode: decoder(ff)}

	t.Run("repeated values can't be set", func(t *testing.T) {
		if _, _, err := w.Write(ctx, src, in, Edit{Changes: []Change{{Artist, "The Beatles"}}}, nil); !errors.Is(err, ErrUnsupported) ||
			!strings.Contains(err.Error(), "Lennon; McCartney") {
			t.Errorf("err %v", err)
		}
	})

	jpg := filepath.Join(dir, "new.jpg")
	write(t, jpg, tinyJPEG)
	u, got, err := w.Write(ctx, src, in, Edit{Cover: jpg, Changes: []Change{
		{AlbumArtist, "The Beatles"}, {Compilation, ""}, {Year, "1965"}, {Track, "2"}, {Title, "Help!"},
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := in.Tags
	want.Title, want.AlbumArtist, want.Compilation, want.Year, want.Track = "Help!", "The Beatles", false, 1965, 2
	if got.Tags != want {
		t.Errorf("tags %+v, want %+v", got.Tags, want)
	}
	if !bytes.Equal(sound(t, src), audio) {
		t.Error("the sound changed")
	}
	after := flacItems(t, src)
	for _, keep := range []string{"c:ARTIST=Lennon", "c:ARTIST=McCartney", "c:LYRICS=Help me", "c:TRACKNUMBER=2/14", "c:REPLAYGAIN_TRACK_GAIN=-3.1 dB"} {
		if !slices.Contains(after, keep) {
			t.Errorf("lost %q: %v", keep, after)
		}
	}
	if !slices.ContainsFunc(after, func(s string) bool { return strings.HasPrefix(s, "3:") }) {
		t.Error("the seek table was lost")
	}
	if !slices.Contains(after, "6:"+string(back)) || slices.Contains(after, "6:"+string(front)) {
		t.Error("the back cover should stay and the front be replaced")
	}
	if _, err := os.Stat(Partial(src)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("partial left: %v", err)
	}

	// Undo: the file exactly as it was.
	if err := w.Revert(ctx, src, u, dir); err != nil {
		t.Fatal(err)
	}
	if got := flacItems(t, src); !slices.Equal(got, before) {
		t.Errorf("after undo\n got %q\nwant %q", got, before)
	}
	if b, _ := os.ReadFile(src); !bytes.Equal(b, orig) {
		t.Error("undo didn't put the file back byte for byte")
	}

	t.Run("cover changed since", func(t *testing.T) {
		in, _ := pr.Probe(ctx, src)
		u, _, err := w.Write(ctx, src, in, Edit{RemoveCover: true}, nil)
		if err != nil {
			t.Fatal(err)
		}
		other := filepath.Join(dir, "other.png")
		write(t, other, tinyPNG)
		in, _ = pr.Probe(ctx, src)
		if _, _, err := w.Write(ctx, src, in, Edit{Cover: other}, nil); err != nil {
			t.Fatal(err)
		}
		if err := w.Revert(ctx, src, u, dir); !errors.Is(err, ErrChangedSince) {
			t.Errorf("err %v", err)
		}
	})
}

// mp3 makes MP3 sound with no tags, then puts tag in front of it.
func mp3(t *testing.T, ff, path string, tag []byte) {
	t.Helper()
	raw := path + ".raw.mp3"
	run(t, ff, "-f", "lavfi", "-i", "sine=d=2", "-c:a", "libmp3lame", "-b:a", "128k", "-id3v2_version", "0", "-write_id3v1", "0", raw)
	b, err := os.ReadFile(raw)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(raw)
	write(t, path, append(tag, b...))
}

// id3 builds an ID3v2 tag of version ver holding frames, then pad bytes of
// padding.
func id3(ver byte, pad int, frames ...[]byte) []byte {
	t := &id3Tags{ver: ver, frames: frames}
	size := pad
	for _, f := range frames {
		size += len(f)
	}
	t.size = 10 + size
	b, _ := t.bytes()
	return b
}

func textFrame(ver byte, id, value string) []byte {
	t := &id3Tags{ver: ver}
	return t.frame(id, t.text(value))
}

func rawFrame(ver byte, id string, body []byte) []byte { return (&id3Tags{ver: ver}).frame(id, body) }

// frameSet is the file's ID3 frames, sorted.
func frameSet(t *testing.T, path string) []string {
	t.Helper()
	b, _ := os.ReadFile(path)
	tags, _, err := parseID3(b)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range tags.frames {
		out = append(out, string(f))
	}
	sort.Strings(out)
	return out
}

func TestRealMP3(t *testing.T) {
	ff, fp := realTools(t)
	ctx := context.Background()
	pr := probe.Prober{FFprobe: fp}
	w := Writer{Probe: pr, Decode: decoder(ff)}
	bigArt := append(append([]byte{}, tinyJPEG...), make([]byte, 120<<10)...)
	for _, ver := range []byte{2, 3, 4} {
		t.Run("ID3v2."+string(rune('0'+ver)), func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(dir, "a.mp3")
			// id is a frame ID in this version (2.2's are 3 letters).
			id := func(v23, v22 string) string {
				if ver == 2 {
					return v22
				}
				return v23
			}
			pic := func(mime, format string, typ byte, desc string, data []byte) []byte {
				head := "\x00" + mime + "\x00"
				if ver == 2 {
					head = "\x00" + format
				}
				return rawFrame(ver, "APIC", append([]byte(head+string(typ)+desc+"\x00"), data...))
			}
			apic := pic("image/jpeg", "JPG", 3, "", bigArt)
			backPic := pic("image/png", "PNG", 4, "back", tinyPNG)
			mp3(t, ff, src, id3(ver, 500,
				textFrame(ver, "TIT2", "Old"), textFrame(ver, "TPE1", "Beatles"), textFrame(ver, "TCMP", "1"),
				textFrame(ver, id("TSOP", "TSP"), "Beatles, The"), textFrame(ver, "TRCK", "3/12"), textFrame(ver, "TPOS", "1/2"),
				rawFrame(ver, id("POPM", "POP"), []byte("me@example\x00\xff\x00\x00\x00\x05")),
				rawFrame(ver, id("UFID", "UFI"), []byte("http://musicbrainz.org\x00abc")),
				rawFrame(ver, id("PRIV", "CRM"), []byte("x\x00y")), apic, backPic,
				textFrame(ver, id("TXXX", "TXX"), "TCMP\x001"), textFrame(ver, id("TXXX", "TXX"), "iTunNORM\x00 0000")))
			before := frameSet(t, src)
			audio := sound(t, src)
			orig, _ := os.ReadFile(src)
			in, err := pr.Probe(ctx, src)
			if err != nil {
				t.Fatal(err)
			}
			if !in.Tags.Compilation {
				t.Fatal("the fixture's TCMP wasn't read")
			}
			if in.Tags.Disc != 1 || in.Tags.DiscTotal != 2 {
				t.Errorf("the fixture's disc reads as %d/%d", in.Tags.Disc, in.Tags.DiscTotal)
			}
			u, got, err := w.Write(ctx, src, in, Edit{Changes: []Change{{Title, "Ünïcode 汉字"}, {Artist, "The Beatles"}, {Track, "4"}, {Disc, "2"}, {Year, "1965"}}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got.Tags.Title != "Ünïcode 汉字" || got.Tags.Artist != "The Beatles" || got.Tags.Track != 4 || got.Tags.TrackTotal != 12 ||
				got.Tags.Disc != 2 || got.Tags.DiscTotal != 2 || got.Tags.Year != 1965 || !got.Tags.Compilation {
				t.Errorf("tags %+v", got.Tags)
			}
			after := frameSet(t, src)
			for _, keep := range [][]byte{textFrame(ver, "TCMP", "1"), textFrame(ver, id("TSOP", "TSP"), "Beatles, The"), apic, backPic} {
				if !slices.Contains(after, string(keep)) {
					t.Errorf("lost frame %.4s", keep)
				}
			}
			for _, f := range []string{id("POPM", "POP"), id("UFID", "UFI"), id("PRIV", "CRM")} {
				if !slices.ContainsFunc(after, func(s string) bool { return strings.HasPrefix(s, f) }) {
					t.Errorf("lost %s", f)
				}
			}
			if !bytes.Equal(sound(t, src), audio) {
				t.Error("the sound changed")
			}
			// A compilation is cleared from TCMP.
			in, _ = pr.Probe(ctx, src)
			u2, _, err := w.Write(ctx, src, in, Edit{Changes: []Change{{Compilation, ""}}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if slices.ContainsFunc(frameSet(t, src), func(s string) bool {
				return strings.HasPrefix(s, id("TCMP", "TCP")) || strings.Contains(s, "TCMP\x00")
			}) {
				t.Error("TCMP still there")
			}
			if !slices.ContainsFunc(frameSet(t, src), func(s string) bool { return strings.Contains(s, "iTunNORM") }) {
				t.Error("other TXXX frames went too")
			}
			if err := w.Revert(ctx, src, u2, dir); err != nil {
				t.Fatal(err)
			}
			if err := w.Revert(ctx, src, u, dir); err != nil {
				t.Fatal(err)
			}
			if got := frameSet(t, src); !slices.Equal(got, before) {
				t.Errorf("frames after undo differ")
			}
			if b, _ := os.ReadFile(src); !bytes.Equal(b, orig) {
				t.Error("undo didn't put the file back byte for byte")
			}
		})
	}

	t.Run("no tag at all", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "a.mp3")
		mp3(t, ff, src, nil)
		audio := sound(t, src)
		orig, _ := os.ReadFile(src)
		in, _ := pr.Probe(ctx, src)
		jpg := filepath.Join(dir, "c.jpg")
		write(t, jpg, tinyJPEG)
		u, got, err := w.Write(ctx, src, in, Edit{Cover: jpg, Changes: []Change{{Title, "New"}, {Compilation, "1"}}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got.Tags.Title != "New" || !got.Tags.Compilation || !got.HasCover || !bytes.Equal(sound(t, src), audio) {
			t.Errorf("%+v", got)
		}
		if err := w.Revert(ctx, src, u, dir); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(src); !bytes.Equal(b, orig) {
			t.Error("undo didn't put the file back byte for byte")
		}
	})

	t.Run("refused", func(t *testing.T) {
		dir := t.TempDir()
		compressed := textFrame(3, "TIT2", "x")
		compressed[9] = 0x80
		for name, c := range map[string]struct {
			tag    []byte
			change Change
			want   string
		}{
			"multi-value": {id3(4, 10, textFrame(4, "TPE1", "Alice\x00Bob")), Change{Artist, "C"}, "2 different artist tags"},
			"v2.2 packed": {[]byte("ID3\x02\x00\x40\x00\x00\x00\x00"), Change{Title, "C"}, "compressed"},
			"v2.5":        {[]byte("ID3\x05\x00\x00\x00\x00\x00\x00"), Change{Title, "C"}, "ID3 version 2.5"},
			"unsync":      {[]byte("ID3\x03\x00\x80\x00\x00\x00\x00"), Change{Title, "C"}, "unsynchronised"},
			"compressed":  {id3(3, 10, compressed), Change{Title, "C"}, "compressed"},
			"not MPEG":    {id3(3, 10), Change{Title, "C"}, "doesn't start where its tags end"},
			"no tag":      {nil, Change{Title, "C"}, "doesn't start with MP3 sound"},
		} {
			src := filepath.Join(dir, name+".mp3")
			mp3(t, ff, src, c.tag)
			if name == "not MPEG" || name == "no tag" {
				b, _ := os.ReadFile(src)
				write(t, src, append(b[:len(c.tag)], "ftypM4A junk"...))
			}
			in := probe.Info{Codec: "mp3", Format: "mp3", AudioStreams: 1}
			b, _ := os.ReadFile(src)
			if _, _, err := w.Write(ctx, src, in, Edit{Changes: []Change{c.change}}, nil); !errors.Is(err, ErrUnsupported) || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%s: %v", name, err)
			}
			if a, _ := os.ReadFile(src); !bytes.Equal(a, b) {
				t.Errorf("%s: changed", name)
			}
		}
	})
}

type fakeProbe struct {
	info probe.Info
	err  error
	hook func()
}

func (p fakeProbe) Probe(context.Context, string) (probe.Info, error) {
	if p.hook != nil {
		p.hook()
	}
	return p.info, p.err
}

// plainFLAC is a minimal FLAC file: stream details, comments and some bytes
// standing for the sound.
func plainFLAC(t *testing.T, path string) {
	t.Helper()
	ft := &flacTags{blocks: []flacBlock{{typ: flacStreamInfo, body: make([]byte, 34)}, {typ: flacVorbisComment}},
		vendor: []byte("x"), comments: [][]byte{[]byte("TITLE=A")}}
	head, err := ft.bytes()
	if err != nil {
		t.Fatal(err)
	}
	write(t, path, append(head, "sound"...))
}

func TestWriteFailures(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	src := filepath.Join(dir, "a.flac")
	in := probe.Info{Codec: "flac", Format: "flac", AudioStreams: 1, Tags: probe.Tags{Title: "A"}, Raw: map[string]string{"title": "A"}}
	good := in
	good.Tags.Title, good.Raw = "B", map[string]string{"title": "B"}
	edit := Edit{Changes: []Change{{Title, "B"}}}
	for _, c := range []struct {
		name string
		w    Writer
		edit Edit
		prep func()
		want string
	}{
		{"a bad value", Writer{}, Edit{Changes: []Change{{Year, "65"}}}, nil, "four digits"},
		{"can't be read back", Writer{Probe: fakeProbe{err: errors.New("bad")}}, edit, nil, "read back"},
		{"wrong tags read back", Writer{Probe: fakeProbe{info: in}}, edit, nil, `the title is "A", not "B"`},
		{"changed meanwhile", Writer{Probe: fakeProbe{info: good, hook: func() {
			later := time.Now().Add(time.Hour)
			_ = os.Chtimes(src, later, later)
		}}}, edit, nil, "changed while"},
		{"read-only", Writer{}, edit, func() { _ = os.Chmod(src, 0o444) }, "read-only"},
		{"not a picture", Writer{Probe: fakeProbe{info: good}}, Edit{Cover: src}, nil, "isn't a JPEG"},
		{"no picture file", Writer{Probe: fakeProbe{info: good}}, Edit{Cover: filepath.Join(dir, "none.jpg")}, nil, "can't be read"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_ = os.Chmod(src, 0o644)
			plainFLAC(t, src)
			if c.prep != nil {
				c.prep()
			}
			b, _ := os.ReadFile(src)
			_, _, err := c.w.Write(ctx, src, in, c.edit, nil)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err %v, want %q", err, c.want)
			}
			if a, _ := os.ReadFile(src); !bytes.Equal(a, b) {
				t.Error("original changed")
			}
			if _, err := os.Stat(Partial(src)); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("partial left: %v", err)
			}
		})
	}
	_ = os.Chmod(src, 0o644)
	plainFLAC(t, src)
	t.Run("works with a fake reader", func(t *testing.T) {
		if _, _, err := (Writer{Probe: fakeProbe{info: good}}).Write(ctx, src, in, edit, nil); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(src); !bytes.HasSuffix(b, []byte("sound")) || !bytes.Contains(b, []byte("TITLE=B")) {
			t.Errorf("file %q", b)
		}
	})
	t.Run("a link", func(t *testing.T) {
		link := filepath.Join(dir, "link.flac")
		if err := os.Symlink(src, link); err != nil {
			t.Skip("no symlinks here")
		}
		if _, _, err := (Writer{}).Write(ctx, link, in, edit, nil); err == nil || !strings.Contains(err.Error(), "link") {
			t.Errorf("err %v", err)
		}
	})
	t.Run("missing", func(t *testing.T) {
		if _, _, err := (Writer{}).Write(ctx, filepath.Join(dir, "gone.flac"), in, edit, nil); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("err %v", err)
		}
		if err := (Writer{}).Revert(ctx, filepath.Join(dir, "gone.flac"), Undo{}, dir); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("revert err %v", err)
		}
	})
	t.Run("damaged", func(t *testing.T) {
		bad := filepath.Join(dir, "bad.flac")
		write(t, bad, []byte("not flac"))
		if _, _, err := (Writer{}).Write(ctx, bad, in, edit, nil); !errors.Is(err, ErrUnsupported) {
			t.Errorf("err %v", err)
		}
	})
	t.Run("cancelled", func(t *testing.T) {
		cctx, cancel := context.WithCancel(ctx)
		cancel()
		if _, _, err := (Writer{Probe: fakeProbe{info: good}}).Write(cctx, src, in, edit, nil); !errors.Is(err, context.Canceled) {
			t.Errorf("err %v", err)
		}
	})
	t.Run("decoding", func(t *testing.T) {
		plainFLAC(t, src)
		calls := 0
		for want, d := range map[string]func(context.Context, string) ([]byte, error){
			"can't be decoded": func(context.Context, string) ([]byte, error) { return nil, errors.New("bad") },
			"decode the same":  func(context.Context, string) ([]byte, error) { calls++; return []byte{byte(calls)}, nil },
		} {
			orig, _ := os.ReadFile(src)
			if _, _, err := (Writer{Probe: fakeProbe{info: good}, Decode: d}).Write(ctx, src, in, edit, nil); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("err %v, want %q", err, want)
			}
			if b, _ := os.ReadFile(src); !bytes.Equal(b, orig) {
				t.Error("changed")
			}
		}
	})
	t.Run("commit", func(t *testing.T) {
		plainFLAC(t, src)
		orig, _ := os.ReadFile(src)
		w := Writer{Probe: fakeProbe{info: good}}
		var kept Undo
		if _, _, err := w.Write(ctx, src, in, edit, func(u Undo) error {
			kept = u
			return errors.New("no room for the log")
		}); err == nil || !strings.Contains(err.Error(), "no room") {
			t.Errorf("err %v", err)
		}
		if b, _ := os.ReadFile(src); !bytes.Equal(b, orig) || kept.After == nil || kept.Before == nil {
			t.Error("a refused commit changed the file, or wasn't given the undo")
		}
		u, _, err := w.Write(ctx, src, in, edit, func(u Undo) error { kept = u; return nil })
		if err != nil || !slices.Equal(kept.After, u.After) {
			t.Fatalf("err %v", err)
		}
	})
	t.Run("undo", func(t *testing.T) {
		write1 := func() Undo {
			plainFLAC(t, src)
			u, _, err := (Writer{Probe: fakeProbe{info: good}}).Write(ctx, src, in, edit, nil)
			if err != nil {
				t.Fatal(err)
			}
			return u
		}
		u := write1()
		if err := (Writer{Probe: fakeProbe{info: good}}).Revert(ctx, src, u, dir); !errors.Is(err, ErrCheck) || !strings.Contains(err.Error(), "title") {
			t.Errorf("tags read back wrong: %v", err)
		}
		if err := (Writer{Probe: fakeProbe{info: in}}).Revert(ctx, src, u, dir); err != nil {
			t.Fatal(err)
		}
		if err := (Writer{}).Revert(ctx, src, u, dir); err != nil {
			t.Errorf("undoing twice: %v", err)
		}

		u = write1()
		bad := u
		bad.Removed = []Item{{Kind: itemPicture, File: "gone.bin", Index: 1}}
		if err := (Writer{}).Revert(ctx, src, bad, dir); err == nil || !strings.Contains(err.Error(), "kept picture") {
			t.Errorf("err %v", err)
		}
		bad.Removed = []Item{{Kind: "nonsense", Data: []byte("x")}}
		if err := (Writer{}).Revert(ctx, src, bad, dir); err == nil {
			t.Error("a nonsense item was put back")
		}
		bad.Removed = []Item{{Kind: itemComment, Data: []byte("TITLE=Z")}}
		if err := (Writer{}).Revert(ctx, src, bad, dir); !errors.Is(err, ErrCheck) || !strings.Contains(err.Error(), "exactly") {
			t.Errorf("err %v", err)
		}
		bad.Removed = []Item{{Kind: itemComment, Data: []byte("TITLE=A"), Index: 9}}
		if err := (Writer{}).Revert(ctx, src, bad, dir); err == nil || !strings.Contains(err.Error(), "out of range") {
			t.Errorf("err %v", err)
		}

		// Changed again since: left alone.
		later := good
		later.Tags.Title, later.Raw = "C", map[string]string{"title": "C"}
		if _, _, err := (Writer{Probe: fakeProbe{info: later}}).Write(ctx, src, good, Edit{Changes: []Change{{Title, "C"}}}, nil); err != nil {
			t.Fatal(err)
		}
		if err := (Writer{}).Revert(ctx, src, u, dir); !errors.Is(err, ErrChangedSince) {
			t.Errorf("err %v", err)
		}
	})
}

func TestSupported(t *testing.T) {
	ok := probe.Info{Codec: "flac", Format: "flac", AudioStreams: 1}
	mp3 := probe.Info{Codec: "mp3", Format: "mp3", AudioStreams: 1}
	for _, c := range []struct {
		path string
		in   probe.Info
		want string
	}{
		{"a.flac", ok, ""},
		{"a.MP3", mp3, ""},
		{"a.m4a", probe.Info{Codec: "aac", Format: "mov,mp4,m4a,3gp,3g2,mj2", AudioStreams: 1}, ""},
		{"a.M4B", probe.Info{Codec: "aac", Format: "mov,mp4,m4a,3gp,3g2,mj2", AudioStreams: 1}, ""},
		{"a.aiff", probe.Info{Codec: "pcm_s16be", Format: "aiff", AudioStreams: 1}, ""},
		{"a.m4a", probe.Info{Codec: "mp3", Format: "mov,mp4,m4a,3gp,3g2,mj2", AudioStreams: 1}, "it holds MP3 sound, and only AAC and Apple Lossless M4A files"},
		{"a.aif", probe.Info{Codec: "flac", Format: "flac", AudioStreams: 1}, "it's really a FLAC file"},
		{"a.m4p", probe.Info{Codec: "aac", Format: "mov,mp4,m4a,3gp,3g2,mj2", AudioStreams: 1, Protected: true}, "copy-protected"},
		{"a.wav", probe.Info{Codec: "pcm_s16le", AudioStreams: 1}, "FLAC first"},
		{"a.mp3", ok, "it's really a FLAC file"},
		{"a.ogg", probe.Info{Codec: "vorbis", Format: "ogg", AudioStreams: 1}, "only FLAC, MP3, M4A and AIFF tags can be changed, and it's an Ogg file"},
		{"a.flac", probe.Info{Codec: "pcm_s16le", Format: "wav", AudioStreams: 1}, "it's really a WAV file"},
		{"a.aac", probe.Info{Codec: "aac", Format: "aac", AudioStreams: 1}, "it's an AAC file"},
		{"a.wma", probe.Info{Format: "asf"}, "it's an ASF file"},
		{"a.ape", probe.Info{Format: "ape"}, "it's an APE file"},
		{"a.wv", probe.Info{Format: "wv"}, "it's a WV file"},
		{"a", probe.Info{}, "couldn't be told"},
		{"a.aif", probe.Info{Format: "aiff", AudioStreams: 2}, "more than one"},
		{"a.caf", probe.Info{Format: "caf"}, "a CAF file"},
		{"a.m4a", probe.Info{Codec: "alac", Format: "mov,mp4,m4a,3gp,3g2,mj2", AudioStreams: 1}, ""},
		{"a.mp3", probe.Info{Codec: "alac", Format: "mov,mp4,m4a,3gp,3g2,mj2"}, "Apple Lossless (M4A)"},
		{"a.flac", probe.Info{Codec: "flac", Format: "flac", AudioStreams: 2}, "more than one"},
		{"a.mp3", probe.Info{Codec: "mp3", Format: "mov,mp4,m4a,3gp,3g2,mj2", AudioStreams: 1}, "it's really an M4A file"},
		{"a.flac", probe.Info{Codec: "flac", AudioStreams: 1, Protected: true}, "copy-protected"},
	} {
		if got := Supported(c.path, c.in); c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("Supported(%s) = %q, want %q", c.path, got, c.want)
		}
	}
}

func TestValid(t *testing.T) {
	for _, c := range []struct {
		f    Field
		v    string
		good bool
	}{
		{Title, "Help!", true}, {Title, "", true}, {Title, "a\nb", false}, {Title, " a", false},
		{Year, "1965", true}, {Year, "", true}, {Year, "65", false}, {Year, "x", false},
		{Track, "3", true}, {Track, "0", false}, {Disc, "1000", false},
		{Compilation, "1", true}, {Compilation, "", true}, {Compilation, "yes", false},
		{Field("rating"), "5", false},
	} {
		if err := Valid(c.f, c.v); (err == nil) != c.good {
			t.Errorf("Valid(%s, %q) = %v", c.f, c.v, err)
		}
	}
}

func TestFieldsRoundTrip(t *testing.T) {
	var tags probe.Tags
	for _, f := range Fields() {
		v := map[Field]string{Year: "1999", Track: "3", Disc: "2", Compilation: "1"}[f]
		if v == "" {
			v = "x " + string(f)
		}
		set(&tags, f, v)
		if got := Of(tags, f); got != v {
			t.Errorf("%s: set %q, read %q", f, v, got)
		}
		if f.Label() == "" || len(f.rawKeys()) == 0 || len(flacKeys(f)) == 0 {
			t.Errorf("%s has no label or keys", f)
		}
		for _, ver := range []byte{3, 4} {
			if ids, _ := (&id3Tags{ver: ver}).id3Keys(f); len(ids) == 0 {
				t.Errorf("%s has no ID3 frame", f)
			}
		}
	}
	if Of(probe.Tags{}, Year) != "" || Of(probe.Tags{}, Compilation) != "" || Of(probe.Tags{}, Field("x")) != "" {
		t.Error("unset fields should read as empty")
	}
}

func TestCheck(t *testing.T) {
	in := probe.Info{Codec: "flac", SampleRate: 44100, Channels: 2, AudioStreams: 1, Duration: time.Second, HasCover: true,
		Tags: probe.Tags{Title: "A"}, Raw: map[string]string{"title": "A", "lyrics": "la"}}
	good := in
	good.Tags.Title, good.Raw = "B", map[string]string{"title": "B", "lyrics": "la"}
	e := Edit{Changes: []Change{{Title, "B"}}}
	if err := Check(in, good, e); err != nil {
		t.Errorf("good: %v", err)
	}
	for _, c := range []struct {
		name string
		mod  func(*probe.Info)
		e    Edit
		want string
	}{
		{"other codec", func(i *probe.Info) { i.Codec = "mp3" }, e, "where the original was flac"},
		{"shorter", func(i *probe.Info) { i.Duration = time.Second / 2 }, e, "long"},
		{"wrong tag", func(i *probe.Info) { i.Tags.Title = "C" }, e, `the title is "C", not "B"`},
		{"a total lost", func(i *probe.Info) { i.Tags.TrackTotal = 9 }, e, "total"},
		{"lost a tag", func(i *probe.Info) { delete(i.Raw, "lyrics") }, e, "weren't kept: lyrics"},
		{"lost the art", func(i *probe.Info) { i.HasCover = false }, e, "cover art changed"},
		{"no new art", func(i *probe.Info) { i.HasCover = false }, Edit{Changes: e.Changes, Cover: "x.jpg"}, "new cover art"},
	} {
		got := good
		got.Raw = map[string]string{"title": "B", "lyrics": "la"}
		c.mod(&got)
		if err := Check(in, got, c.e); !errors.Is(err, ErrCheck) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	in.Tags.Track, in.Tags.TrackTotal = 3, 12
	gone := in
	gone.Tags.Track, gone.Tags.TrackTotal = 0, 0
	if err := Check(in, gone, Edit{Changes: []Change{{Track, ""}}}); err != nil {
		t.Errorf("removed track: %v", err)
	}
	if err := Check(in, gone, Edit{Changes: []Change{{Track, "4"}}}); err == nil {
		t.Error("a new number must keep the total")
	}
}

func TestDecodeText(t *testing.T) {
	for _, c := range []struct {
		in   []byte
		want []string
	}{
		{[]byte("\x00caf\xe9"), []string{"café"}},
		{[]byte("\x01\xff\xfeh\x00i\x00\x00\x00"), []string{"hi"}},
		{[]byte("\x01\xfe\xff\x00h\x00i"), []string{"hi"}},
		{[]byte("\x02\x00h\x00i"), []string{"hi"}},
		{[]byte("\x03a\x00b\x00"), []string{"a", "b"}},
		{[]byte("\x03\xff"), nil},
		{nil, nil},
	} {
		if got := decodeText(c.in); !slices.Equal(got, c.want) {
			t.Errorf("decodeText(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	// UTF-16 in 2.3 for what Latin-1 can't hold; Latin-1 otherwise; UTF-8 in 2.4.
	if b := (&id3Tags{ver: 3}).text("汉"); b[0] != 1 || !slices.Equal(decodeText(b), []string{"汉"}) {
		t.Errorf("%q", b)
	}
	if b := (&id3Tags{ver: 3}).text("café"); b[0] != 0 || !slices.Equal(decodeText(b), []string{"café"}) {
		t.Errorf("%q", b)
	}
	if b := (&id3Tags{ver: 4}).text("café"); b[0] != 3 {
		t.Errorf("%q", b)
	}
}

func TestParseErrors(t *testing.T) {
	for name, b := range map[string][]byte{
		"not FLAC":       []byte("RIFF"),
		"cut short":      []byte("fLaC\x00\x00\x00\x22"),
		"no stream info": []byte("fLaC\x84\x00\x00\x08\x00\x00\x00\x00\x00\x00\x00\x00"),
		"damaged block":  []byte("fLaC\xff\x00\x00\x00"),
		"two VC":         []byte("fLaC\x04\x00\x00\x08\x00\x00\x00\x00\x00\x00\x00\x00\x84\x00\x00\x08\x00\x00\x00\x00\x00\x00\x00\x00"),
		"bad VC":         []byte("fLaC\x84\x00\x00\x04\xff\x00\x00\x00"),
	} {
		if _, _, err := parseFLAC(b); err == nil {
			t.Errorf("%s: parsed", name)
		}
	}
	for name, b := range map[string][]byte{
		"v5":         []byte("ID3\x05\x00\x00\x00\x00\x00\x00"),
		"ext":        []byte("ID3\x03\x00\x40\x00\x00\x00\x00"),
		"footer":     []byte("ID3\x04\x00\x10\x00\x00\x00\x00"),
		"too big":    []byte("ID3\x03\x00\x00\x00\x00\x01\x00"),
		"bad frame":  append([]byte("ID3\x03\x00\x00\x00\x00\x00\x0a"), []byte("ti!2\x00\x00\x00\x01\x00\x00")...),
		"long frame": append([]byte("ID3\x03\x00\x00\x00\x00\x00\x0a"), []byte("TIT2\x00\x00\x00\x09\x00\x00")...),
	} {
		if _, _, err := parseID3(b); err == nil {
			t.Errorf("%s: parsed", name)
		}
	}
	if syncsafe([]byte{0x80, 0, 0, 0}) != -1 {
		t.Error("syncsafe accepted a high bit")
	}
}

// A FLAC file with no comment block and no padding comes back exactly so.
func TestBareFLACRoundTrip(t *testing.T) {
	ctx := context.Background()
	src := filepath.Join(t.TempDir(), "a.flac")
	bare := append([]byte("fLaC\x80\x00\x00\x22"), make([]byte, 34)...)
	write(t, src, append(bare, "sound"...))
	in := probe.Info{Codec: "flac", Format: "flac", AudioStreams: 1, Raw: map[string]string{}}
	got := in
	got.Tags.Title, got.Raw = "T", map[string]string{"title": "T"}
	u, _, err := (Writer{Probe: fakeProbe{info: got}}).Write(ctx, src, in, Edit{Changes: []Change{{Title, "T"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(src); !bytes.Contains(b, []byte("TITLE=T")) || !bytes.HasSuffix(b, []byte("sound")) {
		t.Errorf("%q", b)
	}
	if err := (Writer{Probe: fakeProbe{info: in}}).Revert(ctx, src, u, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(src); !bytes.Equal(b, append(bare, "sound"...)) {
		t.Errorf("not put back exactly: %q", b)
	}
}

// Files whose tags this code can't rewrite exactly are refused, unchanged:
// the review's cases.
func TestRefusedLayouts(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	in := probe.Info{Codec: "flac", Format: "flac", AudioStreams: 1, Raw: map[string]string{}}
	stream := []byte{0x00, 0, 0, 34}
	stream = append(stream, make([]byte, 34)...)
	vc := func(last bool) []byte {
		h := byte(4)
		if last {
			h |= 0x80
		}
		body := []byte("\x01\x00\x00\x00x\x01\x00\x00\x00\x07\x00\x00\x00TITLE=A")
		return append([]byte{h, 0, 0, byte(len(body))}, body...)
	}
	// An ID3v2.4 tag with a 2.3-style (not syncsafe) frame size, as some
	// iTunes versions wrote: 300 bytes, which reads as 172.
	priv := append([]byte("PRIV\x00\x00\x01\x2c\x00\x00"), make([]byte, 300)...)
	copy(priv[10:], "owner\x00")
	priv[200] = 'X'
	badID3 := append([]byte("ID3\x04\x00\x00"), putSyncsafe(len(priv)+20)...)
	badID3 = append(append(badID3, priv...), "POPM\x00\x00\x00\x02\x00\x00\x00\x01"...)
	badID3 = append(badID3, make([]byte, 8)...)
	for name, c := range map[string]struct {
		file string
		data []byte
	}{
		"padding not last": {"a.flac", append(append(append([]byte("fLaC"), stream...), 1, 0, 0, 4, 0, 0, 0, 0), vc(true)...)},
		"padding not zero": {"b.flac", append(append(append([]byte("fLaC"), stream...), vc(false)...), 0x81, 0, 0, 2, 'h', 'i')},
		"bytes after the comments": {"c.flac", func() []byte {
			b := append(append([]byte("fLaC"), stream...), vc(true)...)
			b[4+38+3]++ // the block one byte longer than its comments
			return append(b, 'z')
		}()},
		"misread 2.4 frame size": {"d.mp3", badID3},
	} {
		path := filepath.Join(dir, c.file)
		write(t, path, append(c.data, 0xff, 0xfb, 'm', 'p', 'e', 'g'))
		orig, _ := os.ReadFile(path)
		in := in
		if !isFLAC(path) {
			in.Codec, in.Format = "mp3", "mp3"
		}
		_, _, err := (Writer{Probe: fakeProbe{info: in}}).Write(ctx, path, in, Edit{Changes: []Change{{Album, "B"}}}, nil)
		if !errors.Is(err, ErrUnsupported) {
			t.Errorf("%s: %v", name, err)
		}
		if b, _ := os.ReadFile(path); !bytes.Equal(b, orig) {
			t.Errorf("%s: changed", name)
		}
	}
	// The same field twice in one edit.
	src := filepath.Join(dir, "e.flac")
	plainFLAC(t, src)
	if _, _, err := (Writer{}).Write(ctx, src, in, Edit{Changes: []Change{{Title, "B"}, {Title, "C"}}}, nil); err == nil || !strings.Contains(err.Error(), "twice") {
		t.Errorf("twice: %v", err)
	}
}

// Unusual but exact layouts now change and come back byte for byte.
func TestUnusualButExact(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	// A Latin-1 comment (not UTF-8), the album artist under foobar2000's
	// name, and both a full date and a year.
	src := filepath.Join(dir, "a.flac")
	ft := &flacTags{blocks: []flacBlock{{typ: flacStreamInfo, body: make([]byte, 34)}, {typ: flacVorbisComment}},
		vendor: []byte("x"), comments: [][]byte{[]byte("TITLE=Caf\xe9"), []byte("ALBUM ARTIST=Beatles"), []byte("DATE=1969-09-26"), []byte("YEAR=1969")}}
	ft.size = 200
	head, _ := ft.bytes()
	write(t, src, append(head, "sound"...))
	orig, _ := os.ReadFile(src)
	in := probe.Info{Codec: "flac", Format: "flac", AudioStreams: 1, Tags: probe.Tags{Title: "Café", AlbumArtist: "Beatles", Year: 1969},
		Raw: map[string]string{"title": "Café", "album artist": "Beatles", "date": "1969-09-26", "year": "1969"}}
	got := in
	got.Tags.Title, got.Tags.AlbumArtist, got.Tags.Year = "Help", "The Beatles", 1970
	got.Raw = map[string]string{"title": "Help", "album artist": "The Beatles", "date": "1970"}
	u, _, err := (Writer{Probe: fakeProbe{info: got}}).Write(ctx, src, in, Edit{Changes: []Change{{Title, "Help"}, {AlbumArtist, "The Beatles"}, {Year, "1970"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(src)
	if !bytes.Contains(b, []byte("ALBUM ARTIST=The Beatles")) || bytes.Contains(b, []byte("ALBUMARTIST")) {
		t.Errorf("the file's own name for the album artist wasn't kept: %q", b)
	}
	if err := (Writer{Probe: fakeProbe{info: in}}).Revert(ctx, src, u, dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(src); !bytes.Equal(b, orig) {
		t.Error("not put back exactly")
	}

	// An ID3 tag with a revision byte, and new frames before its picture.
	mp := filepath.Join(dir, "a.mp3")
	tag := id3(3, 50, textFrame(3, "TALB", "X"), rawFrame(3, "APIC", append([]byte("\x00image/png\x00\x03\x00"), tinyPNG...)))
	tag[4] = 1
	write(t, mp, append(tag, 0xff, 0xfb, 'm', 'p', 'e', 'g'))
	orig, _ = os.ReadFile(mp)
	min := probe.Info{Codec: "mp3", Format: "mp3", AudioStreams: 1, HasCover: true, Tags: probe.Tags{Album: "X"}, Raw: map[string]string{"album": "X"}}
	mgot := min
	mgot.Tags.Title, mgot.Raw = "T", map[string]string{"album": "X", "title": "T"}
	u, _, err = (Writer{Probe: fakeProbe{info: mgot}}).Write(ctx, mp, min, Edit{Changes: []Change{{Title, "T"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(mp)
	if i, j := bytes.Index(b, []byte("TIT2")), bytes.Index(b, []byte("APIC")); i < 0 || i > j || b[4] != 1 {
		t.Errorf("TIT2 at %d, APIC at %d, revision %d", i, j, b[4])
	}
	if err := (Writer{Probe: fakeProbe{info: min}}).Revert(ctx, mp, u, dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(mp); !bytes.Equal(b, orig) {
		t.Error("not put back exactly")
	}
}

func TestFileDetailsKept(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("modes and links work differently")
	}
	ctx := context.Background()
	dir := t.TempDir()
	src := filepath.Join(dir, "a.flac")
	plainFLAC(t, src)
	if err := os.Chmod(src, 0o664); err != nil {
		t.Fatal(err)
	}
	in := probe.Info{Codec: "flac", Format: "flac", AudioStreams: 1, Tags: probe.Tags{Title: "A"}, Raw: map[string]string{"title": "A"}}
	good := in
	good.Tags.Title, good.Raw = "B", map[string]string{"title": "B"}
	if _, _, err := (Writer{Probe: fakeProbe{info: good}}).Write(ctx, src, in, Edit{Changes: []Change{{Title, "B"}}}, nil); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(src); st.Mode().Perm() != 0o664 {
		t.Errorf("mode %v", st.Mode().Perm())
	}
	if err := os.Link(src, filepath.Join(dir, "b.flac")); err != nil {
		t.Skip("no hard links here")
	}
	if _, _, err := (Writer{}).Write(ctx, src, good, Edit{Changes: []Change{{Title, "C"}}}, nil); err == nil || !strings.Contains(err.Error(), "hard link") {
		t.Errorf("hard link: %v", err)
	}
}

func TestPlainErrors(t *testing.T) {
	ctx := context.Background()
	in := probe.Info{Codec: "flac", Format: "flac", AudioStreams: 1}
	if _, _, err := (Writer{}).Write(ctx, filepath.Join(t.TempDir(), "gone.flac"), in, Edit{Changes: []Change{{Title, "B"}}}, nil); err == nil ||
		err.Error() != "it's no longer there (moved or deleted?)" || !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
	if runtime.GOOS != "windows" {
		dir := t.TempDir()
		src := filepath.Join(dir, "a.flac")
		plainFLAC(t, src)
		_ = os.Chmod(dir, 0o555)
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
		_, _, err := (Writer{Probe: fakeProbe{info: in}}).Write(ctx, src, in, Edit{Changes: []Change{{Title, "B"}}}, nil)
		if err == nil || strings.Contains(err.Error(), ".bt") || !strings.Contains(err.Error(), "can't be written to") {
			t.Errorf("read-only folder: %v", err)
		}
	}
	if err := plainOS(errors.New("EIO")); err.Error() != "the disk gave an error: EIO" {
		t.Error(err)
	}
	if nameLen("aé") != map[bool]int{true: 3, false: 2}[runtime.GOOS == "linux"] {
		t.Error(nameLen("aé"))
	}
}

// Padding too big for one block (big pictures removed): the file shrinks
// instead, and reads back whole.
func TestBigPadding(t *testing.T) {
	ft := &flacTags{blocks: []flacBlock{{typ: flacStreamInfo, body: make([]byte, 34)}}, noVC: true, size: 20 << 20}
	b, err := ft.bytes()
	if err != nil {
		t.Fatal(err)
	}
	if _, n, err := parseFLAC(b); err != nil || n != len(b) || len(b) > 8192 {
		t.Errorf("%d bytes, read back %d, %v", len(b), n, err)
	}
}

func TestCheckNewTags(t *testing.T) {
	in := probe.Info{Codec: "flac", Raw: map[string]string{"title": "A"}, Tags: probe.Tags{Title: "A"}}
	got := in
	got.Raw = map[string]string{"title": "A", "stray": "x"}
	if err := Check(in, got, Edit{}); !errors.Is(err, ErrCheck) || !strings.Contains(err.Error(), "didn't have: stray") {
		t.Errorf("%v", err)
	}
}
