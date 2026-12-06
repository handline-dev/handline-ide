package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif" // decoders for image.Decode
	_ "image/jpeg"
	"image/png"
	"os"
	"regexp"
)

// The workspace icon a picture makes, as the app makes it (apps/web/src/workspace/iconImage.ts): its centre square shrunk to iconPx
// square, a png data URL of at most iconMax bytes.
const (
	iconPx  = 64
	iconMax = 32 << 10
)

// iconName is an icon's name, which hl sends as it is even when a file has that name.
var iconName = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

// iconFromFile is the picture at path as a workspace icon.
func iconFromFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		return "", fmt.Errorf("%s is not a png, jpeg or gif picture: %w", path, err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, shrink(src, centreSquare(src.Bounds()), iconPx)); err != nil {
		return "", err
	}
	url := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	if len(url) > iconMax {
		return "", errors.New("the picture is too detailed for an icon")
	}
	return url, nil
}

// centreSquare is the largest centred square of b.
func centreSquare(b image.Rectangle) image.Rectangle {
	side := min(b.Dx(), b.Dy())
	x, y := b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2
	return image.Rect(x, y, x+side, y+side)
}

// shrink is square sq of img scaled to px square: each pixel the average of the source pixels it covers, the nearest one when it grows.
func shrink(img image.Image, sq image.Rectangle, px int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, px, px))
	side := sq.Dx()
	span := func(i int) (int, int) {
		lo, hi := i*side/px, (i+1)*side/px
		return lo, max(hi, lo+1)
	}
	for oy := range px {
		y0, y1 := span(oy)
		for ox := range px {
			x0, x1 := span(ox)
			var r, g, b, a, n uint64
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					c := color.NRGBA64Model.Convert(img.At(sq.Min.X+x, sq.Min.Y+y)).(color.NRGBA64)
					r, g, b, a, n = r+uint64(c.R), g+uint64(c.G), b+uint64(c.B), a+uint64(c.A), n+1
				}
			}
			out.SetNRGBA(ox, oy, color.NRGBA{R: uint8(r / n >> 8), G: uint8(g / n >> 8), B: uint8(b / n >> 8), A: uint8(a / n >> 8)})
		}
	}
	return out
}
