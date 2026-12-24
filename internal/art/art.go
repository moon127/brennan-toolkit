// Package art makes an album's cover fit a player: a JPEG no bigger than the
// player shows well. It's done in Go, as our ffmpeg makes no pictures (D4).
package art

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	colour "image/color" //nolint:misspell // Go's own package
	"image/jpeg"
	_ "image/png" // covers may be PNGs
	"net/http"

	"golang.org/x/image/draw"
)

// MaxBytes is the most memory a picture may take once decoded (a 6000 x 6000
// colour picture, more than a cover scan needs; half that for a 16-bit PNG):
// a bigger one would take too much memory and time on a small computer.
const MaxBytes = 6000 * 6000 * 4

// decodedBytes is about how much memory a w x h picture of model m takes.
func decodedBytes(w, h int, m colour.Model) int64 {
	per := int64(4)
	switch m {
	case colour.RGBA64Model, colour.NRGBA64Model:
		per = 8
	case colour.GrayModel:
		per = 1
	case colour.Gray16Model:
		per = 2
	}
	return int64(w) * int64(h) * per
}

// Fit gives the picture b as a JPEG within side x side pixels: b itself when it
// is a plain JPEG (baseline, colour or grey, as any player can show) that fits
// already, is the right way up and reads whole (copied as it is), else
// made smaller to fit, keeping its shape, turned the way its EXIF orientation
// says (as a phone's photo of a sleeve may need), and saved as a JPEG. It's an
// error if b isn't a JPEG or PNG that can be read.
func Fit(b []byte, side int) ([]byte, error) {
	kind := http.DetectContentType(b)
	if kind != "image/jpeg" && kind != "image/png" {
		return nil, errors.New("it isn't a JPEG or PNG picture")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	turn, baseline := 1, false
	if kind == "image/jpeg" {
		turn, baseline = markers(b)
	}
	switch {
	case err != nil:
		return nil, fmt.Errorf("it can't be read as a picture: %w", err)
	case cfg.Width <= 0 || cfg.Height <= 0 || decodedBytes(cfg.Width, cfg.Height, cfg.ColorModel) > MaxBytes:
		return nil, fmt.Errorf("it's %d x %d pixels, too big to make smaller here", cfg.Width, cfg.Height)
	}
	img, _, err := image.Decode(bytes.NewReader(b)) // read whole, even to be copied as it is
	if err != nil {
		return nil, fmt.Errorf("it can't be read as a picture: %w", err)
	}
	if plain := cfg.ColorModel == colour.YCbCrModel || cfg.ColorModel == colour.GrayModel; kind == "image/jpeg" &&
		baseline && plain && turn == 1 && cfg.Width <= side && cfg.Height <= side {
		return b, nil
	}
	w, h := cfg.Width, cfg.Height
	if w > side || h > side { // scaled to fit: the longer side becomes side
		if w >= h {
			w, h = side, max(1, h*side/cfg.Width)
		} else {
			w, h = max(1, w*side/cfg.Height), side
		}
	}
	src := img
	if cfg.Width > 2*w && cfg.Height > 2*h { // a quick first step for a big picture, then a careful one
		half := image.NewRGBA(image.Rect(0, 0, 2*w, 2*h))
		draw.Draw(half, half.Bounds(), image.White, image.Point{}, draw.Src)
		draw.ApproxBiLinear.Scale(half, half.Bounds(), img, img.Bounds(), draw.Over, nil)
		src = half
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Bounds(), image.White, image.Point{}, draw.Src) // a see-through PNG goes onto white
	draw.CatmullRom.Scale(out, out.Bounds(), src, src.Bounds(), draw.Over, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, orient(out, turn), &jpeg.Options{Quality: 90}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// markers reads a JPEG's EXIF orientation (1 to 8; 1, the right way up, if
// it gives none) and whether it's baseline (SOF0 or SOF1, not progressive).
func markers(b []byte) (turn int, baseline bool) {
	turn = 1
	for i := 2; i+4 <= len(b) && b[i] == 0xff; {
		marker, n := b[i+1], int(b[i+2])<<8|int(b[i+3])
		if marker == 0xda || n < 2 || i+2+n > len(b) { // the picture itself starts: no more markers
			break
		}
		switch seg := b[i+4 : i+2+n]; {
		case marker == 0xe1 && bytes.HasPrefix(seg, []byte("Exif\x00\x00")):
			turn = exifOrientation(seg[6:])
		case marker == 0xc0 || marker == 0xc1:
			baseline = true
		}
		i += 2 + n
	}
	return turn, baseline
}

// exifOrientation reads the orientation from EXIF's TIFF data: its first
// folder of tags (IFD0), tag 0x0112.
func exifOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	at := int(order.Uint32(t[4:]))
	if at < 8 || at+2 > len(t) {
		return 1
	}
	n := int(order.Uint16(t[at:]))
	for e := at + 2; e+12 <= len(t) && e < at+2+12*n; e += 12 {
		if order.Uint16(t[e:]) == 0x0112 && order.Uint16(t[e+2:]) == 3 { // a SHORT
			if v := int(order.Uint16(t[e+8:])); v >= 1 && v <= 8 {
				return v
			}
		}
	}
	return 1
}

// orient turns and flips img as EXIF orientation turn says, to be the right
// way up.
func orient(img *image.RGBA, turn int) image.Image {
	if turn == 1 {
		return img
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	dw, dh := w, h
	if turn >= 5 { // a quarter turn: width and height swap
		dw, dh = h, w
	}
	out := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range dh {
		for x := range dw {
			var sx, sy int
			switch turn {
			case 2:
				sx, sy = w-1-x, y
			case 3:
				sx, sy = w-1-x, h-1-y
			case 4:
				sx, sy = x, h-1-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, h-1-x
			case 7:
				sx, sy = w-1-y, h-1-x
			default: // 8
				sx, sy = w-1-y, x
			}
			out.SetRGBA(x, y, img.RGBAAt(sx, sy))
		}
	}
	return out
}
