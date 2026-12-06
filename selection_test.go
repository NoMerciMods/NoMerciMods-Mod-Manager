package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMenuBounds(t *testing.T) {
	for n := 0; n < 101; n++ {
		for v := 1; v <= 12; v++ {
			for o := -3; o < n+4; o++ {
				a, b := menuBounds(n, v, o)
				if a < 0 || a > b || b > n || b-a > v || b-a != min(n, v) {
					t.Fatalf("bad bounds: %d %d %d => %d %d", n, v, o, a, b)
				}
			}
		}
	}
}
func TestEmulatorTargets(t *testing.T) {
	r := t.TempDir()
	paths := []string{filepath.Join(r, "Lichii", "load", strings.ToUpper(ootTitleID)), filepath.Join(r, "Ryujinx", "mods", "contents", ootTitleID), filepath.Join(r, "Eden", "load", ootTitleID)}
	for _, p := range append(paths, filepath.Join(r, "Lichii", "load", "wrong-title"), filepath.Join(r, "Yuzu", "romfs")) {
		if err := os.MkdirAll(p, 0755); err != nil {
			t.Fatal(err)
		}
	}
	targets := emulatorTargets([]string{r, r, ""})
	if len(targets) != 3 {
		t.Fatalf("got %v", targets)
	}
	for _, v := range targets {
		if !strings.EqualFold(filepath.Base(v.Mods), ootTitleID) || v.Platform != "Emulator" || v.Exe != "" || v.Mods != v.Root {
			t.Fatal(v)
		}
		if targetLabel(v) == "Emulator" {
			t.Fatal("lost emulator label", v)
		}
	}
}
func TestSeparateSelection(t *testing.T) {
	e, _ := directFixture(t)
	old := managedTarget(e)
	d := t.TempDir()
	v, err := resolveTarget(d, "Emulator")
	if err != nil {
		t.Fatal(err)
	}
	if sameTarget(old, v) || !sameTarget(v, v) || sameTarget(v, Target{}) {
		t.Fatal("selection identity error")
	}
	if old.Mods != e.Profile.ModsDirectory {
		t.Fatal("Nightly path changed")
	}
	if _, err := resolveTarget(filepath.Join(d, "missing"), "Emulator"); err == nil {
		t.Fatal("accepted invalid folder")
	}
}
func TestHomeLayout(t *testing.T) {
	for w := 760; w <= 1800; w += 20 {
		for h := 520; h <= 1200; h += 20 {
			b := homeBannerHeight(w, h)
			if b < 130 || b > h-380 {
				t.Fatal(w, h, b)
			}
		}
	}
}

func TestSuppressCoveredModFolders(t *testing.T) {
	shared := filepath.Join(t.TempDir(), "Lichii", "load", ootTitleID)
	other := filepath.Join(t.TempDir(), "Eden", "load", ootTitleID)
	folder := Target{Platform: "Emulator", Root: shared, Mods: shared}
	a := folder
	a.Exe = filepath.Join(t.TempDir(), "lichii.exe")
	b := folder
	b.Exe = filepath.Join(t.TempDir(), "lichii.exe")
	fallback := Target{Platform: "Emulator", Root: other, Mods: other}
	native := Target{Platform: "Longshot", Root: shared, Mods: shared}
	for _, choices := range [][]Target{{folder, a, b, fallback, native}, {a, b, folder, fallback, native}} {
		got := suppressCoveredModFolders(choices)
		if len(got) != 4 || got[0] != a || got[1] != b || got[2] != fallback || got[3] != native {
			t.Fatalf("unexpected choices: %+v", got)
		}
	}
	if got := suppressCoveredModFolders([]Target{folder}); len(got) != 1 || got[0] != folder {
		t.Fatalf("lost unmatched fallback: %+v", got)
	}
}
