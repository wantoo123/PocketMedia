// Package qr renders QR codes as crisp bitmaps with a four-module quiet zone.
package qr

import (
	"fmt"
	"image"
	"image/color"

	qrlib "rsc.io/qr"
)

// Image encodes content at error-correction level M and returns a square
// image of about targetPx pixels, white with black modules.
func Image(content string, targetPx int) (image.Image, error) {
	if content == "" {
		return nil, fmt.Errorf("empty QR content")
	}
	if targetPx <= 0 {
		targetPx = 280
	}
	code, err := qrlib.Encode(content, qrlib.M)
	if err != nil {
		return nil, err
	}
	const quiet = 4
	modules := code.Size + quiet*2
	scale := targetPx / modules
	if scale < 1 {
		scale = 1
	}
	side := modules * scale
	img := image.NewRGBA(image.Rect(0, 0, side, side))
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	black := color.RGBA{R: 0, G: 0, B: 0, A: 255}
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			img.SetRGBA(x, y, white)
		}
	}
	for my := 0; my < code.Size; my++ {
		for mx := 0; mx < code.Size; mx++ {
			if !code.Black(mx, my) {
				continue
			}
			x0 := (mx + quiet) * scale
			y0 := (my + quiet) * scale
			for y := y0; y < y0+scale; y++ {
				for x := x0; x < x0+scale; x++ {
					img.SetRGBA(x, y, black)
				}
			}
		}
	}
	return img, nil
}
