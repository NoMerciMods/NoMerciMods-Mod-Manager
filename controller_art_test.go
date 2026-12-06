package main

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestControllerArtworkHitRegions(t *testing.T) {
	var art struct {
		Width, Height, Scale int
		Controls             []struct {
			I, X, Y, W, H int
			Sprites       []struct {
				File string
				X, Y int
			}
		}
	}
	raw, err := os.ReadFile("controller_art/layout.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &art); err != nil {
		t.Fatal(err)
	}
	if len(art.Controls) != 17 {
		t.Fatal("missing controls")
	}
	seen := map[int]bool{}
	for j, c := range art.Controls {
		if seen[c.I] || c.I < 0 || c.I > 16 || c.X < 0 || c.Y < 0 || c.W < 1 || c.H < 1 || c.X+c.W > art.Width || c.Y+c.H > art.Height {
			t.Fatalf("bad region %+v", c)
		}
		seen[c.I] = true
		for _, other := range art.Controls[:j] {
			if c.I < 16 && other.I < 16 && c.X < other.X+other.W && other.X < c.X+c.W && c.Y < other.Y+other.H && other.Y < c.Y+c.H {
				t.Fatalf("overlapping hit regions %d and %d", c.I, other.I)
			}
		}
		if len(c.Sprites) != 2 {
			t.Fatal("missing state")
		}
		for _, s := range c.Sprites {
			f, e := os.Open(filepath.Join("controller_art", s.File))
			if e != nil {
				t.Fatal(e)
			}
			im, e := png.DecodeConfig(f)
			f.Close()
			if e != nil || s.X < 0 || s.Y < 0 || s.X+im.Width > art.Width*art.Scale || s.Y+im.Height > art.Height*art.Scale {
				t.Fatalf("bad sprite %v %v", s, e)
			}
		}
	}
}

// A shoulder press must never paint the neighboring bumper or trigger.
func TestTiltedControllerShoulderMasks(t *testing.T) {
	var art struct {
		Width, Height, Scale int
		Controls             []struct {
			I, X, Y, W, H int
			Sprites       []struct {
				File string
				X, Y int
			}
		}
	}
	raw, err := os.ReadFile("controller_art/layout.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &art); err != nil {
		t.Fatal(err)
	}
	if art.Width*2 != art.Height*3 {
		t.Fatal("tilted artwork must retain its 3:2 aspect ratio")
	}
	occupancy := map[int]int{}
	count := 0
	for _, c := range art.Controls {
		if c.I < 4 || c.I > 7 {
			continue
		}
		count++
		s := c.Sprites[1]
		f, e := os.Open(filepath.Join("controller_art", s.File))
		if e != nil {
			t.Fatal(e)
		}
		im, e := png.Decode(f)
		f.Close()
		if e != nil {
			t.Fatal(e)
		}
		pixels := 0
		for y := 0; y < im.Bounds().Dy(); y++ {
			for x := 0; x < im.Bounds().Dx(); x++ {
				_, _, _, a := im.At(x, y).RGBA()
				if a < 32768 {
					continue
				}
				pixels++
				p := (s.Y+y)*art.Width*art.Scale + s.X + x
				if j, ok := occupancy[p]; ok {
					t.Fatalf("highlight overlap: %d and %d", j, c.I)
				}
				occupancy[p] = c.I
			}
		}
		if pixels < 1000 {
			t.Fatalf("shoulder %d has insufficient highlight coverage", c.I)
		}
	}
	if count != 4 {
		t.Fatal("missing shoulder controls")
	}
	l := controllerGeometry(1009, 86, 819, false)
	if l.ArtH != l.ArtW*2/3 {
		t.Fatal("incorrect rendered proportions")
	}
}
