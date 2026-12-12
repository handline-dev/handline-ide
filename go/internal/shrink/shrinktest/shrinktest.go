// Package shrinktest holds the pictures tests of a shrunk capture start from.
package shrinktest

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"testing"
)

// Retina is a 40x20 black and white checker PNG that declares 144 dpi, as screencapture writes on a Retina screen.
func Retina(t *testing.T) []byte {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, 40, 20))
	for y := range 20 {
		for x := range 40 {
			if (x+y)%2 == 0 {
				img.Pix[y*img.Stride+x] = 255
			}
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	raw := b.Bytes()
	data := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, 5669), 5669)
	chunk := append(binary.BigEndian.AppendUint32(nil, 9), append([]byte("pHYs"), append(data, 1)...)...)
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(chunk[4:]))
	const ihdrEnd = 8 + 25
	return append(append(append([]byte{}, raw[:ihdrEnd]...), chunk...), raw[ihdrEnd:]...)
}
