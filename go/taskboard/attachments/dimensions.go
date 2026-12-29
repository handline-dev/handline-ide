package attachments

import (
	"encoding/binary"
	"image"
	"io"
	"os"
)

// headSize is how much of the file the size is read from: a JPEG's Exif orientation sits near the start of its segment, before its picture.
const headSize = 64 << 10

// headOf is the first headSize bytes of the file at path; nil when it cannot be read.
func headOf(path string) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	head, err := io.ReadAll(io.LimitReader(f, headSize))
	if err != nil {
		return nil
	}
	return head
}

// dimensions is the picture's width and height as it is drawn, from its header; 0, 0 when it cannot be read. A JPEG whose Exif
// orientation turns it a quarter round (5 to 8) is drawn with the two swapped, as browsers and phones do.
func dimensions(path, mime string) (w, h int) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	head := make([]byte, headSize)
	n, err := io.ReadFull(f, head)
	if err != nil && err != io.ErrUnexpectedEOF {
		return 0, 0
	}
	head = head[:n]
	if mime == "image/webp" {
		return webpSize(head)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return 0, 0
	}
	cfg, _, err := image.DecodeConfig(f) // png, jpeg and gif are registered by get.go's imports
	if err != nil {
		return 0, 0
	}
	if mime == "image/jpeg" && jpegOrientation(head) >= 5 {
		return cfg.Height, cfg.Width
	}
	return cfg.Width, cfg.Height
}

// webpSize reads a WebP file's first 30 bytes: its lossy (VP8), lossless (VP8L) or extended (VP8X) header.
func webpSize(b []byte) (w, h int) {
	if len(b) < 30 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return 0, 0
	}
	switch string(b[12:16]) {
	case "VP8 ":
		if b[23] == 0x9d && b[24] == 0x01 && b[25] == 0x2a {
			return int(binary.LittleEndian.Uint16(b[26:28]) & 0x3fff), int(binary.LittleEndian.Uint16(b[28:30]) & 0x3fff)
		}
	case "VP8L":
		if b[20] == 0x2f {
			bits := binary.LittleEndian.Uint32(b[21:25])
			return int(bits&0x3fff) + 1, int(bits>>14&0x3fff) + 1
		}
	case "VP8X":
		return int(uint32(b[24])|uint32(b[25])<<8|uint32(b[26])<<16) + 1, int(uint32(b[27])|uint32(b[28])<<8|uint32(b[29])<<16) + 1
	}
	return 0, 0
}

// jpegOrientation is the JPEG's Exif orientation, 2 to 8, read from the segments before its picture data; 1 for upright or none.
func jpegOrientation(b []byte) int {
	if len(b) < 4 || b[0] != 0xff || b[1] != 0xd8 {
		return 1
	}
	for i := 2; i+4 <= len(b) && b[i] == 0xff; {
		marker, n := b[i+1], int(binary.BigEndian.Uint16(b[i+2:]))
		if marker == 0xda || n < 2 { // the picture data starts: no Exif after it
			return 1
		}
		if seg := b[i+4 : min(i+2+n, len(b))]; marker == 0xe1 && len(seg) > 6 && string(seg[:6]) == "Exif\x00\x00" {
			o := exifOrientation(seg[6:])
			if o >= 2 && o <= 8 {
				return o
			}
			return 1
		}
		i += 2 + n
	}
	return 1
}

// exifOrientation is the Orientation tag (0x0112) of the TIFF block's first IFD, 0 when there is none.
func exifOrientation(t []byte) int {
	if len(t) < 8 {
		return 0
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 0
	}
	ifd := int(bo.Uint32(t[4:]))
	if ifd < 8 || ifd+2 > len(t) {
		return 0
	}
	for k, n := 0, int(bo.Uint16(t[ifd:])); k < n; k++ {
		e := ifd + 2 + 12*k
		if e+12 > len(t) {
			return 0
		}
		if bo.Uint16(t[e:]) == 0x0112 {
			return int(bo.Uint16(t[e+8:]))
		}
	}
	return 0
}
