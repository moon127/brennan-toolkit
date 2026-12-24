package art

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	colour "image/color" //nolint:misspell // Go's own package
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
)

// picture is a w x h picture, as a JPEG or a PNG (see-through when alpha).
func picture(t *testing.T, w, h int, asPNG, alpha bool) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		for y := range h {
			c := colour.NRGBA{R: 200, G: 30, B: 30, A: 255}
			if alpha {
				c.A = 0
			}
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	var err error
	if asPNG {
		err = png.Encode(&b, img)
	} else {
		err = jpeg.Encode(&b, img, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func size(t *testing.T, b []byte) (string, int, int) {
	t.Helper()
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return kind, cfg.Width, cfg.Height
}

func TestFit(t *testing.T) {
	small := picture(t, 300, 200, false, false)
	if got, err := Fit(small, 500); err != nil || !bytes.Equal(got, small) {
		t.Errorf("a JPEG that fits isn't kept as it is: %v", err)
	}
	for _, c := range []struct {
		name         string
		in           []byte
		wantW, wantH int
	}{
		{"a wide JPEG", picture(t, 1000, 800, false, false), 500, 400},
		{"a tall JPEG", picture(t, 600, 1200, false, false), 250, 500},
		{"a small PNG", picture(t, 40, 30, true, false), 40, 30},
		{"a big PNG", picture(t, 1500, 1500, true, false), 500, 500},
		{"a thin line", picture(t, 2000, 1, true, false), 500, 1},
	} {
		got, err := Fit(c.in, 500)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if kind, w, h := size(t, got); kind != "jpeg" || w != c.wantW || h != c.wantH {
			t.Errorf("%s: %s %dx%d", c.name, kind, w, h)
		}
	}
	// A see-through PNG goes onto white, not black.
	got, err := Fit(picture(t, 10, 10, true, true), 500)
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(got))
	if err != nil {
		t.Fatal(err)
	}
	if r, _, _, _ := img.At(5, 5).RGBA(); r < 0xf000 {
		t.Errorf("see-through became %v", img.At(5, 5))
	}
}

func TestFitRefuses(t *testing.T) {
	huge := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 0x0d, 'I', 'H', 'D', 'R',
		0, 0x01, 0, 0, 0, 0x01, 0, 0, 8, 2, 0, 0, 0, 0, 0, 0, 0} // 65536 x 65536
	for name, b := range map[string][]byte{
		"not a picture": []byte("hello"),
		"a GIF":         []byte("GIF89a......"),
		"a broken JPEG": {0xff, 0xd8, 0xff, 0xe0, 0, 0},
		"a huge PNG":    huge,
		"a PNG cut off": picture(t, 600, 600, true, false)[:200],
	} {
		if _, err := Fit(b, 500); err == nil {
			t.Errorf("%s: no error", name)
		} else if strings.Contains(err.Error(), "%!") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// withExif is a JPEG with an EXIF orientation, in big- or little-endian TIFF.
func withExif(jpg []byte, turn uint16, little bool) []byte {
	var order binary.AppendByteOrder = binary.BigEndian
	tiff := []byte("MM\x00\x2a")
	if little {
		order, tiff = binary.LittleEndian, []byte("II\x2a\x00")
	}
	tiff = order.AppendUint32(tiff, 8)
	tiff = order.AppendUint16(tiff, 1)      // one tag
	tiff = order.AppendUint16(tiff, 0x0112) // Orientation
	tiff = order.AppendUint16(tiff, 3)      // SHORT
	tiff = order.AppendUint32(tiff, 1)      // one of them
	tiff = order.AppendUint16(tiff, turn)   // its value
	tiff = append(tiff, 0, 0, 0, 0, 0, 0)   // padding, no next folder
	seg := append([]byte("Exif\x00\x00"), tiff...)
	out := append([]byte{0xff, 0xd8, 0xff, 0xe1, byte((len(seg) + 2) >> 8), byte(len(seg) + 2)}, seg...)
	return append(out, jpg[2:]...)
}

// A phone's photo, turned by its EXIF orientation, comes out the right way
// up, even when it fits already.
func TestFitTurns(t *testing.T) {
	jpg := picture(t, 400, 200, false, false)
	for _, little := range []bool{false, true} {
		got, err := Fit(withExif(jpg, 6, little), 500)
		if err != nil {
			t.Fatal(err)
		}
		if _, w, h := size(t, got); w != 200 || h != 400 {
			t.Errorf("little %v: %dx%d", little, w, h)
		}
	}
	if turn, baseline := markers(withExif(jpg, 1, false)); turn != 1 || !baseline {
		t.Errorf("upright: %d %v", turn, baseline)
	}
	for _, bad := range [][]byte{withExif(jpg, 9, false), withExif(jpg, 6, false)[:30], {0xff, 0xd8, 0xff, 0xe1, 0, 1}} {
		if turn, _ := markers(bad); turn != 1 {
			t.Errorf("% x: %d", bad[:12], turn)
		}
	}
	if exifOrientation([]byte("XX\x00\x2a\x00\x00\x00\x08")) != 1 || exifOrientation([]byte("MM\x00\x2a\x00\x00\x00\xff")) != 1 ||
		exifOrientation(nil) != 1 {
		t.Error("bad TIFF data read as turned")
	}
	// Where the top-left pixel ends up for each orientation, in a 3 x 2 picture.
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	img.Set(0, 0, colour.White)
	for turn, at := range map[int]image.Point{1: {0, 0}, 2: {2, 0}, 3: {2, 1}, 4: {0, 1}, 5: {0, 0}, 6: {1, 0}, 7: {1, 2}, 8: {0, 2}} {
		out := orient(img, turn)
		if r, _, _, _ := out.At(at.X, at.Y).RGBA(); r != 0xffff {
			t.Errorf("turn %d: not at %v", turn, at)
		}
		if turn >= 5 && out.Bounds().Dx() != 2 {
			t.Errorf("turn %d: %v", turn, out.Bounds())
		}
	}
}

// A JPEG that fits is copied as it is only when it reads whole and is plain:
// a progressive one is saved again.
func TestFitChecksSmallJPEGs(t *testing.T) {
	jpg := picture(t, 100, 100, false, false)
	if _, err := Fit(jpg[:len(jpg)/2], 500); err == nil {
		t.Error("a JPEG cut short was used")
	}
	if _, baseline := markers(jpg); !baseline {
		t.Error("Go's JPEG isn't baseline")
	}
	progressive := bytes.Replace(jpg, []byte{0xff, 0xc0}, []byte{0xff, 0xc2}, 1)
	if _, baseline := markers(progressive); baseline {
		t.Error("a progressive JPEG read as baseline")
	}
}

// The memory a picture would take is what's limited: a 16-bit PNG counts
// twice what an 8-bit one does.
func TestFitBudget(t *testing.T) {
	header := func(w, h uint32, depth byte) []byte {
		b := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 0x0d, 'I', 'H', 'D', 'R'}
		b = binary.BigEndian.AppendUint32(b, w)
		b = binary.BigEndian.AppendUint32(b, h)
		b = append(b, depth, 6, 0, 0, 0)
		return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[12:])) // the header's own check
	}
	if _, err := Fit(header(5000, 5000, 16), 500); err == nil || !strings.Contains(err.Error(), "too big") {
		t.Errorf("16-bit: %v", err)
	}
	if _, err := Fit(header(5000, 5000, 8), 500); err == nil || strings.Contains(err.Error(), "too big") {
		t.Errorf("8-bit: %v", err)
	}
	if decodedBytes(10, 10, colour.GrayModel) != 100 || decodedBytes(10, 10, colour.Gray16Model) != 200 {
		t.Error("grey sizes")
	}
}
