package main

import (
	"image/png"
	"os"
	"testing"
)

func TestCenteredWindow(t *testing.T) {
	for _, c := range []struct{ l, t, r, b, w, h, x, y, ow, oh int }{{0, 0, 1920, 1040, 1280, 865, 320, 87, 1280, 865}, {-1920, 0, 0, 1040, 1280, 865, -1600, 87, 1280, 865}, {0, 40, 1024, 768, 1280, 865, 0, 40, 1024, 728}} {
		x, y, w, h := centeredWindow(c.l, c.t, c.r, c.b, c.w, c.h)
		if x != c.x || y != c.y || w != c.ow || h != c.oh {
			t.Fatalf("got %v", []int{x, y, w, h})
		}
	}
}
func TestThemeTransparentCornersAndHover(t *testing.T) {
	for _, c := range []struct {
		w, h int
		k    themeKind
	}{{185, 44, themeNav}, {185, 44, themeNavActive}, {94, 22, themeBadge}, {480, 580, themePanel}, {760, 192, themeSave}, {1300, 270, themeSave}} {
		a := themeSurface(c.w, c.h, c.k, false)
		b := themeSurface(c.w, c.h, c.k, true)
		for y := 0; y < c.h; y++ {
			for x := 0; x < c.w; x++ {
				if a.NRGBAAt(x, y).A != b.NRGBAAt(x, y).A {
					t.Fatalf("hover changed silhouette %v", c)
				}
			}
		}
		if a.NRGBAAt(0, 0).A != 0 || a.NRGBAAt(c.w/2, c.h/2).A != 255 {
			t.Fatal("bad transparency")
		}
	}
	for _, w := range []int{760, 980, 1300} {
		a := themeSurface(w, 192, themeSave, false)
		b := themeSurface(w, 192, themeSaveHover, false)
		for i := 3; i < len(a.Pix); i += 4 {
			if a.Pix[i] != b.Pix[i] {
				t.Fatal("save hover changed corner alignment")
			}
		}
	}
	a := themeSurface(1000, 280, themeOutline, false)
	if a.NRGBAAt(500, 140).A != 0 {
		t.Fatal("banner art would be obscured")
	}
}
func TestThemePreview(t *testing.T) {
	if os.Getenv("NMM_THEME_PREVIEW") != "1" {
		return
	}
	for _, c := range []struct {
		n    string
		w, h int
		k    themeKind
	}{{"nav", 185, 44, themeNav}, {"active", 185, 44, themeNavActive}, {"badge", 94, 22, themeBadge}, {"panel", 480, 580, themePanel}, {"selected", 450, 60, themeSelection}, {"save", 980, 220, themeSave}, {"save_hover", 980, 220, themeSaveHover}, {"stat", 325, 82, themeStat}} {
		f, e := os.Create("/tmp/nmm_" + c.n + ".png")
		if e != nil {
			t.Fatal(e)
		}
		if e = png.Encode(f, themeSurface(c.w, c.h, c.k, false)); e != nil {
			t.Fatal(e)
		}
		f.Close()
	}
}

func TestPlainThemeCorners(t *testing.T) {
	a := themeSurface(320, 82, themeOutline, false)
	for y := 9; y < 73; y++ {
		for x := 9; x < 311; x++ {
			if a.NRGBAAt(x, y).A != 0 {
				t.Fatalf("unexpected decoration at %d,%d", x, y)
			}
		}
	}
	b := themeSurface(320, 82, themeStat, false)
	for y := 10; y < 72; y++ {
		for x := 10; x < 310; x++ {
			c := b.NRGBAAt(x, y)
			if c.R > 85 || c.G > 100 {
				t.Fatalf("unexpected bright ornament at %d,%d", x, y)
			}
		}
	}
}

func TestBadgeCoverage(t *testing.T) {
	for _, w := range []int{92, 94, 112} {
		for _, h := range []int{22, 25} {
			b := themeSurface(w, h, themeBadge, false)
			partial := 0
			for y := 0; y < h; y++ {
				for x := 0; x < w; x++ {
					a := b.NRGBAAt(x, y).A
					if a != b.NRGBAAt(w-1-x, y).A || a != b.NRGBAAt(x, h-1-y).A {
						t.Fatal("asymmetric badge")
					}
					if a > 0 && a < 255 {
						partial++
					}
				}
			}
			if partial < 12 || b.NRGBAAt(w/2, h/2).A != 255 {
				t.Fatal("badge not antialiased")
			}
		}
	}
}
