package icon

import (
	"image"
	"image/png"
	"os"
	"testing"
)

// px is a pixel: red, green, blue, alpha.
type px [4]int

// over draws c over a solid background bg, as Quick Look does.
func over(c px, bg int) [4]byte {
	mix := func(v int) byte { return byte((v*c[3] + bg*(255-c[3])) / 255) }
	return [4]byte{mix(c[0]), mix(c[1]), mix(c[2]), 255}
}

func TestUnflatten(t *testing.T) {
	want := []px{
		{0, 0, 0, 0},        // clear: a corner
		{35, 128, 138, 255}, // solid: the tile
		{0, 0, 0, 90},       // a shadow
		{200, 100, 50, 128}, // an anti-aliased edge
	}
	k := image.NewRGBA(image.Rect(0, 0, len(want), 1))
	w := image.NewRGBA(k.Bounds())
	for x, c := range want {
		o, b := over(c, 0), over(c, 255)
		copy(k.Pix[x*4:], o[:])
		copy(w.Pix[x*4:], b[:])
	}
	got, err := Unflatten(k, w)
	if err != nil {
		t.Fatal(err)
	}
	near := func(a byte, b int) bool { return int(a)-b < 3 && b-int(a) < 3 }
	for x, c := range want {
		g := got.Pix[x*4 : x*4+4]
		if !near(g[3], c[3]) || c[3] > 0 && (!near(g[0], c[0]) || !near(g[1], c[1]) || !near(g[2], c[2])) {
			t.Errorf("pixel %d: %v, want %v", x, g, c)
		}
	}
	if _, err := Unflatten(k, image.NewRGBA(image.Rect(0, 0, 1, 1))); err == nil {
		t.Error("different sizes")
	}
}

// The committed icon has clear corners around its tile, a soft shadow below
// it, and a solid middle (scripts/icons.sh).
func TestCommittedIcon(t *testing.T) {
	f, err := os.Open("../../assets/icon.png")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil || img.Bounds().Dx() != 1024 {
		t.Fatalf("%v %v", img, err)
	}
	alpha := func(x, y int) uint32 { _, _, _, a := img.At(x, y).RGBA(); return a >> 8 }
	if a := alpha(0, 0); a != 0 {
		t.Errorf("corner alpha %d", a)
	}
	if a := alpha(512, 512); a != 255 {
		t.Errorf("middle alpha %d", a)
	}
	if a := alpha(512, 935); a == 0 || a == 255 {
		t.Errorf("shadow alpha %d", a)
	}
}
