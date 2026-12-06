package main

import "math"

const playGoldW, playGoldH = 496, 100

// goldButtonPixels renders a fixed, brushed-metal gold button. The lighting is
// intentionally static: the button has no animation, timer, or moving shine.
func goldButtonPixels(dst []byte) {
	if len(dst) != playGoldW*playGoldH*3 {
		return
	}
	clamp := func(v float64) byte { return byte(math.Max(0, math.Min(255, v))) }
	for y := 0; y < playGoldH; y++ {
		for x := 0; x < playGoldW; x++ {
			dx, dy := min(x, playGoldW-1-x), min(y, playGoldH-1-y)
			d := math.Min(float64(min(dx, dy)), float64(dx+dy-12)/math.Sqrt2)
			idx := (y*playGoldW + x) * 3
			if d < 0 {
				// Match the surrounding dark-green manager surface at clipped corners.
				dst[idx], dst[idx+1], dst[idx+2] = 20, 33, 23
				continue
			}

			var r, g, b float64
			switch {
			case d < 2:
				r, g, b = 75, 43, 9
			case d < 4:
				r, g, b = 255, 218, 120
			case d < 6:
				r, g, b = 147, 93, 22
			case d < 8:
				r, g, b = 239, 181, 62
			case d < 10:
				r, g, b = 105, 62, 12
			default:
				u := float64(x) / float64(playGoldW-1)
				v := float64(y) / float64(playGoldH-1)
				// Fixed, broad metallic reflections and a subtle brushed texture.
				vertical := 24*math.Cos(v*math.Pi*2) + 18*math.Exp(-math.Pow((v-.18)/.21, 2))
				horizontal := 7 * math.Cos((u-.18)*math.Pi*2)
				grain := float64((x*73+y*151+x*y*17)%23-11)*.55 + 2.2*math.Sin(float64(x+y*5)*.39)
				r = 190 + vertical + horizontal + grain
				g = 137 + vertical*.82 + horizontal*.72 + grain*.8
				b = 33 + vertical*.4 + horizontal*.28 + grain*.48

				// A stationary soft reflection gives the metal depth without motion.
				z := (float64(x) + .62*float64(y) - float64(playGoldW)*.38) / 52
				reflection := math.Exp(-z*z*.8) * .2
				r += (255 - r) * reflection
				g += (236 - g) * reflection
				b += (174 - b) * reflection
			}
			dst[idx], dst[idx+1], dst[idx+2] = clamp(b), clamp(g), clamp(r)
		}
	}
}
