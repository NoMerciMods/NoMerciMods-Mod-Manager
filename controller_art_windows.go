package main

import (
	"embed"
	"encoding/json"
	"image"
	imdraw "image/draw"
	"image/png"
	"math"
	"unsafe"
)

//go:embed controller_art/*.png controller_art/layout.json
var padArtFS embed.FS

type artSprite struct {
	File string
	X, Y int
}
type artControl struct {
	I, X, Y, W, H int
	Stick         bool
	Sprites       []artSprite
	images        [2]image.Image
}

var padArt struct {
	Width, Height, Scale int
	Controls             []artControl
}
var artBase, artFrame *image.RGBA
var artPixels []byte
var artInitialized bool
var artLast [6]int

func initPadArt() {
	if artInitialized {
		return
	}
	artInitialized = true
	raw, _ := padArtFS.ReadFile("controller_art/layout.json")
	if json.Unmarshal(raw, &padArt) != nil {
		return
	}
	read := func(name string) image.Image {
		f, e := padArtFS.Open("controller_art/" + name)
		if e != nil {
			return nil
		}
		defer f.Close()
		im, _ := png.Decode(f)
		return im
	}
	body := read("body.png")
	if body == nil {
		return
	}
	artBase = image.NewRGBA(body.Bounds())
	imdraw.Draw(artBase, artBase.Bounds(), body, body.Bounds().Min, imdraw.Src)
	artFrame = image.NewRGBA(body.Bounds())
	artPixels = make([]byte, len(artFrame.Pix))
	for i := range padArt.Controls {
		c := &padArt.Controls[i]
		for j, s := range c.Sprites {
			if j < 2 {
				c.images[j] = read(s.File)
			}
		}
	}
	artLast[0] = -1
}
func drawControllerArtwork(dc uintptr, x, y, w, h int) {
	initPadArt()
	if artBase == nil || w <= 0 || h <= 0 {
		return
	}
	// Stick movement is quantized at artwork pixel resolution, not at raw sensor resolution.
	axis := func(a, b int16) (int, int) {
		dx, dy := float64(a)/32768, float64(b)/32768
		m := math.Hypot(dx, dy)
		if m < float64(mapper.deadzone)/100 {
			return 0, 0
		}
		if m > 1 {
			dx /= m
			dy /= m
		}
		return int(dx * 23), -int(dy * 23)
	}
	lx, ly := axis(mapper.lx, mapper.ly)
	rx, ry := axis(mapper.rx, mapper.ry)
	if mapper.keyboard {
		a, b, c, d := keyboardAxes(controllerPreviewMask())
		lx, ly = axis(a, b)
		rx, ry = axis(c, d)
	}
	mapped := controllerPreviewMask()
	state := [6]int{int(mapped), lx, ly, rx, ry, mapper.deadzone}
	if state != artLast {
		copy(artFrame.Pix, artBase.Pix)
		for _, c := range padArt.Controls {
			j := 0
			if c.I < 16 && mapped&(1<<uint(c.I)) != 0 {
				j = 1
			}
			im := c.images[j]
			if im == nil {
				continue
			}
			sp := c.Sprites[j]
			dx, dy := 0, 0
			if c.I == 10 {
				dx, dy = lx, ly
			}
			if c.I == 11 {
				dx, dy = rx, ry
			}
			at := image.Pt(sp.X+dx, sp.Y+dy)
			imdraw.Draw(artFrame, image.Rectangle{Min: at, Max: at.Add(im.Bounds().Size())}, im, im.Bounds().Min, imdraw.Over)
		}
		for i := 0; i < len(artFrame.Pix); i += 4 {
			artPixels[i] = artFrame.Pix[i+2]
			artPixels[i+1] = artFrame.Pix[i+1]
			artPixels[i+2] = artFrame.Pix[i]
			artPixels[i+3] = 0
		}
		artLast = state
	}
	b := bmpHeader{Size: 40, Width: int32(artFrame.Bounds().Dx()), Height: -int32(artFrame.Bounds().Dy()), Planes: 1, BitCount: 32}
	call(gdi, "SetStretchBltMode", dc, 4)
	call(gdi, "SetBrushOrgEx", dc, 0, 0, 0)
	call(gdi, "StretchDIBits", dc, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, uintptr(b.Width), uintptr(-b.Height), uintptr(unsafe.Pointer(&artPixels[0])), uintptr(unsafe.Pointer(&b)), 0, 0x00CC0020)
	for _, c := range padArt.Controls {
		if c.I >= 16 {
			continue
		}
		i := c.I
		xx, yy := x+c.X*w/padArt.Width, y+c.Y*h/padArt.Height
		ww, hh := c.W*w/padArt.Width, c.H*h/padArt.Height
		hitAt(xx, yy, ww, hh, func() { controllerCapture(i) })
	}
}
