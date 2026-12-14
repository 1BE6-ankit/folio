package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	_ "golang.org/x/image/webp"
)

// tiffWithOrientationAndGPS builds a little-endian TIFF/EXIF block with
// Orientation and a GPS IFD holding a recognizable marker string.
func tiffWithOrientationAndGPS(orientation uint16, marker string) []byte {
	le := binary.LittleEndian
	var b bytes.Buffer
	b.WriteString("II")
	_ = binary.Write(&b, le, uint16(42))
	_ = binary.Write(&b, le, uint32(8)) // IFD0 at 8
	// IFD0: 2 entries -> 2 + 2*12 + 4 = 30 bytes, ends at 38
	_ = binary.Write(&b, le, uint16(2))
	writeEntry := func(tag, typ uint16, count, value uint32) {
		_ = binary.Write(&b, le, tag)
		_ = binary.Write(&b, le, typ)
		_ = binary.Write(&b, le, count)
		_ = binary.Write(&b, le, value)
	}
	writeEntry(0x0112, 3, 1, uint32(orientation)) // Orientation SHORT
	writeEntry(0x8825, 4, 1, 38)                  // GPS IFD pointer
	_ = binary.Write(&b, le, uint32(0))           // next IFD
	// GPS IFD at 38: 1 entry (GPSMapDatum ASCII) pointing at string data at 56
	_ = binary.Write(&b, le, uint16(1))
	writeEntry(0x0012, 2, uint32(len(marker)+1), 56)
	_ = binary.Write(&b, le, uint32(0))
	b.WriteString(marker)
	b.WriteByte(0)
	return b.Bytes()
}

// jpegWithEXIF encodes img and injects an APP1 EXIF segment after SOI.
func jpegWithEXIF(t *testing.T, img image.Image, exif []byte) []byte {
	t.Helper()
	var enc bytes.Buffer
	if err := jpeg.Encode(&enc, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	raw := enc.Bytes()
	payload := append([]byte("Exif\x00\x00"), exif...)
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(payload)+2))
	out := append([]byte{}, raw[:2]...)
	out = append(out, seg...)
	out = append(out, payload...)
	return append(out, raw[2:]...)
}

// quadrants: top-left red, rest blue.
func testImage(w, h int) *image.RGBA {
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

func isRed(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return r>>8 > 180 && g>>8 < 80 && b>>8 < 80
}

func TestEXIFStrippedOrientedAndResized(t *testing.T) {
	const marker = "SECRET-GPS-52.5200N-13.4050E"
	src := jpegWithEXIF(t, testImage(2000, 1000), tiffWithOrientationAndGPS(6, marker))
	if jpegOrientation(src) != 6 {
		t.Fatalf("fixture orientation = %d", jpegOrientation(src))
	}
	if !bytes.Contains(src, []byte(marker)) {
		t.Fatal("fixture must contain the GPS marker")
	}

	for _, format := range []string{"webp", "jpeg"} {
		t.Run(format, func(t *testing.T) {
			res, err := New(Config{Format: format}).Process(context.Background(), src)
			if err != nil {
				t.Fatal(err)
			}
			for _, needle := range []string{marker, "Exif", "EXIF", "XMP "} {
				if bytes.Contains(res.Data, []byte(needle)) {
					t.Fatalf("output still contains %q", needle)
				}
			}
			if format == "webp" && (res.ContentType != "image/webp" || string(res.Data[:4]) != "RIFF" || string(res.Data[8:12]) != "WEBP") {
				t.Fatalf("not a WebP: %s", res.ContentType)
			}
			if format == "jpeg" && jpegOrientation(res.Data) != 1 {
				t.Fatal("JPEG output must not carry an orientation tag")
			}
			// 2000x1000 rotated 90° CW = 1000x2000 portrait, long edge -> 1600.
			if res.Width != 800 || res.Height != 1600 {
				t.Fatalf("dims %dx%d want 800x1600", res.Width, res.Height)
			}
			out, _, err := image.Decode(bytes.NewReader(res.Data))
			if err != nil {
				t.Fatal(err)
			}
			if out.Bounds().Dx() != 800 || out.Bounds().Dy() != 1600 {
				t.Fatalf("decoded dims %v", out.Bounds())
			}
			// Rotating 90° CW moves the red top-left quadrant to the top-right.
			if !isRed(out.At(600, 200)) || isRed(out.At(200, 200)) {
				t.Fatal("orientation was not applied")
			}
		})
	}
}

func TestSmallImagesAreNotUpscaled(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, testImage(300, 200)); err != nil {
		t.Fatal(err)
	}
	res, err := New(Config{}).Process(context.Background(), b.Bytes())
	if err != nil || res.Width != 300 || res.Height != 200 {
		t.Fatalf("%dx%d %v", res.Width, res.Height, err)
	}
}

func TestOrientationAllEight(t *testing.T) {
	src := testImage(4, 2) // red at (0,0),(1,0)
	wantRed := map[int][2]int{1: {0, 0}, 2: {3, 0}, 3: {3, 1}, 4: {0, 1}, 5: {0, 0}, 6: {1, 0}, 7: {1, 3}, 8: {0, 3}}
	for o, p := range wantRed {
		out := orient(src, o)
		if !isRed(out.At(p[0], p[1])) {
			t.Errorf("orientation %d: expected red at %v", o, p)
		}
	}
}

func TestSniffAndRejections(t *testing.T) {
	p := New(Config{MaxBytes: 1 << 20, MaxPixels: 1000})
	heic := append([]byte{0, 0, 0, 24}, []byte("ftypheic\x00\x00\x00\x00mif1heic")...)
	if _, err := p.Process(context.Background(), heic); !errors.Is(err, ErrHEIC) {
		t.Fatalf("HEIC: %v", err)
	}
	if _, err := p.Process(context.Background(), []byte("GIF89a....")); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("GIF: %v", err)
	}
	if _, err := p.Process(context.Background(), bytes.Repeat([]byte{0xFF}, 2<<20)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("size: %v", err)
	}
	var b bytes.Buffer
	_ = png.Encode(&b, testImage(100, 100)) // 10,000 px > 1,000 limit
	if _, err := p.Process(context.Background(), b.Bytes()); !errors.Is(err, ErrTooManyPx) {
		t.Fatalf("pixel bomb: %v", err)
	}
	if _, err := p.Process(context.Background(), []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0}); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("truncated JPEG: %v", err)
	}
	pdf := []byte("%PDF-1.7\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n")
	res, err := p.Process(context.Background(), pdf)
	if err != nil || res.ContentType != "application/pdf" || !bytes.Equal(res.Data, pdf) {
		t.Fatalf("PDF passthrough: %v", err)
	}
	if _, err := p.Process(context.Background(), []byte("%PDF-1.7 truncated")); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("truncated PDF: %v", err)
	}
}

func TestMalformedEXIFIsIgnored(t *testing.T) {
	for _, exif := range [][]byte{nil, []byte("XX"), []byte("II\x2a\x00\xff\xff\xff\xff")} {
		src := jpegWithEXIF(t, testImage(40, 20), exif)
		if o := jpegOrientation(src); o != 1 {
			t.Fatalf("malformed EXIF -> %d", o)
		}
	}
}
