// Package mediatest builds receipt image fixtures with EXIF metadata.
package mediatest

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
)

// GPSMarker is embedded in fixture EXIF GPS data; processed output must not contain it.
const GPSMarker = "SECRET-GPS-52.5200N-13.4050E"

// EXIF returns a little-endian TIFF/EXIF block with an Orientation tag and a
// GPS IFD containing GPSMarker.
func EXIF(orientation uint16) []byte {
	le := binary.LittleEndian
	var b bytes.Buffer
	b.WriteString("II")
	_ = binary.Write(&b, le, uint16(42))
	_ = binary.Write(&b, le, uint32(8))
	_ = binary.Write(&b, le, uint16(2))
	entry := func(tag, typ uint16, count, value uint32) {
		_ = binary.Write(&b, le, tag)
		_ = binary.Write(&b, le, typ)
		_ = binary.Write(&b, le, count)
		_ = binary.Write(&b, le, value)
	}
	entry(0x0112, 3, 1, uint32(orientation))
	entry(0x8825, 4, 1, 38)
	_ = binary.Write(&b, le, uint32(0))
	_ = binary.Write(&b, le, uint16(1))
	entry(0x0012, 2, uint32(len(GPSMarker)+1), 56)
	_ = binary.Write(&b, le, uint32(0))
	b.WriteString(GPSMarker)
	b.WriteByte(0)
	return b.Bytes()
}

// Image is a w x h test image: red top-left quadrant, blue elsewhere.
func Image(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{0, 0, 255, 255}
			if x < w/2 && y < h/2 {
				c = color.RGBA{255, 0, 0, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// JPEGWithEXIF encodes img as JPEG and injects an APP1 EXIF segment.
func JPEGWithEXIF(img image.Image, exif []byte) []byte {
	var enc bytes.Buffer
	_ = jpeg.Encode(&enc, img, &jpeg.Options{Quality: 95})
	raw := enc.Bytes()
	payload := append([]byte("Exif\x00\x00"), exif...)
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(payload)+2))
	out := append([]byte{}, raw[:2]...)
	out = append(out, seg...)
	out = append(out, payload...)
	return append(out, raw[2:]...)
}
