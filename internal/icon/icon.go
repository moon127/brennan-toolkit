// Package icon recovers an image's transparency from two copies of it drawn
// on black and on white, for the app's icon (D51): macOS's Quick Look, which
// draws it without anything to install, draws onto a solid background.
package icon

import (
	"errors"
	"image"
	"image/draw"
)

// Unflatten returns the image that, drawn over black, gives onBlack and, over
// white, gives onWhite. A pixel's alpha is how little the background shows
// through, 1 - (white - black); its colour is what's left over black.
func Unflatten(onBlack, onWhite image.Image) (*image.NRGBA, error) {
	b := onBlack.Bounds()
	if b != onWhite.Bounds() {
		return nil, errors.New("the two images aren't the same size")
	}
	k, w := nrgba(onBlack), nrgba(onWhite)
	out := image.NewNRGBA(b)
	for i := 0; i < len(out.Pix); i += 4 {
		// Each of red, green and blue gives an estimate: take their average.
		d := (int(w.Pix[i]) - int(k.Pix[i]) + int(w.Pix[i+1]) - int(k.Pix[i+1]) + int(w.Pix[i+2]) - int(k.Pix[i+2])) / 3
		a := min(max(255-d, 0), 255)
		if a == 0 {
			continue // see-through: left all zero
		}
		for c := range 3 {
			out.Pix[i+c] = byte(min(int(k.Pix[i+c])*255/a, 255))
		}
		out.Pix[i+3] = byte(a)
	}
	return out, nil
}

// nrgba is img as straight (not premultiplied) 8-bit RGBA, from (0, 0).
func nrgba(img image.Image) *image.NRGBA {
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
	return out
}
