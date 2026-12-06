package main

import "testing"

func TestInstalledModLink(t *testing.T) {
	v := Mod{Name: "NoMerciMods_Ocarina_Autoplayer", Rel: "local~nomercimods_ocarina_autoplayer", Version: "1.0.0"}
	if installedSearchName(v) != "Ocarina Autoplayer" {
		t.Fatal(installedSearchName(v))
	}
	a := gbMod{ID: 42, Name: "Ocarina Autoplayer", Version: "2.0.0"}
	b := gbMod{ID: 43, Name: "Ocarina Autoplayer", Version: "2.0.0"}
	if x, ok := legacyGBLink(v, []gbMod{a, {ID: 44, Name: "Other"}}); !ok || x.ID != 42 {
		t.Fatal(x, ok)
	}
	if _, ok := legacyGBLink(v, []gbMod{a, b}); ok {
		t.Fatal("ambiguous link accepted")
	}
	if _, ok := legacyGBLink(v, []gbMod{{ID: 44, Name: "Other"}}); ok {
		t.Fatal("unrelated link accepted")
	}
	if installedLookupKey(v, gbReceipt{ID: 42}) != "id:42" {
		t.Fatal("receipt identity")
	}
}
func TestInstalledUpdateAvailability(t *testing.T) {
	v := Mod{Name: "Mod", Rel: "local~mod", Version: "1.0.0"}
	remote := gbMod{ID: 42, Version: "1.2.0"}
	for _, x := range []struct {
		r    gbReceipt
		want bool
	}{
		{gbReceipt{ID: 42, Version: "1.1.0"}, true},
		{gbReceipt{ID: 43, Version: "1.1.0"}, false},
		{gbReceipt{ID: 42, Version: "1.2.0"}, false},
		{gbReceipt{ID: 42, Version: "2.0.0"}, false},
		{gbReceipt{ID: 42}, false},
		{gbReceipt{}, false},
	} {
		if installedUpdateAvailable(v, x.r, remote) != x.want {
			t.Fatal(x)
		}
	}
}
func TestPartialHomeCardButtonClipping(t *testing.T) {
	// Buttons at a fixed offset remain visible exactly as long as any pixels
	// intersect the viewport, even when part of their enclosing row is outside.
	for y := -100; y <= 300; y++ {
		for _, offset := range []int{0, 12} {
			h := 56
			if offset == 12 {
				h = 32
			}
			a, b, ok := visibleSpan(y+offset, h, 0, 200)
			visiblePixels := 0
			for p := y + offset; p < y+offset+h; p++ {
				if p >= 0 && p < 200 {
					visiblePixels++
				}
			}
			if ok != (visiblePixels > 0) || (ok && b-a != visiblePixels) {
				t.Fatalf("y=%d offset=%d %d..%d visible=%t pixels=%d", y, offset, a, b, ok, visiblePixels)
			}
		}
	}
}
