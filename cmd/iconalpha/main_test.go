package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// write writes a 2x2 PNG of one shade of grey (0 black, 255 white).
func write(t *testing.T, path string, grey byte) {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, 2, 2))
	for i := range img.Pix {
		img.Pix[i] = grey
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
}

func TestRun(t *testing.T) {
	dir := t.TempDir()
	k, w, out := filepath.Join(dir, "k.png"), filepath.Join(dir, "w.png"), filepath.Join(dir, "out.png")
	write(t, k, 0)
	write(t, w, 255)
	if err := run([]string{k, w, out}); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(f)
	_ = f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Errorf("background left in: alpha %d", a)
	}

	for name, args := range map[string][]string{
		"usage":       {k},
		"missing":     {filepath.Join(dir, "none.png"), w, out},
		"not a png":   {filepath.Join(dir, "bad.png"), w, out},
		"sizes":       {k, filepath.Join(dir, "big.png"), out},
		"can't write": {k, w, filepath.Join(dir, "no", "out.png")},
	} {
		if name == "not a png" {
			_ = os.WriteFile(args[0], []byte("x"), 0o644)
		}
		if name == "sizes" {
			f, _ := os.Create(args[1])
			_ = png.Encode(f, image.NewRGBA(image.Rect(0, 0, 3, 3)))
			_ = f.Close()
		}
		if err := run(args); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
