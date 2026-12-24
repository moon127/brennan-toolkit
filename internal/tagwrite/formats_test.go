package tagwrite

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/moon127/brennan-toolkit/internal/encode"
	"github.com/moon127/brennan-toolkit/internal/probe"
)

var fixtureTags = []string{"-metadata", "title=Stoned", "-metadata", "artist=Dido", "-metadata", "album=Life for Rent",
	"-metadata", "genre=Pop", "-metadata", "date=2003-09-29", "-metadata", "track=3/11", "-metadata", "disc=1/2",
	"-metadata", "compilation=1", "-metadata", "comment=kept as it is"}

// roundTrip changes a real file's tags, checks the result and that only the
// tags changed, then undoes it and checks the file is back byte for byte.
func roundTrip(t *testing.T, w Writer, src string, e Edit, check func(probe.Info)) {
	t.Helper()
	ctx := context.Background()
	orig, _ := os.ReadFile(src)
	in, err := w.Probe.Probe(ctx, src)
	if err != nil {
		t.Fatal(err)
	}
	u, got, err := w.Write(ctx, src, in, e, nil)
	if err != nil {
		t.Fatal(err)
	}
	if check != nil {
		check(got)
	}
	if !slices.Contains(slices.Collect(maps.Values(got.Raw)), "kept as it is") {
		t.Errorf("a tag not changed was lost: %v", got.Raw)
	}
	if err := w.Revert(ctx, src, u, filepath.Dir(src)); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(src); !bytes.Equal(b, orig) {
		t.Error("undo didn't put the file back byte for byte")
	}
}

