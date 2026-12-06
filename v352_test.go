package main

import (
	"image"
	"image/color"
	"testing"
)

func TestSaveTransparentIconSize(t *testing.T) {
	for _, name := range []string{"rupee", "skull", "piece", "magic", "ocarina", "clock", "heart", "heart_empty", "heart_1", "heart_2", "heart_3"} {
		im := saveArt(name)
		if im == nil || im.Bounds().Dx() != 64 || im.Bounds().Dy() != 64 {
			t.Fatalf("%s inconsistent size", name)
		}
		for _, p := range []image.Point{{0, 0}, {63, 0}, {0, 63}, {63, 63}} {
			_, _, _, a := im.At(p.X, p.Y).RGBA()
			if a != 0 {
				t.Fatalf("%s opaque corner", name)
			}
		}
		px := saveSpritePixels(im, 20, 20)
		if len(px) != 1600 || px[3] != 0 || px[len(px)-1] != 0 {
			t.Fatalf("%s invalid display sprite", name)
		}
		visible := false
		for i := 0; i < len(px); i += 4 {
			a := px[i+3]
			if px[i] > a || px[i+1] > a || px[i+2] > a {
				t.Fatalf("%s non-premultiplied", name)
			}
			visible = visible || a > 200
		}
		if !visible {
			t.Fatalf("%s missing", name)
		}
	}
}
func TestSaveSpriteAlphaScaling(t *testing.T) {
	im := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	im.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	px := saveSpritePixels(im, 1, 1)
	if len(px) != 4 || px[0] != 0 || px[1] != 0 || px[2] != 63 || px[3] != 63 {
		t.Fatal(px)
	}
}
func TestSaveQuestIndependentSlots(t *testing.T) {
	empty := questArtwork([9]int8{})
	if empty == nil || empty.Bounds().Dx() < 200 || empty.Bounds().Dy() < 200 {
		t.Fatal("low resolution emblem")
	}
	_, _, _, a := empty.At(0, 0).RGBA()
	if a != 0 {
		t.Fatal("opaque emblem corner")
	}
	centers := []image.Point{{73, 119}, {118, 119}, {163, 119}, {201, 82}, {201, 161}, {118, 206}, {35, 161}, {35, 82}, {118, 38}}
	for i, p := range centers {
		f := [9]int8{}
		f[i] = 1
		got := questArtwork(f)
		changed := false
		for y := 0; y < empty.Bounds().Dy(); y++ {
			for x := 0; x < empty.Bounds().Dx(); x++ {
				r, g, b, a := empty.At(x, y).RGBA()
				r2, g2, b2, a2 := got.At(x, y).RGBA()
				if r == r2 && g == g2 && b == b2 && a == a2 {
					continue
				}
				changed = true
				if x < p.X-23 || x >= p.X+23 || y < p.Y-23 || y >= p.Y+23 {
					t.Fatalf("quest flag %d changed unrelated area", i)
				}
			}
		}
		if !changed {
			t.Fatalf("quest flag %d invisible", i)
		}
	}
}
