package main

import "testing"

func TestSaveCardTransparentChamfers(t *testing.T) {
	rest, hover := saveArt("card"), saveArt("card_hover")
	if rest.Bounds() != hover.Bounds() {
		t.Fatal("frame dimensions differ")
	}
	b := rest.Bounds()
	clear := 0
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			_, _, _, a := rest.At(x, y).RGBA()
			_, _, _, ha := hover.At(x, y).RGBA()
			if a != ha {
				t.Fatalf("hover changes silhouette at %d,%d", x, y)
			}
			if a == 0 {
				clear++
			}
		}
	}
	if clear < 100 {
		t.Fatal("missing transparent chamfers")
	}
	for _, wh := range [][2]int{{760, 192}, {980, 192}, {1300, 192}} {
		for _, im := range []string{"card", "card_hover"} {
			pix := saveSpritePixels(saveArt(im), wh[0], wh[1])
			w, h := wh[0], wh[1]
			for _, p := range []int{0, w - 1, (h - 1) * w, h*w - 1} {
				if pix[p*4+3] != 0 {
					t.Fatalf("%s opaque scaled corner", im)
				}
			}
			if pix[((h/2)*w+w/2)*4+3] != 255 {
				t.Fatal("interior not opaque")
			}
		}
	}
}
func TestSaveCardLargeIconLayout(t *testing.T) {
	for _, w := range []int{730, 780, 980, 1200, 1600} {
		_, tw, _, hc, sc := saveCardColumns(w)
		h := saveCardHeight(w)
		start := 77 + ((20+hc-1)/hc)*saveIconSize
		end := start + ((6+sc-1)/sc)*saveIconSize
		if end > h-8 || hc*saveIconSize > tw || tw/sc < saveIconSize+5 {
			t.Fatalf("layout overflows at %d", w)
		}
	}
}
