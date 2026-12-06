package main

import (
	"embed"
	"image"
	imdraw "image/draw"
	"image/png"
	"strconv"
	"strings"
)

//go:embed save_art/*.png
var saveArtFS embed.FS
var saveArtCache = map[string]image.Image{}

func saveArt(name string) image.Image {
	if a, ok := saveArtCache[name]; ok {
		return a
	}
	f, err := saveArtFS.Open("save_art/" + name + ".png")
	if err != nil {
		return nil
	}
	defer f.Close()
	a, _ := png.Decode(f)
	saveArtCache[name] = a
	return a
}

var questCache = map[[9]int8]image.Image{}

func questArtwork(flags [9]int8) image.Image {
	if a, ok := questCache[flags]; ok {
		return a
	}
	base := saveArt("quest_base")
	if base == nil {
		return nil
	}
	known := false
	for _, v := range flags {
		if v >= 0 {
			known = true
		}
	}
	if !known {
		return nil
	}
	out := image.NewRGBA(base.Bounds())
	imdraw.Draw(out, out.Bounds(), base, base.Bounds().Min, imdraw.Src)
	pos := []image.Point{{201, 82}, {201, 161}, {118, 206}, {35, 161}, {35, 82}, {118, 38}, {73, 119}, {118, 119}, {163, 119}}
	for i, p := range pos {
		index := i + 3
		if i >= 6 {
			index = i - 6
		}
		if flags[index] != 1 {
			continue
		}
		a := saveArt("quest_" + strconv.Itoa(i))
		if a == nil {
			continue
		}
		rect := image.Rect(p.X-23, p.Y-23, p.X+23, p.Y+23)
		imdraw.Draw(out, rect, a, a.Bounds().Min, imdraw.Over)
	}
	if len(questCache) > 128 {
		questCache = map[[9]int8]image.Image{}
	}
	questCache[flags] = out
	return out
}

type saveIconValue struct{ Icon, Value string }

func saveIconValues(s saveStats) []saveIconValue {
	var out []saveIconValue
	vals := map[string]string{}
	for _, l := range s.lines() {
		for _, v := range strings.Split(l, "  •  ") {
			for _, k := range []string{"Rupees", "Skulltulas", "Heart pieces", "Magic", "Songs"} {
				if strings.HasPrefix(v, k+" ") {
					vals[k] = strings.TrimPrefix(v, k+" ")
				}
			}
			if strings.Count(v, ":") == 2 {
				vals["Time"] = v
			}
		}
	}
	for _, k := range []struct{ key, icon string }{{"Rupees", "rupee"}, {"Skulltulas", "skull"}, {"Heart pieces", "piece"}, {"Magic", "magic"}, {"Songs", "ocarina"}, {"Time", "clock"}} {
		if v := vals[k.key]; v != "" {
			out = append(out, saveIconValue{k.icon, v})
		}
	}
	return out
}

// Scale premultiplied pixels with area sampling. Win32 AlphaBlend expects BGRA
// with color channels already multiplied by alpha, including fully clear edges.
func saveSpritePixels(im image.Image, w, h int) []byte {
	if im == nil || w < 1 || h < 1 {
		return nil
	}
	b := im.Bounds()
	if b.Empty() {
		return nil
	}
	out := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			x0, x1 := x*b.Dx()/w, (x+1)*b.Dx()/w
			y0, y1 := y*b.Dy()/h, (y+1)*b.Dy()/h
			if x1 <= x0 {
				x1 = x0 + 1
			}
			if y1 <= y0 {
				y1 = y0 + 1
			}
			var rr, gg, bb, aa uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					r, g, bv, a := im.At(b.Min.X+sx, b.Min.Y+sy).RGBA()
					rr += uint64(r)
					gg += uint64(g)
					bb += uint64(bv)
					aa += uint64(a)
				}
			}
			n := uint64((x1-x0)*(y1-y0)) * 257
			i := (y*w + x) * 4
			out[i] = byte(bb / n)
			out[i+1] = byte(gg / n)
			out[i+2] = byte(rr / n)
			out[i+3] = byte(aa / n)
		}
	}
	return out
}

// All cards share the same rest frame, irrespective of the active game.
const saveIconSize = 28

// Reserve enough room for a full twenty-heart game and all six statistics.
// The same dimensions are used by profile and individual save rows.
func saveCardColumns(w int) (iw, tw, qw, hearts, stats int) {
	iw = min(280, max(135, w*27/100))
	tw = w - 119 - iw - 20
	if tw >= 255 {
		qw = min(135, max(91, tw/4))
	}
	tw -= qw + 5
	hearts = min(10, max(1, tw/saveIconSize))
	stats = min(6, max(1, tw/100))
	if stats == 5 {
		stats = 4
	}
	return
}
func saveCardHeight(w int) int {
	_, _, _, hearts, stats := saveCardColumns(w)
	return max(192, 77+((20+hearts-1)/hearts)*saveIconSize+((6+stats-1)/stats)*saveIconSize+8)
}

func saveCardArtName(hovered bool) string {
	if hovered {
		return "card_hover"
	}
	return "card"
}
