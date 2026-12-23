// Command iconalpha writes a PNG with transparency from two PNGs of the same
// drawing on black and on white: scripts/icons.sh uses it (D51).
//
//	go run ./cmd/iconalpha ON-BLACK.png ON-WHITE.png OUT.png
package main

import (
	"fmt"
	"image"
	"image/png"
	"os"

	"github.com/moon127/brennan-toolkit/internal/icon"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "iconalpha:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 3 {
		return fmt.Errorf("usage: iconalpha ON-BLACK.png ON-WHITE.png OUT.png")
	}
	var in [2]image.Image
	for i, p := range args[:2] {
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		in[i], err = png.Decode(f)
		_ = f.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
	}
	img, err := icon.Unflatten(in[0], in[1])
	if err != nil {
		return err
	}
	f, err := os.Create(args[2])
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
