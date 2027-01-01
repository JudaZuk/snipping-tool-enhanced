// SPDX-License-Identifier: Apache-2.0

package ocr

import (
	"image"
	"image/draw"
	"math"

	xdraw "golang.org/x/image/draw"
)

// maxEnhancedPixels keeps Enhanced OCR fast on large selections.
const maxEnhancedPixels = 20_000_000

// scaleFor is the factor an image is resized by before recognition. The
// engine reads text best at least ~10 px tall, so small images are enlarged;
// images over the engine's maximum size are reduced.
//
// Standard: 2× below 1600 px. Enhanced OCR: 3× below 1000 px and 2× below
// 2000 px, within maxEnhancedPixels.
func scaleFor(w, h int, maxDim uint32, enhanced bool) float64 {
	mx := float64(max(w, h))
	k := 1.0
	if enhanced {
		switch {
		case mx < 1000:
			k = 3
		case mx < 2000:
			k = 2
		}
		if px := float64(w) * float64(h) * k * k; k > 1 && px > maxEnhancedPixels {
			k = max(1, math.Sqrt(maxEnhancedPixels/(float64(w)*float64(h))))
		}
	} else if mx < 1600 {
		k = 2
	}
	if lim := float64(maxDim); lim > 0 && mx*k > lim {
		k = lim / mx
	}
	return k
}

// resize draws img on white (transparent areas become white) at factor k.
// Standard copies pixels (nearest neighbour); Enhanced OCR resizes smoothly
// (Catmull-Rom), so thin strokes such as commas keep their shape.
func resize(img image.Image, k float64, enhanced bool) *image.RGBA {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	src := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(src, src.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(src, src.Bounds(), img, b.Min, draw.Over)
	ow, oh := max(1, int(float64(w)*k)), max(1, int(float64(h)*k))
	if ow == w && oh == h {
		return src
	}
	out := image.NewRGBA(image.Rect(0, 0, ow, oh))
	if enhanced {
		xdraw.CatmullRom.Scale(out, out.Bounds(), src, src.Bounds(), draw.Src, nil)
		return out
	}
	for y := 0; y < oh; y++ {
		sy := min(h-1, int(float64(y)/k))
		for x := 0; x < ow; x++ {
			sx := min(w-1, int(float64(x)/k))
			copy(out.Pix[out.PixOffset(x, y):out.PixOffset(x, y)+4], src.Pix[src.PixOffset(sx, sy):src.PixOffset(sx, sy)+4])
		}
	}
	return out
}
