// Command receiptfixture renders realistic receipt photos for testing real
// vision-model OCR (make smoke-ocr-real, TestRealOllamaVision). It writes:
//
//	penny-receipt.jpg         the whole receipt
//	penny-receipt-part1.jpg   top part     } two overlapping "photos" of one
//	penny-receipt-part2.jpg   bottom part  } long receipt (overlap: 3 lines)
//
// Usage: go run ./tools/receiptfixture <output-dir>
package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"os"
	"path/filepath"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Lines of a German Penny receipt. Items sum exactly to SUMME (12,31):
// 1,99 + 4,49 - 0,50 + 1,00 + 3,45 + 2,38 + 0,25 - 0,75.
var receipt = []string{
	"        PENNY Markt GmbH",
	"   Hauptstr. 12, 10115 Berlin",
	"--------------------------------",
	"                            EUR",
	"Bio Blattspinat           1,99 A",
	"Wassermelone              4,49 A",
	"Preisvorteil             -0,50 A",
	"Bananen                   1,00 A",
	"  0,455 kg x 2,19 EUR/kg",
	"ToiPa 8x150Bl             3,45 B",
	"Milch 1,5%                2,38 A",
	"  2 x 1,19",
	"Pfand                     0,25 B",
	"Leergut                  -0,75 B",
	"--------------------------------",
	"SUMME                    12,31",
	"EC-Karte                 12,31",
	"MwSt A  7%  netto  7,57   0,53",
	"     B 19%  netto  2,48   0,47",
	"03.11.2026 18:32     Bon 4711",
}

func render(lines []string) ([]byte, error) {
	f, err := opentype.Parse(gomono.TTF)
	if err != nil {
		return nil, err
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 30, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil, err
	}
	const lineH, margin = 40, 36
	w := 34*18 + 2*margin
	h := len(lines)*lineH + 2*margin
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	// Slightly warm thermal-paper white.
	draw.Draw(img, img.Bounds(), &image.Uniform{color.RGBA{250, 248, 242, 255}}, image.Point{}, draw.Src)
	d := &font.Drawer{Dst: img, Src: image.NewUniform(color.RGBA{30, 30, 34, 255}), Face: face}
	for i, l := range lines {
		d.Dot = fixed.P(margin, margin+(i+1)*lineH-10)
		d.DrawString(l)
	}
	var b bytes.Buffer
	err = jpeg.Encode(&b, img, &jpeg.Options{Quality: 88})
	return b.Bytes(), err
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: receiptfixture <output-dir>")
		os.Exit(2)
	}
	dir := os.Args[1]
	if err := os.MkdirAll(dir, 0o755); err != nil {
		panic(err)
	}
	for name, lines := range map[string][]string{
		"penny-receipt.jpg":       receipt,
		"penny-receipt-part1.jpg": receipt[:12],
		"penny-receipt-part2.jpg": receipt[9:],
	} {
		data, err := render(lines)
		if err != nil {
			panic(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			panic(err)
		}
		fmt.Println(filepath.Join(dir, name), len(data), "bytes")
	}
}
