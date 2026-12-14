// Package media normalizes uploaded receipts before they reach storage:
//
//   - the real type is sniffed from magic bytes (the client's Content-Type is
//     ignored); JPEG, PNG and WebP images and PDF documents are accepted
//   - images are checked for pixel bombs before decoding, auto-oriented from
//     EXIF, resized so the long edge is at most MaxEdge (1600px) and
//     re-encoded (WebP q78 by default, JPEG q78 fallback). Re-encoding from raw
//     pixels drops every metadata block: EXIF, GPS, XMP, ICC, maker notes.
//   - PDFs pass through unchanged after a size and magic check (PDF document
//     metadata is NOT stripped).
package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	_ "image/png" // register PNG decoder

	"github.com/gen2brain/webp"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // register WebP decoder
)

// Errors mapped to 415 / 413 / 422 by the API.
var (
	ErrUnsupported = errors.New("media: unsupported file type (JPEG, PNG, WebP or PDF required)")
	ErrHEIC        = errors.New("media: HEIC/HEIF is not supported; convert to JPEG on the device")
	ErrTooLarge    = errors.New("media: file too large")
	ErrTooManyPx   = errors.New("media: image dimensions too large")
	ErrCorrupt     = errors.New("media: file could not be decoded")
)

// Config controls processing.
type Config struct {
	MaxEdge     int    // default 1600
	Quality     int    // default 78
	Format      string // "webp" (default) or "jpeg"
	MaxBytes    int64  // per file, default 25 MiB
	MaxPixels   int64  // default 50 MP
	Concurrency int    // parallel decodes, default 2
}

// Result is a processed file ready for storage.
type Result struct {
	Data        []byte
	ContentType string
	Ext         string
	Width       int // 0 for PDFs
	Height      int
}

// Processor runs the pipeline with bounded concurrency (a 48 MP photo is
// ~190 MB of RGBA while decoding).
type Processor struct {
	cfg Config
	sem chan struct{}
}

// New returns a Processor with defaults applied.
func New(cfg Config) *Processor {
	if cfg.MaxEdge <= 0 {
		cfg.MaxEdge = 1600
	}
	if cfg.Quality <= 0 || cfg.Quality > 100 {
		cfg.Quality = 78
	}
	if cfg.Format != "jpeg" {
		cfg.Format = "webp"
	}
	if cfg.MaxBytes <= 0 {
		cfg.MaxBytes = 25 << 20
	}
	if cfg.MaxPixels <= 0 {
		cfg.MaxPixels = 50_000_000
	}
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 2
	}
	return &Processor{cfg: cfg, sem: make(chan struct{}, cfg.Concurrency)}
}

// MaxBytes is the per-file upload limit.
func (p *Processor) MaxBytes() int64 { return p.cfg.MaxBytes }

// Sniff classifies data by magic bytes.
func Sniff(data []byte) (string, error) {
	switch {
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}):
		return "image/jpeg", nil
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png", nil
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "image/webp", nil
	case bytes.HasPrefix(data, []byte("%PDF-")):
		return "application/pdf", nil
	case len(data) >= 12 && string(data[4:8]) == "ftyp":
		switch string(data[8:12]) {
		case "heic", "heix", "hevc", "hevx", "heim", "heis", "mif1", "msf1", "avif":
			return "", ErrHEIC
		}
	}
	return "", ErrUnsupported
}

// Process validates and normalizes one uploaded file.
func (p *Processor) Process(ctx context.Context, data []byte) (Result, error) {
	if int64(len(data)) > p.cfg.MaxBytes {
		return Result{}, ErrTooLarge
	}
	kind, err := Sniff(data)
	if err != nil {
		return Result{}, err
	}
	if kind == "application/pdf" {
		if !bytes.Contains(data[max(0, len(data)-2048):], []byte("%%EOF")) {
			return Result{}, ErrCorrupt
		}
		return Result{Data: data, ContentType: kind, Ext: "pdf"}, nil
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Result{}, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > p.cfg.MaxPixels {
		return Result{}, ErrTooManyPx
	}

	select {
	case p.sem <- struct{}{}:
		defer func() { <-p.sem }()
	case <-ctx.Done():
		return Result{}, ctx.Err()
	}

	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return Result{}, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	orientation := 1
	if kind == "image/jpeg" {
		orientation = jpegOrientation(data)
	}
	// Scale straight from the decoded image (YCbCr fast path) into a small
	// RGBA, then rotate the small copy: rotation preserves the long edge, so
	// the result is identical while peak memory stays near the decoded size.
	img := orient(resize(src, p.cfg.MaxEdge), orientation)
	flattenOnWhite(img)

	var buf bytes.Buffer
	res := Result{Width: img.Bounds().Dx(), Height: img.Bounds().Dy()}
	if p.cfg.Format == "jpeg" {
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: p.cfg.Quality})
		res.ContentType, res.Ext = "image/jpeg", "jpg"
	} else {
		err = webp.Encode(&buf, img, webp.Options{Quality: p.cfg.Quality, Method: 4})
		res.ContentType, res.Ext = "image/webp", "webp"
	}
	if err != nil {
		return Result{}, fmt.Errorf("media: encode: %w", err)
	}
	res.Data = buf.Bytes()
	return res, nil
}

func toRGBA(src image.Image) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst
}

// orient applies an EXIF orientation (1..8) so pixels are upright.
func orient(src *image.RGBA, o int) *image.RGBA {
	if o <= 1 || o > 8 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var dx, dy int
			switch o {
			case 2: // mirror horizontal
				dx, dy = w-1-x, y
			case 3: // rotate 180
				dx, dy = w-1-x, h-1-y
			case 4: // mirror vertical
				dx, dy = x, h-1-y
			case 5: // transpose
				dx, dy = y, x
			case 6: // rotate 90 CW
				dx, dy = h-1-y, x
			case 7: // transverse
				dx, dy = h-1-y, w-1-x
			case 8: // rotate 90 CCW
				dx, dy = y, w-1-x
			}
			si := src.PixOffset(x, y)
			di := dst.PixOffset(dx, dy)
			copy(dst.Pix[di:di+4], src.Pix[si:si+4])
		}
	}
	return dst
}

func resize(src image.Image, maxEdge int) *image.RGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if w <= maxEdge && h <= maxEdge {
		return toRGBA(src)
	}
	var nw, nh int
	if w >= h {
		nw, nh = maxEdge, max(1, int(int64(h)*int64(maxEdge)/int64(w)))
	} else {
		nh, nw = maxEdge, max(1, int(int64(w)*int64(maxEdge)/int64(h)))
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Src, nil)
	return dst
}

// flattenOnWhite composites transparent pixels onto white (receipt paper).
func flattenOnWhite(img *image.RGBA) {
	for i := 0; i+3 < len(img.Pix); i += 4 {
		a := img.Pix[i+3]
		if a == 255 {
			continue
		}
		for c := 0; c < 3; c++ {
			// premultiplied: out = c + (255 - a)
			img.Pix[i+c] = uint8(min(255, int(img.Pix[i+c])+int(255-a)))
		}
		img.Pix[i+3] = 255
	}
}