func TestRealM4A(t *testing.T) {
	ff, fp := realTools(t)
	dir := t.TempDir()
	w := Writer{Probe: probe.Prober{FFprobe: fp}, Decode: decoder(ff)}
	png := filepath.Join(dir, "cover.png")
	write(t, png, tinyPNG)
	big := filepath.Join(dir, "big.jpg") // more than the padding: the moov grows
	write(t, big, append(append([]byte{}, tinyJPEG...), make([]byte, 5000)...))
	ctx := context.Background()
	for _, c := range []struct{ name, codec, flags string }{
		{"aac, moov at the end.m4a", "aac", ""},
		{"alac, moov first.m4a", "alac", "+faststart"},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := filepath.Join(dir, c.name)
			args := append([]string{"-f", "lavfi", "-i", "sine=d=2"}, fixtureTags...)
			args = append(args, "-c:a", c.codec)
			if c.flags != "" {
				args = append(args, "-movflags", c.flags)
			}
			run(t, ff, append(args, src)...)
			if in, _ := w.Probe.Probe(ctx, src); Supported(src, in) != "" {
				t.Fatalf("not supported: %s", Supported(src, in))
			}
			roundTrip(t, w, src, Edit{Cover: png, Changes: []Change{
				{Title, "Stoned (Deep South Vocal)"}, {AlbumArtist, "Dido"}, {Compilation, ""}, {Year, "2004"},
				{Track, "4"}, {Disc, ""}, {Genre, "Électronique"},
			}}, func(got probe.Info) {
				g := got.Tags
				if g.Title != "Stoned (Deep South Vocal)" || g.AlbumArtist != "Dido" || g.Compilation || g.Year != 2004 ||
					g.Track != 4 || g.TrackTotal != 11 || g.Disc != 0 || g.Genre != "Électronique" || !got.HasCover {
					t.Errorf("tags %+v cover %v", g, got.HasCover)
				}
			})
			// A cover bigger than the padding: with the moov first, the sound
			// moves, and its chunk offsets with it (the decode check proves it).
			roundTrip(t, w, src, Edit{Cover: big}, func(got probe.Info) {
				if !got.HasCover {
					t.Error("no cover")
				}
			})
			// Two changes in turn, each undone in turn: the second fits the
			// padding the first left.
			orig, _ := os.ReadFile(src)
			in, _ := w.Probe.Probe(ctx, src)
			u1, got, err := w.Write(ctx, src, in, Edit{Changes: []Change{{Artist, "Dido Armstrong"}}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			grown, _ := os.Stat(src)
			u2, _, err := w.Write(ctx, src, got, Edit{Changes: []Change{{Album, "Life For Rent"}}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if again, _ := os.Stat(src); again.Size() != grown.Size() {
				t.Errorf("the second change didn't fit the padding: %d, then %d", grown.Size(), again.Size())
			}
			if err := w.Revert(ctx, src, u1, dir); !errors.Is(err, ErrChangedSince) {
				t.Errorf("undoing the first under the second: %v", err)
			}
			for _, u := range []Undo{u2, u1} {
				if err := w.Revert(ctx, src, u, dir); err != nil {
					t.Fatal(err)
				}
			}
			if b, _ := os.ReadFile(src); !bytes.Equal(b, orig) {
				t.Error("not back as it was")
			}
		})
	}
}

// pcmAIFF makes a second of 16-bit stereo 44.1 kHz sound as an AIFF file,
// with a NAME chunk and the given ID3 tag (none if empty), as Apple's and
// other programs write them (ffmpeg's own build here has no AIFF writer).
func pcmAIFF(t *testing.T, path, name string, tag []byte) {
	t.Helper()
	const frames = 44100
	comm := binary.BigEndian.AppendUint16(nil, 2)
	comm = binary.BigEndian.AppendUint32(comm, frames)
	comm = binary.BigEndian.AppendUint16(comm, 16)
	comm = append(comm, 0x40, 0x0e, 0xac, 0x44, 0, 0, 0, 0, 0, 0) // 44100, as an 80-bit float
	ssnd := make([]byte, 8, 8+frames*4)
	for i := range frames {
		v := uint16(int16(8000 * math.Sin(float64(i)*2*math.Pi*440/44100)))
		ssnd = append(ssnd, byte(v>>8), byte(v), byte(v>>8), byte(v))
	}
	chunks := []string{"NAME" + name, "COMM" + string(comm), "SSND" + string(ssnd)}
	if len(tag) > 0 {
		chunks = append(chunks, "ID3 "+string(tag))
	}
	aiff(t, path, "AIFF", chunks...)
}

func TestRealAIFF(t *testing.T) {
	ff, fp := realTools(t)
	dir := t.TempDir()
	w := Writer{Probe: probe.Prober{FFprobe: fp}, Decode: decoder(ff)}
	jpg := filepath.Join(dir, "cover.jpg")
	write(t, jpg, tinyJPEG)
	tag := id3(3, 64, textFrame(3, "TIT2", "Stoned"), textFrame(3, "TPE1", "Dido"), textFrame(3, "TALB", "Life for Rent"),
		textFrame(3, "TRCK", "3/11"), textFrame(3, "TCMP", "1"), rawFrame(3, "COMM", []byte("\x00eng\x00kept as it is")))
	t.Run("with an ID3 chunk", func(t *testing.T) {
		src := filepath.Join(dir, "tagged.aiff")
		pcmAIFF(t, src, "Stoned", tag)
		roundTrip(t, w, src, Edit{Cover: jpg, Changes: []Change{{Title, "White Flag"}, {AlbumArtist, "Dido"}, {Compilation, ""}, {Track, "1"}}},
			func(got probe.Info) {
				if g := got.Tags; g.Title != "White Flag" || g.AlbumArtist != "Dido" || g.Compilation || g.Track != 1 || g.TrackTotal != 11 || !got.HasCover {
					t.Errorf("tags %+v cover %v", g, got.HasCover)
				}
			})
	})
	t.Run("with none: one is added, and taken away again", func(t *testing.T) {
		src := filepath.Join(dir, "bare.aif")
		pcmAIFF(t, src, "x", nil)
		orig, _ := os.ReadFile(src)
		in, err := w.Probe.Probe(context.Background(), src)
		if err != nil {
			t.Fatal(err)
		}
		u, got, err := w.Write(context.Background(), src, in, Edit{Changes: []Change{{Album, "Life for Rent"}}}, nil)
		if err != nil || got.Tags.Album != "Life for Rent" {
			t.Fatalf("%v %+v", err, got.Tags)
		}
		if err := w.Revert(context.Background(), src, u, dir); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(src); !bytes.Equal(b, orig) {
			t.Error("not back as it was")
		}
	})
}

// aiff makes an AIFF file from chunks, as given (each "ID  "+body; odd
// bodies padded).
func aiff(t *testing.T, path string, form string, chunks ...string) {
	t.Helper()
	var b []byte
	for _, c := range chunks {
		b = append(b, c[:4]...)
		b = binary.BigEndian.AppendUint32(b, uint32(len(c)-4))
		b = append(b, c[4:]...)
		if len(c)%2 == 1 {
			b = append(b, 0)
		}
	}
	out := binary.BigEndian.AppendUint32([]byte("FORM"), uint32(len(b)+4))
	write(t, path, append(append(out, form...), b...))
}

func TestAIFFLayouts(t *testing.T) {
	dir := t.TempDir()
	tag := string(id3(3, 0, textFrame(3, "TIT2", "A")))
	for _, c := range []struct {
		name  string
		make  func(path string)
		start int64
		want  string
	}{
		{"tag at the end", func(p string) { aiff(t, p, "AIFF", "COMMxxxxxxxxxxxxxxxxxx", "SSNDsound!", "ID3 "+tag) }, 52, ""},
		{"tag first, lower case", func(p string) { aiff(t, p, "AIFC", "id3 "+tag, "SSNDsound!") }, 12, ""},
		{"odd chunk before", func(p string) { aiff(t, p, "AIFF", "SSNDodd", "ID3 "+tag) }, 24, ""},
		{"no tag", func(p string) { aiff(t, p, "AIFF", "SSNDsound!") }, 26, ""},
		{"two tags", func(p string) { aiff(t, p, "AIFF", "ID3 "+tag, "ID3 "+tag) }, 0, "two ID3 chunks"},
		{"empty tag chunk", func(p string) { aiff(t, p, "AIFF", "ID3 ") }, 0, "empty"},
		{"not an ID3 tag", func(p string) { aiff(t, p, "AIFF", "ID3 junk") }, 0, "data after them"},
		{"not AIFF", func(p string) { write(t, p, []byte("RIFF\x04\x00\x00\x00WAVE")) }, 0, "isn't laid out as an AIFF"},
		{"size wrong", func(p string) {
			aiff(t, p, "AIFF", "SSNDsound!")
			b, _ := os.ReadFile(p)
			write(t, p, append(b, "extra"...))
		}, 0, "size doesn't match"},
		{"chunk cut short", func(p string) {
			aiff(t, p, "AIFF", "SSNDsound!")
			b, _ := os.ReadFile(p)
			binary.BigEndian.PutUint32(b[16:], 99)
			write(t, p, b)
		}, 0, "cut short"},
		{"chunk header cut short", func(p string) {
			b := binary.BigEndian.AppendUint32([]byte("FORM"), 8)
			write(t, p, append(append(b, "AIFF"...), "SSND"...))
		}, 0, "cut short"},
		{"pad byte not 0", func(p string) {
			aiff(t, p, "AIFF", "ID3 "+tag+"x")
			b, _ := os.ReadFile(p)
			b[len(b)-1] = 'z'
			write(t, p, b)
		}, 0, "pad byte"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := filepath.Join(dir, c.name+".aiff")
			c.make(p)
			ts, l, _, err := open(p)
			if c.want != "" {
				if err == nil || !errors.Is(err, ErrUnsupported) || !strings.Contains(err.Error(), c.want) {
					t.Errorf("err %v, want %q", err, c.want)
				}
				return
			}
			if err != nil || l.start != c.start {
				t.Fatalf("%v, at %d", err, l.start)
			}
			// A new tag goes where the old one was, and the file still adds up.
			ts.remove(Title)
			ts.add(Title, "A longer title")
			head, _ := ts.bytes()
			parts, err := l.pieces(head)
			if err != nil {
				t.Fatal(err)
			}
			orig, _ := os.ReadFile(p)
			var out []byte
			for _, pc := range parts {
				if pc.data != nil {
					out = append(out, pc.data...)
				} else {
					out = append(out, orig[pc.from:pc.to]...)
				}
			}
			q := filepath.Join(dir, "new.aiff")
			write(t, q, out)
			ts2, _, _, err := open(q)
			if err != nil || !slices2(ts2.values(Title), "A longer title") {
				t.Errorf("%v %v", err, ts2)
			}
		})
	}
}

func slices2(got []string, want ...string) bool {
	return strings.Join(got, "|") == strings.Join(want, "|")
}

// atom makes an MP4 atom of the given type holding body.
func atom(typ string, body ...[]byte) []byte {
	b := bytes.Join(body, nil)
	return append(append(binary.BigEndian.AppendUint32(nil, uint32(8+len(b))), typ...), b...)
}

// stco is a chunk offset table.
func stco(wide bool, offsets ...uint64) []byte {
	b := binary.BigEndian.AppendUint32([]byte{0, 0, 0, 0}, uint32(len(offsets)))
	for _, o := range offsets {
		if wide {
			b = binary.BigEndian.AppendUint64(b, o)
		} else {
			b = binary.BigEndian.AppendUint32(b, uint32(o))
		}
	}
	return atom(map[bool]string{true: "co64", false: "stco"}[wide], b)
}

// moov makes a moov with one track holding tables, and ilst holding items
// (none at all if items is nil), after them.
func moov(tables [][]byte, free int, items ...[]byte) []byte {
	trak := atom("trak", atom("mdia", atom("minf", atom("stbl", tables...))))
	if items == nil {
		return atom("moov", trak)
	}
	meta := [][]byte{{0, 0, 0, 0}, atom("hdlr", make([]byte, 25)), atom("ilst", items...)}
	if free > 0 {
		meta = append(meta, atom("free", make([]byte, free-8)))
	}
	return atom("moov", trak, atom("udta", atom("meta", meta...)))
}

func TestMP4Layouts(t *testing.T) {
	dir := t.TempDir()
	ftyp := atom("ftyp", []byte("M4A \x00\x00\x00\x00"))
	title := mp4Item("\xa9nam", 1, []byte("A"))
	good := moov([][]byte{stco(false, 100)}, 0, title)
	big := binary.BigEndian.AppendUint32([]byte{0, 0, 0, 1}, 0) // a 64-bit size
	big = binary.BigEndian.AppendUint64(append(big[:4], "mdat"...), 20)
	for _, c := range []struct {
		name string
		file []byte
		want string
	}{
		{"moov last", slices.Concat(ftyp, atom("mdat", []byte("sound")), good), ""},
		{"mdat to the end", slices.Concat(ftyp, good, []byte{0, 0, 0, 0, 'm', 'd', 'a', 't'}, []byte("sound")), ""},
		{"64-bit mdat", slices.Concat(ftyp, good, big, []byte("soun")), ""},
		{"no moov", slices.Concat(ftyp, atom("mdat")), "no moov atom"},
		{"two moovs", slices.Concat(ftyp, good, good), "two moov atoms"},
		{"fragmented", slices.Concat(ftyp, good, atom("moof")), "fragmented"},
		{"mvex", slices.Concat(ftyp, atom("moov", atom("mvex"))), "fragmented"},
		{"cut short", slices.Concat(ftyp, good)[:len(ftyp)+len(good)-1], "don't add up"},
		{"a stray byte", slices.Concat(ftyp, good, []byte{1}), "cut short"},
		{"meta outside udta", slices.Concat(ftyp, atom("moov", atom("meta", []byte{0, 0, 0, 0}, atom("ilst", title)))), "outside udta"},
		{"two udtas, no tags", slices.Concat(ftyp, atom("moov", atom("udta"), atom("udta"))), "two places (udta"},
		{"two metas, no tags", slices.Concat(ftyp, atom("moov", atom("udta", atom("meta", []byte{0, 0, 0, 0}), atom("meta", []byte{0, 0, 0, 0})))), "two places (meta"},
		{"two ilsts", slices.Concat(ftyp, atom("moov", atom("udta", atom("meta", []byte{0, 0, 0, 0}, atom("ilst"), atom("ilst"))))), "two sets"},
		{"bad table", slices.Concat(ftyp, moov([][]byte{atom("stco", []byte{0, 0, 0, 0, 0, 0, 0, 9})}, 0, title)), "chunk table is damaged"},
		{"bad item", slices.Concat(ftyp, moov(nil, 0, atom("\xa9nam", []byte{0, 0, 0, 99}))), "damaged"},
		{"bad meta", slices.Concat(ftyp, atom("moov", atom("udta", atom("meta")))), "damaged"},
		{"bad atom inside", slices.Concat(ftyp, atom("moov", []byte{0, 0, 0, 4, 'x', 'x', 'x', 'x'})), "damaged"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := filepath.Join(dir, c.name+".m4a")
			write(t, p, c.file)
			ts, _, _, err := open(p)
			if c.want != "" {
				if err == nil || !errors.Is(err, ErrUnsupported) || !strings.Contains(err.Error(), c.want) {
					t.Errorf("err %v, want %q", err, c.want)
				}
				return
			}
			if err != nil || !slices2(ts.values(Title), "A") {
				t.Errorf("%v %v", err, ts)
			}
		})
	}
}

