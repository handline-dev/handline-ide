// Package shrink scales a saved PNG down to one pixel per point: an agent reads a picture at the size the screen shows it, since a
// device-pixel picture costs it several times the tokens for little more it can see.
package shrink

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
)

// File scales the PNG at file down by, averaging each block of pixels into one; by at or under 1, or a failure, leaves it as it was.
func File(file string, by float64) error {
	if by <= 1 {
		return nil
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	var out bytes.Buffer
	if err := png.Encode(&out, Image(img, by)); err != nil {
		return err
	}
	tmp := file + ".shrink"
	if err := os.WriteFile(tmp, out.Bytes(), 0o644); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, file)
}

// Image is img scaled down by, each pixel the average of the block of img it covers.
func Image(img image.Image, by float64) *image.RGBA {
	b := img.Bounds()
	src, ok := img.(*image.RGBA)
	if !ok || b.Min != (image.Point{}) {
		src = image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(src, src.Rect, img, b.Min, draw.Src)
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dw, dh := max(1, int(math.Round(float64(w)/by))), max(1, int(math.Round(float64(h)/by)))
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range dh {
		y0, y1 := span(y, h, dh)
		for x := range dw {
			x0, x1 := span(x, w, dw)
			var sum [4]int
			for sy := y0; sy < y1; sy++ {
				row := src.Pix[sy*src.Stride+x0*4 : sy*src.Stride+x1*4]
				for i := 0; i < len(row); i += 4 {
					sum[0] += int(row[i])
					sum[1] += int(row[i+1])
					sum[2] += int(row[i+2])
					sum[3] += int(row[i+3])
				}
			}
			n := (y1 - y0) * (x1 - x0)
			o := dst.PixOffset(x, y)
			for c := range 4 {
				dst.Pix[o+c] = uint8((sum[c] + n/2) / n)
			}
		}
	}
	return dst
}

// span is the source pixels [from, to) that destination pixel i of n covers out of size.
func span(i, size, n int) (int, int) {
	from, to := i*size/n, (i+1)*size/n
	return from, max(to, from+1)
}

// Density is how many pixels the PNG holds per point by the resolution it declares (144 dpi is 2), or 0 when it declares none.
func Density(raw []byte) float64 {
	const sig = 8
	for at := sig; at+12 <= len(raw); {
		n := int(binary.BigEndian.Uint32(raw[at:]))
		kind := string(raw[at+4 : at+8])
		if kind == "IDAT" || n < 0 || at+12+n > len(raw) {
			return 0
		}
		if kind == "pHYs" && n == 9 && raw[at+16] == 1 {
			perMeter := float64(binary.BigEndian.Uint32(raw[at+8:]))
			return math.Round(perMeter*0.0254/72*100) / 100
		}
		at += 12 + n
	}
	return 0
}
