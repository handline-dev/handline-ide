package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A wide picture becomes its centre square at 64 px: the red sides are cut, the blue middle kept.
func TestIconFromFileIsTheCentreSquareShrunk(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 300, 100))
	for y := range 100 {
		for x := range 300 {
			c := color.NRGBA{R: 255, A: 255}
			if x >= 100 && x < 200 {
				c = color.NRGBA{B: 255, A: 255}
			}
			src.SetNRGBA(x, y, c)
		}
	}
	path := filepath.Join(t.TempDir(), "wide.png")
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	url, err := iconFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(url, "data:image/png;base64,"))
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != iconPx || b.Dy() != iconPx {
		t.Fatalf("size %v", b)
	}
	for _, p := range []image.Point{{0, 0}, {63, 63}, {32, 32}} {
		if r, _, b, _ := img.At(p.X, p.Y).RGBA(); r != 0 || b>>8 != 255 {
			t.Fatalf("pixel %v is not the blue centre: %v", p, img.At(p.X, p.Y))
		}
	}
	if _, err := iconFromFile(filepath.Join(t.TempDir(), "none.png")); err == nil {
		t.Fatal("a missing file made an icon")
	}
}
