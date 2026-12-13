//go:build !cli

package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"

	"fyne.io/fyne/v2"
)

func appIcon() fyne.Resource {
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	blue := color.RGBA{R: 43, G: 101, B: 174, A: 255}
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			if (x >= 5 && x < 27 && y >= 10 && y < 24) || (x >= 9 && x < 23 && y >= 4 && y < 28) {
				img.Set(x, y, blue)
			}
			if x >= 11 && x < 21 && ((y >= 6 && y < 10) || (y >= 20 && y < 26)) {
				img.Set(x, y, white)
			}
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return fyne.NewStaticResource("cutsidecar.png", b.Bytes())
}
