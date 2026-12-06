package main

import (
	"image"
	"image/color"
	"math"
)

// Theme surfaces have a consistent pixel-width bevel at every window size.
// Transparent chamfers are rendered directly, never filled with a flat background.
type themeKind uint8

const (
	themePanel themeKind = iota
	themeOutline
	themeNav
	themeNavActive
	themeBadge
	themeSelection
	themeSave
	themeSaveHover
	themeStat
)

func themeMix(a, b color.NRGBA, t float64) color.NRGBA {
	t = math.Max(0, math.Min(1, t))
	f := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t + .5) }
	return color.NRGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), 255}
}
func themeRGB(r, g, b uint8) color.NRGBA { return color.NRGBA{r, g, b, 255} }
func themeMetal(v float64) color.NRGBA {
	stops := []color.NRGBA{themeRGB(255, 234, 149), themeRGB(206, 142, 32), themeRGB(188, 117, 16), themeRGB(229, 172, 51), themeRGB(255, 220, 122)}
	p := math.Max(0, math.Min(.999999, v)) * 4
	i := int(p)
	return themeMix(stops[i], stops[i+1], p-float64(i))
}
func themeSurface(w, h int, kind themeKind, hover bool) *image.NRGBA {
	if kind == themeBadge {
		return badgeSurface(w, h)
	}
	im := image.NewNRGBA(image.Rect(0, 0, w, h))
	if w < 2 || h < 2 {
		return im
	}
	cut, rim := 12., 5.5
	switch kind {
	case themeNav, themeNavActive:
		cut, rim = 18, 5
	case themeSelection:
		cut, rim = 7, 1.8
	case themeOutline, themeStat:
		cut, rim = 7, 3.5
	case themeSave, themeSaveHover:
		cut, rim = 15, 7
	}
	cut = math.Min(cut, float64(min(w, h))/2-1)
	var saveTexture image.Image
	if kind == themeSave || kind == themeSaveHover {
		saveTexture = saveArt("card")
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx := float64(min(x, w-1-x)) + .5
			dy := float64(min(y, h-1-y)) + .5
			d := math.Min(math.Min(dx, dy), (dx+dy-cut)/math.Sqrt2)

			if d <= -.5 {
				continue
			}
			v := float64(y) / float64(h-1)
			u := float64(x) / float64(w-1)
			var c color.NRGBA
			switch {
			case d < .7:
				c = themeRGB(91, 54, 10)
			case d < 1.7:
				c = themeRGB(255, 226, 139)
			case d < math.Min(2.7, rim):
				c = themeRGB(174, 112, 26)
			case d < math.Min(3.7, rim):
				c = themeRGB(255, 212, 102)
			case d < math.Min(4.7, rim):
				c = themeRGB(106, 64, 12)
			case d < rim:
				c = themeRGB(222, 172, 72)
			default:
				if kind == themeOutline {
					// Border only: no interior corner decorations.
					continue
				}
				grain := float64((x*73+y*151+x*y*17)%19) / 19
				pattern := math.Pow(math.Cos(float64(x+y)*.16)*math.Cos(float64(x-y)*.16), 8)
				switch kind {
				case themeNavActive:
					c = themeMetal(v)
					c = themeMix(c, themeRGB(255, 241, 175), .12*math.Exp(-math.Pow((u-.25)/.24, 2))+.025*grain)
				case themeSelection:
					c = themeMix(themeRGB(251, 222, 145), themeRGB(207, 154, 58), .18+.66*u+.1*v)
				case themeSave, themeSaveHover:
					// Retain the original approved gold texture, but draw the frame at a fixed pixel width.
					if saveTexture != nil {
						sb := saveTexture.Bounds()
						sx := sb.Min.X + 24 + int(u*float64(sb.Dx()-49))
						sy := sb.Min.Y + 16 + int(v*float64(sb.Dy()-33))
						c = color.NRGBAModel.Convert(saveTexture.At(sx, sy)).(color.NRGBA)
						c.A = 255
					} else {
						c = themeMix(themeRGB(73, 37, 8), themeRGB(157, 91, 16), .8*(1-v)+.05*grain)
					}
					if kind == themeSaveHover {
						c = themeMix(c, themeRGB(248, 190, 70), .10)
					}
				default:
					c = themeMix(themeRGB(8, 24, 16), themeRGB(28, 59, 33), .50*(1-v)+.10*math.Sin(u*math.Pi)+.035*grain+.025*pattern)
					if hover {
						c = themeMix(c, themeRGB(126, 150, 74), .18)
					}
				}
			}
			if hover && kind == themeNavActive {
				c = themeMix(c, themeRGB(255, 239, 175), .13)
			}

			if hover && kind == themeSelection {
				c = themeMix(c, themeRGB(255, 237, 164), .12)
			}
			if kind == themeNav || kind == themeNavActive {
				// Small cut-metal diamond end caps, confined to the bevel silhouette.
				ex := float64(min(x, w-1-x)) - 9
				ey := float64(y) - float64(h-1)/2
				dd := math.Abs(ex) + math.Abs(ey)*.72
				if dd < 6 && d > 1 {
					if dd > 4 {
						c = themeRGB(255, 222, 122)
					} else if dd > 2 {
						c = themeRGB(115, 68, 13)
					} else {
						c = themeRGB(240, 187, 66)
					}
				}
			}
			if d < .5 {
				c.A = uint8(math.Max(0, math.Min(255, (d+.5)*255)))
			}
			im.SetNRGBA(x, y, c)
		}
	}
	return im
}

// Center in a monitor's usable work area, including non-primary negative coordinates.
func centeredWindow(l, t, r, b, w, h int) (int, int, int, int) {
	w = min(w, max(1, r-l))
	h = min(h, max(1, b-t))
	return l + (r-l-w)/2, t + (b-t-h)/2, w, h
}