func TestMP4Items(t *testing.T) {
	free := func(name string) []byte {
		return atom("----", atom("mean", []byte("\x00\x00\x00\x00com.apple.iTunes")), atom("name", []byte("\x00\x00\x00\x00"+name)),
			atom("data", []byte{0, 0, 0, 1, 0, 0, 0, 0}, []byte("Various")))
	}
	m := moov(nil, 64,
		mp4Item("trkn", 0, []byte{0, 0, 0, 3, 0, 11, 0, 0}), mp4Item("disk", 0, []byte{0, 0, 0, 1, 0, 0}),
		mp4Item("cpil", 21, []byte{1}), mp4Item("gnre", 0, []byte{0, 18}), free("ALBUM ARTIST"), free("iTunSMPB"),
		mp4Item("covr", 13, tinyJPEG))
	ts, n, err := parseMP4(m, 0)
	if err != nil || n != len(m) {
		t.Fatal(err)
	}
	for f, want := range map[Field]string{Track: "3/11", Disc: "1", Compilation: "1", Genre: "Rock", AlbumArtist: "Various", Title: ""} {
		if got := strings.Join(ts.values(f), "|"); got != want {
			t.Errorf("%s: %q, want %q", f, got, want)
		}
		if err := ts.check(f); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	if len(ts.covers()) != 1 || ts.removePicture([]byte("none")) {
		t.Error("covers")
	}
	// The padding: a small change fits it, keeping the size.
	ts.add(Title, "A title")
	b, err := ts.bytes()
	if err != nil || len(b) != len(m) {
		t.Errorf("%v: %d, was %d", err, len(b), len(m))
	}
	// Ones that can't be read.
	for _, c := range []struct {
		f  Field
		it []byte
	}{
		{Track, mp4Item("trkn", 1, []byte("3"))},
		{Compilation, mp4Item("cpil", 21, []byte{0, 1})},
		{Genre, mp4Item("gnre", 1, []byte{0, 1})},
		{Title, mp4Item("\xa9nam", 2, []byte{0, 'A'})},
		{Title, atom("\xa9nam")},
	} {
		ts := &mp4Tags{items: [][]byte{c.it}}
		if err := ts.check(c.f); err == nil || ts.values(c.f) != nil {
			t.Errorf("%s %q passed", c.f, c.it)
		}
	}
	ts = &mp4Tags{items: [][]byte{mp4Item("gnre", 0, []byte{0, 122}), mp4Item("gnre", 0, []byte{0, 200})}}
	if v := ts.values(Genre); !slices2(v, "Punk Rock", "genre 200") {
		t.Error(v)
	}
	for _, it := range []item{{Kind: itemComment, Data: title()}, {Kind: itemAtom, Data: []byte("short")}, {Kind: itemAtom, Data: title(), Index: 5}} {
		if err := ts.restore(it); err == nil {
			t.Errorf("restored %+v", it)
		}
	}
}

func title() []byte { return mp4Item("\xa9nam", 1, []byte("A")) }

// Chunk offsets past the moov move with it; those before it don't.
func TestMP4Offsets(t *testing.T) {
	m := moov([][]byte{stco(false, 10, 5000), stco(true, 20, 6000)}, 0, title())
	end := int64(1000 + len(m))
	ts, _, err := parseMP4(m, 1000)
	if err != nil {
		t.Fatal(err)
	}
	ts.add(Artist, "B")
	b, err := ts.bytes()
	if err != nil {
		t.Fatal(err)
	}
	delta := uint64(len(b) - len(m))
	again, _, err := parseMP4(b, 1000)
	if err != nil {
		t.Fatal(err)
	}
	var got []uint64
	for _, p := range again.tables {
		wide := string(b[p+4:p+8]) == "co64"
		for i := range 2 {
			if wide {
				got = append(got, binary.BigEndian.Uint64(b[p+16+8*i:]))
			} else {
				got = append(got, uint64(binary.BigEndian.Uint32(b[p+16+4*i:])))
			}
		}
	}
	if want := []uint64{10, 5000 + delta, 20, 6000 + delta}; !slices.Equal(got, want) || end > 5000 {
		t.Errorf("offsets %v, want %v", got, want)
	}
	// An offset pushed past what 32 bits hold is refused.
	m = moov([][]byte{stco(false, 1<<32-10)}, 0, title())
	ts, _, _ = parseMP4(m, 0)
	ts.add(Artist, "B")
	if _, err := ts.bytes(); err == nil {
		t.Error("an offset past 4 GB passed")
	}
}

// With udta before the track, the tables come after ilst in the moov: they
// move in it, and their offsets past the moov still move with it.
func TestMP4TablesAfterTags(t *testing.T) {
	trak := atom("trak", atom("mdia", atom("minf", atom("stbl", stco(false, 10, 5000)))))
	udta := atom("udta", atom("meta", []byte{0, 0, 0, 0}, atom("ilst", title())))
	m := atom("moov", udta, trak)
	ts, _, err := parseMP4(m, 100)
	if err != nil {
		t.Fatal(err)
	}
	ts.add(Artist, "B")
	b, err := ts.bytes()
	if err != nil {
		t.Fatal(err)
	}
	again, _, err := parseMP4(b, 100)
	if err != nil {
		t.Fatal(err)
	}
	p := again.tables[0]
	delta := uint32(len(b) - len(m))
	if a, z := binary.BigEndian.Uint32(b[p+16:]), binary.BigEndian.Uint32(b[p+20:]); a != 10 || z != 5000+delta {
		t.Errorf("offsets %d %d", a, z)
	}
	// Undone, the moov is back byte for byte.
	again.remove(Artist)
	*again.headSize() = ts.size
	back, err := again.bytes()
	if err != nil || !bytes.Equal(back, m) {
		t.Errorf("undo: %v, equal %v", err, bytes.Equal(back, m))
	}
}

// A file with no tags gets them, and what holds them; undo takes them all
// away again.
func TestMP4NoTagsYet(t *testing.T) {
	tables := [][]byte{stco(false, 10, 5000)}
	trak := atom("trak", atom("mdia", atom("minf", atom("stbl", tables...))))
	hdlr := atom("hdlr", make([]byte, 25))
	for name, m := range map[string][]byte{
		"no udta": atom("moov", trak),
		"no meta": atom("moov", atom("udta", atom("\xa9xyz", []byte("kept"))), trak),
		"no ilst": atom("moov", trak, atom("udta", atom("meta", []byte{0, 0, 0, 0}, hdlr))),
	} {
		t.Run(name, func(t *testing.T) {
			ts, _, err := parseMP4(m, 100)
			if err != nil {
				t.Fatal(err)
			}
			if b, err := ts.bytes(); err != nil || !bytes.Equal(b, m) {
				t.Fatalf("unchanged: %v", err)
			}
			size, none := *ts.headSize(), *ts.noBlock()
			ts.add(Title, "A")
			b, err := ts.bytes()
			if err != nil {
				t.Fatal(err)
			}
			again, n, err := parseMP4(b, 100)
			if err != nil || n != len(b) || !slices2(again.values(Title), "A") {
				t.Fatalf("%v %v", err, again)
			}
			p := again.tables[0]
			if z := binary.BigEndian.Uint32(b[p+20:]); z != 5000+uint32(len(b)-len(m)) {
				t.Errorf("offset %d", z)
			}
			again.remove(Title)
			*again.headSize(), *again.noBlock() = size, none
			if back, err := again.bytes(); err != nil || !bytes.Equal(back, m) {
				t.Errorf("undo: %v", err)
			}
			// An undo that doesn't match what was made is refused.
			again.add(Artist, "B")
			if _, err := again.bytes(); err == nil {
				t.Error("tags left in what was to be taken away")
			}
		})
	}
}

func TestRealM4ANoTags(t *testing.T) {
	ff, fp := realTools(t)
	dir := t.TempDir()
	w := Writer{Probe: probe.Prober{FFprobe: fp}, Decode: decoder(ff)}
	for _, f := range []string{"mov", "ipod"} {
		src := filepath.Join(dir, f+".m4a")
		run(t, ff, "-f", "lavfi", "-i", "sine=d=1", "-c:a", "aac", "-map_metadata", "-1", "-fflags", "+bitexact", "-f", f, src)
		ctx := context.Background()
		orig, _ := os.ReadFile(src)
		in, err := w.Probe.Probe(ctx, src)
		if err != nil {
			t.Fatal(err)
		}
		u, got, err := w.Write(ctx, src, in, Edit{Changes: []Change{{Title, "White Flag"}, {Track, "1"}}}, nil)
		if err != nil || got.Tags.Title != "White Flag" || got.Tags.Track != 1 {
			t.Fatalf("%s: %v %+v", f, err, got.Tags)
		}
		if err := w.Revert(ctx, src, u, dir); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(src); !bytes.Equal(b, orig) {
			t.Errorf("%s: not back as it was", f)
		}
	}
}

// A track's own cover is read as a JPEG's or PNG's bytes, for a player that
// shows a cover.jpg beside the tracks; none, or tags that can't be read, give
// nil.
func TestCoverPicture(t *testing.T) {
	ff, fp := realTools(t)
	dir := t.TempDir()
	ctx := context.Background()
	w := Writer{Probe: probe.Prober{FFprobe: fp}, Decode: decoder(ff)}
	jpg, png := filepath.Join(dir, "c.jpg"), filepath.Join(dir, "c.png")
	write(t, jpg, tinyJPEG)
	write(t, png, tinyPNG)
	flac, mp, m4a := filepath.Join(dir, "a.flac"), filepath.Join(dir, "a.mp3"), filepath.Join(dir, "a.m4a")
	makeFLAC(t, ff, flac, []string{"TITLE=A"})
	mp3(t, ff, mp, nil)
	run(t, ff, append(append([]string{"-f", "lavfi", "-i", "sine=d=1"}, fixtureTags...), "-c:a", "aac", m4a)...)
	for _, f := range []string{flac, mp, m4a} {
		if CoverPicture(f) != nil {
			t.Errorf("%s: a cover before one was added", f)
		}
		cover := jpg
		if f == m4a {
			cover = png
		}
		in, _ := w.Probe.Probe(ctx, f)
		if _, _, err := w.Write(ctx, f, in, Edit{Cover: cover}, nil); err != nil {
			t.Fatal(err)
		}
	}
	for f, want := range map[string][]byte{flac: tinyJPEG, mp: tinyJPEG, m4a: tinyPNG} {
		if got := CoverPicture(f); !bytes.Equal(got, want) {
			t.Errorf("%s: %d bytes, want %d", f, len(got), len(want))
		}
	}
	// A PNG whose data happens to hold a JPEG's first bytes comes out whole,
	// not from those bytes on.
	marked := filepath.Join(dir, "marked.png")
	pic := append(append([]byte{}, tinyPNG...), 0, 0, 0, 3, 't', 'E', 'X', 't', 0xff, 0xd8, 0xff, 0, 0, 0, 0)
	write(t, marked, pic)
	for _, f := range []string{flac, mp, m4a} {
		in, _ := w.Probe.Probe(ctx, f)
		if _, _, err := w.Write(ctx, f, in, Edit{Cover: marked}, nil); err != nil {
			t.Fatal(err)
		}
		if got := CoverPicture(f); !bytes.Equal(got, pic) {
			t.Errorf("%s: % x", f, got)
		}
	}
	if CoverPicture(filepath.Join(dir, "none.flac")) != nil || CoverPicture(jpg) != nil {
		t.Error("a cover from a file that isn't there, or isn't a track")
	}
}

// Each kind of tag's picture is read from where its data starts, by the type
// it gives, and nothing after it.
func TestCoverPictureParts(t *testing.T) {
	j := []byte{0xff, 0xd8, 0xff, 0xe0, 1, 2}
	png := []byte{0x89, 'P', 'N', 'G', 0xff, 0xd8, 0xff}
	m := &mp4Tags{}
	two := mp4Item("covr", 0, []byte("text"))
	two = append(two, mp4Item("covr", 13, j)[8:]...) // a second data atom in the same item
	binary.BigEndian.PutUint32(two, uint32(len(two)))
	if kind, got := m.picData(two); kind != "jpeg" || !bytes.Equal(got, j) {
		t.Errorf("two pictures: %s % x", kind, got)
	}
	if kind, got := m.picData(mp4Item("covr", 14, png)); kind != "png" || !bytes.Equal(got, png) {
		t.Errorf("png: %s % x", kind, got)
	}
	bad := append([]byte{}, mp4Item("covr", 13, j)[:8]...)
	bad = append(bad, 0, 0, 0, 99, 'd', 'a', 't', 'a', 0, 0, 0, 13, 0, 0, 0, 0)
	if kind, got := m.picData(bad); kind != "" || got != nil {
		t.Errorf("% x: % x", bad, got)
	}
	f := &flacTags{}
	block := f.addPicture(picture{mime: "image/jpeg", data: j})
	if kind, got := f.picData(block); kind != "jpeg" || !bytes.Equal(got, j) {
		t.Errorf("flac: % x", got)
	}
	for _, bad := range [][]byte{f.addPicture(picture{mime: "image/gif", data: png}), block[:6], block[:14], block[:len(block)-1]} {
		if _, got := f.picData(bad); got != nil {
			t.Errorf("flac % x: % x", bad, got)
		}
	}
	for _, ver := range []byte{2, 3, 4} {
		id := &id3Tags{ver: ver}
		for mime, data := range map[string][]byte{"image/jpeg": j, "image/png": png} {
			if kind, got := id.picData(id.addPicture(picture{mime: mime, data: data})); kind == "" || !bytes.Equal(got, data) {
				t.Errorf("v2.%d %s: % x", ver, mime, got)
			}
		}
		if ver > 2 {
			if kind, _ := id.picData(id.addPicture(picture{mime: "image/gif", data: png})); kind != "" {
				t.Errorf("v2.%d: a GIF taken", ver)
			}
		}
	}
	// UTF-16 descriptions end with two NULs; one that doesn't end gives none.
	if got := afterText(1, []byte{'a', 0, 0, 0, 0xff, 0xd8}); !bytes.Equal(got, []byte{0xff, 0xd8}) {
		t.Errorf("utf-16: % x", got)
	}
	if afterText(1, []byte{'a', 0}) != nil || afterText(0, []byte{'a'}) != nil {
		t.Error("an unended description")
	}
	id := &id3Tags{ver: 3}
	fr := id.frame("APIC", append([]byte{1}, "image/jpeg\x00\x03a\x00"...)) // a UTF-16 description that doesn't end
	if kind, got := id.picData(fr); kind != "" || got != nil {
		t.Errorf("unended: %s % x", kind, got)
	}
}

// id3v1 is an ID3v1 tag: what old MP3s often carry at their end, alone.
func id3v1(title, artist, album, year, comment string, track, genre byte) []byte {
	field := func(s string, n int) []byte { return append([]byte(s), make([]byte, n-len(s))...) }
	b := append([]byte("TAG"), field(title, 30)...)
	b = append(b, field(artist, 30)...)
	b = append(b, field(album, 30)...)
	b = append(b, field(year, 4)...)
	b = append(b, field(comment, 28)...)
	return append(b, 0, track, genre) // ID3v1.1: the track number after the comment
}

// An MP3 tagged only at its end still reads as it did after a change, and is
// put back byte for byte; one with a damaged frame is checked by what
// decodes of it.
func TestOldMP3s(t *testing.T) {
	ff, fp := realTools(t)
	dir := t.TempDir()
	ctx := context.Background()
	anyway := func(ctx context.Context, path string) ([]byte, error) {
		return encode.AudioHashAnyway(ctx, nil, ff, path)
	}
	w := Writer{Probe: probe.Prober{FFprobe: fp}, Decode: decoder(ff), DecodeAnyway: anyway}

	old := filepath.Join(dir, "old.mp3")
	mp3(t, ff, old, nil)
	b, _ := os.ReadFile(old)
	write(t, old, append(b, id3v1("One Week", "Barenaked Ladies", "Stunt", "1998", "Ripped by EAC", 7, 20)...))
	orig, _ := os.ReadFile(old)
	in, _ := w.Probe.Probe(ctx, old)
	if in.Tags.Title != "One Week" {
		t.Fatalf("the fixture's end tag isn't read: %+v", in.Tags)
	}
	u, got, err := w.Write(ctx, old, in, Edit{Changes: []Change{{AlbumArtist, "Barenaked Ladies"}, {Disc, "1"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if g := got.Tags; g.Title != "One Week" || g.Artist != "Barenaked Ladies" || g.Album != "Stunt" || g.Year != 1998 ||
		g.Genre != "Alternative" || g.AlbumArtist != "Barenaked Ladies" || g.Track != 7 || g.Disc != 1 ||
		got.Raw["comment"] != "Ripped by EAC" || !u.Comment {
		t.Errorf("%+v %q %v", g, got.Raw["comment"], u.Comment)
	}
	if !hasID3v1(old) {
		t.Error("the end tag went")
	}
	if err := w.Revert(ctx, old, u, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(old); !bytes.Equal(after, orig) {
		t.Error("not put back byte for byte")
	}

	// Both tags: ffmpeg reads only the ID3v2 one, so nothing of the end tag is
	// carried; a field the fix sets isn't carried either, nor one the ID3v2
	// tag has.
	both := filepath.Join(dir, "both.mp3")
	mp3(t, ff, both, id3(3, 16, textFrame(3, "TIT2", "Front"), textFrame(3, "TPE1", "Front Artist")))
	b, _ = os.ReadFile(both)
	write(t, both, append(b, id3v1("Back", "Back Artist", "Back Album", "1998", "Back comment", 7, 20)...))
	for _, e := range []Edit{{Changes: []Change{{Title, "New"}}}, {Changes: []Change{{Album, "New Album"}}}} {
		in, _ = w.Probe.Probe(ctx, both)
		u, got, err := w.Write(ctx, both, in, e, nil)
		g := got.Tags
		if err != nil || g.Artist != "Front Artist" || g.Year != 0 || got.Raw["comment"] != "" || u.Comment ||
			(g.Title != "New" && g.Album != "New Album") {
			t.Errorf("%+v: %v %+v %v", e, err, g, got.Raw)
		}
	}
	plain := filepath.Join(dir, "plain.mp3")
	mp3(t, ff, plain, nil)
	in, _ = w.Probe.Probe(ctx, plain)
	if u, _, err := w.Write(ctx, plain, in, Edit{Changes: []Change{{Title, "Only"}}}, nil); err != nil || len(u.Fields) != 1 {
		t.Errorf("no end tag: %v %v", err, u.Fields)
	}
	in, _ = w.Probe.Probe(ctx, old)
	if _, got, err := w.Write(ctx, old, in, Edit{Changes: []Change{{Title, "Two Weeks"}}}, nil); err != nil || got.Tags.Title != "Two Weeks" {
		t.Errorf("a field the end tag has, changed: %v %+v", err, got.Tags)
	}

	// A frame in the middle broken: a strict decode fails; what decodes is
	// compared instead, and only if that's allowed.
	broken := filepath.Join(dir, "broken.mp3")
	mp3(t, ff, broken, nil)
	b, _ = os.ReadFile(broken)
	for i := len(b) / 2; i < len(b)-4; i++ {
		if b[i] == 0xff && b[i+1]&0xe0 == 0xe0 {
			copy(b[i:], []byte{0xff, 0xff, 0xff, 0xff}) // a frame header that can't be
			break
		}
	}
	write(t, broken, b)
	if _, err := encode.AudioHash(ctx, nil, ff, broken); err == nil {
		t.Skip("this ffmpeg decodes the broken frame without complaint")
	}
	in, _ = w.Probe.Probe(ctx, broken)
	strict := Writer{Probe: w.Probe, Decode: decoder(ff)}
	if _, _, err := strict.Write(ctx, broken, in, Edit{Changes: []Change{{Title, "Fixed"}}}, nil); err == nil ||
		!strings.Contains(err.Error(), "can't be decoded to check it") || strings.Contains(err.Error(), "disk") ||
		strings.Contains(err.Error(), broken) {
		t.Errorf("strict: %v", err)
	}
	if _, got, err := w.Write(ctx, broken, in, Edit{Changes: []Change{{Title, "Fixed"}}}, nil); err != nil || got.Tags.Title != "Fixed" {
		t.Errorf("anyway: %v %+v", err, got.Tags)
	}
	if hasID3v1(filepath.Join(dir, "missing.mp3")) {
		t.Error("a missing file has an end tag")
	}
}

// The fallback decode, with fake decoders: used only when the strict one
// fails, and the two copies must still match; a failed check doesn't blame
// the disk.
func TestDecodeAnyway(t *testing.T) {
	ff, fp := realTools(t)
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "a.flac")
	makeFLAC(t, ff, path, []string{"TITLE=Zero"})
	in, err := probe.Prober{FFprobe: fp}.Probe(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	strict := func(context.Context, string) ([]byte, error) { return nil, errors.New("damaged") }
	calls := 0
	same := func(context.Context, string) ([]byte, error) { calls++; return []byte("x"), nil }
	differ := func(_ context.Context, p string) ([]byte, error) { return []byte(p), nil }
	w := Writer{Probe: probe.Prober{FFprobe: fp}, Decode: strict, DecodeAnyway: same}
	if _, _, err := w.Write(ctx, path, in, Edit{Changes: []Change{{Title, "One"}}}, nil); err != nil || calls != 2 {
		t.Errorf("same: %v, %d calls", err, calls)
	}
	in, _ = w.Probe.Probe(ctx, path)
	w.DecodeAnyway = differ
	_, _, err = w.Write(ctx, path, in, Edit{Changes: []Change{{Title, "Two"}}}, nil)
	if !errors.Is(err, ErrCheck) || strings.Contains(err.Error(), "disk") || !strings.Contains(err.Error(), "doesn't decode the same") {
		t.Errorf("differ: %v", err)
	}
	cancelled, stop := context.WithCancel(ctx)
	stop()
	w.DecodeAnyway = func(context.Context, string) ([]byte, error) { t.Error("no fallback after a cancel"); return nil, nil }
	if _, _, err := w.Write(cancelled, path, in, Edit{Changes: []Change{{Title, "Three"}}}, nil); err == nil {
		t.Error("written after a cancel")
	}
}

// A comment frame in each ID3v2 version and text encoding.
func TestAddComment(t *testing.T) {
	for _, c := range []struct {
		ver  byte
		text string
		want []byte
	}{
		{3, "Hi", []byte{0, 'X', 'X', 'X', 0, 'H', 'i'}},
		{3, "✓", []byte{1, 'X', 'X', 'X', 0xff, 0xfe, 0, 0, 0xff, 0xfe, 0x13, 0x27}},
		{4, "✓", append([]byte{3, 'X', 'X', 'X', 0}, "✓"...)},
		{2, "Hi", []byte{0, 'X', 'X', 'X', 0, 'H', 'i'}},
	} {
		ts := &id3Tags{ver: c.ver}
		ts.addComment(c.text)
		if !ts.hasComment() || !bytes.HasSuffix(ts.frames[0], c.want) || ts.frameID(ts.frames[0]) != ts.comm() {
			t.Errorf("%d %q: % x", c.ver, c.text, ts.frames)
		}
		ts.removeComments()
		if ts.hasComment() {
			t.Errorf("%d: still has a comment", c.ver)
		}
	}
}
