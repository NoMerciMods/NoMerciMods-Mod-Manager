package main

import (
	"image"
	"image/color"
	"math"
)

// Smooth, metallic badge, with fractional-pixel bevels and 4x4 coverage
// sampling.  Composite premultiplied samples before converting to straight
// alpha, so transparent edges do not produce dark fringes on green or gold.
func badgeSurface(w, h int) *image.NRGBA {
	im := image.NewNRGBA(image.Rect(0, 0, w, h))
	if w < 2 || h < 2 {
		return im
	}
	radius := math.Min(float64(h)*.47, float64(w)*.47)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var r, g, b, n int
			for sy := 0; sy < 4; sy++ {
				for sx := 0; sx < 4; sx++ {
					xx := float64(x) + (float64(sx)+.5)/4
					yy := float64(y) + (float64(sy)+.5)/4
					dx := math.Min(xx, float64(w)-xx)
					dy := math.Min(yy, float64(h)-yy)
					d := math.Min(math.Min(dx, dy), radius-math.Hypot(math.Max(0, radius-dx), math.Max(0, radius-dy)))
					if d <= 0 {
						continue
					}
					t := yy / float64(h)
					var c color.NRGBA
					switch {
					case d < .7:
						c = themeRGB(112, 65, 10)
					case d < 1.5:
						c = themeMix(themeRGB(255, 244, 177), themeRGB(176, 110, 17), t)
					case d < 2.25:
						c = themeMix(themeRGB(208, 149, 34), themeRGB(255, 210, 93), t)
					default:
						// Broad soft highlight across the top, warm gold center, and amber base.
						switch {
						case t < .27:
							c = themeMix(themeRGB(255, 240, 167), themeRGB(255, 219, 112), t/.27)
						case t < .68:
							c = themeMix(themeRGB(255, 219, 112), themeRGB(232, 165, 41), (t-.27)/.41)
						default:
							c = themeMix(themeRGB(232, 165, 41), themeRGB(196, 118, 15), (t-.68)/.32)
						}
						if d < 3.25 {
							c = themeMix(themeRGB(255, 222, 122), c, d-2.25)
						}
					}
					r += int(c.R)
					g += int(c.G)
					b += int(c.B)
					n++
				}
			}
			if n > 0 {
				im.SetNRGBA(x, y, color.NRGBA{uint8((r + n/2) / n), uint8((g + n/2) / n), uint8((b + n/2) / n), uint8((n*255 + 8) / 16)})
			}
		}
	}
	return im
}
