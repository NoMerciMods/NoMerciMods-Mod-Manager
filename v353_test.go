package main

import (
	"bytes"
	"testing"
)

func TestSaveVisibleIconScale(t *testing.T) {
	for _, n := range []string{"rupee", "skull", "piece", "magic", "ocarina", "clock", "heart", "heart_empty", "heart_1", "heart_2", "heart_3"} {
		px := saveSpritePixels(saveArt(n), saveIconSize, saveIconSize)
		minX, minY, maxX, maxY := saveIconSize, saveIconSize, -1, -1
		for y := 0; y < saveIconSize; y++ {
			for x := 0; x < saveIconSize; x++ {
				if px[(y*saveIconSize+x)*4+3] > 96 {
					minX = min(minX, x)
					minY = min(minY, y)
					maxX = max(maxX, x)
					maxY = max(maxY, y)
				}
			}
		}
		d := max(maxX-minX+1, maxY-minY+1)
		if d < 23 || d > 27 {
			t.Fatalf("%s visible size %d", n, d)
		}
	}
}
func TestSaveCommonGoldFrame(t *testing.T) {
	a, _ := saveArtFS.ReadFile("save_art/" + saveCardArtName(false) + ".png")
	b, _ := saveArtFS.ReadFile("save_art/card_selected.png")
	c, _ := saveArtFS.ReadFile("save_art/" + saveCardArtName(true) + ".png")
	if len(a) == 0 || !bytes.Equal(a, b) || len(c) == 0 || bytes.Equal(a, c) {
		t.Fatal("expected common bright rest frame and distinct hover frame")
	}
}
