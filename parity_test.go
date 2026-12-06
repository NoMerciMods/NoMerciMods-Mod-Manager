package main

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func emFixture(t *testing.T) Target {
	t.Helper()
	d := filepath.Join(t.TempDir(), ootTitleID)
	if e := os.Mkdir(d, 0700); e != nil {
		t.Fatal(e)
	}
	v, e := resolveTarget(d, "Emulator")
	if e != nil {
		t.Fatal(e)
	}
	return v
}

const patch32 = "IPS32\x00\x00\x00\x10\x00\x01\x42EEOF"

func TestParityIPS(t *testing.T) {
	for _, v := range []struct {
		name, s string
		ok      bool
	}{{"ips32", patch32, true}, {"ips", "PATCH\x00\x00\x10\x00\x01\x42EOF", true}, {"rle", "IPS32\x00\x00\x00\x10\x00\x00\x00\x02\x42EEOF", true}, {"empty", "IPS32EEOF", false}, {"truncated", patch32[:len(patch32)-1], false}, {"bad length", "IPS32\x00\x00\x00\x10\xff\xff\x42EEOF", false}, {"no header", "invalid", false}} {
		t.Run(v.name, func(t *testing.T) {
			if validIPS([]byte(v.s)) != v.ok {
				t.Fatal(v.name)
			}
		})
	}
}
func TestParityEmulatorLifecycle(t *testing.T) {
	target := emFixture(t)
	src := filepath.Join(t.TempDir(), "Autoplayer")
	nightPut(t, filepath.Join(src, "romfs", "a"), "old")
	nightPut(t, filepath.Join(src, "exefs", "build.ips"), patch32)
	n, e := target.install(src, nil)
	if e != nil || n != "Autoplayer" {
		t.Fatal(n, e)
	}
	scanOne := func() Mod {
		m, e := scan(target)
		if e != nil || len(m) != 1 {
			t.Fatal(m, e)
		}
		return m[0]
	}
	m := scanOne()
	if !m.Managed || !m.Enabled || m.Kind != "ExeFS / RomFS" {
		t.Fatal(m)
	}
	if e = saveAlias(target.Mods, m.Rel, "Auto play"); e != nil {
		t.Fatal(e)
	}
	if e = saveGBReceipt(target.Mods, gbReceipt{ID: 42, Rel: m.Rel, Version: "1.0"}); e != nil {
		t.Fatal(e)
	}
	if e = target.toggle(m); e != nil {
		t.Fatal(e)
	}
	m = scanOne()
	if m.Enabled || exists(filepath.Join(target.Mods, m.Rel)) || !exists(filepath.Join(target.disabledRoot(), m.Rel, "exefs", "build.ips")) {
		t.Fatal(m)
	}
	nightPut(t, filepath.Join(src, "romfs", "a"), "new")
	if _, e = target.install(src, &m); e != nil {
		t.Fatal(e)
	}
	m = scanOne()
	if m.Enabled {
		t.Fatal("update reenabled mod")
	}
	b, e := os.ReadFile(filepath.Join(target.modPath(m), "romfs", "a"))
	if e != nil || string(b) != "new" {
		t.Fatal(string(b), e)
	}
	if e = target.toggle(m); e != nil {
		t.Fatal(e)
	}
	m = scanOne()
	if !m.Enabled || m.Rel != "Autoplayer" {
		t.Fatal(m)
	}
	a, _ := readAliases(target.Mods)
	r, _ := readGBReceipts(target.Mods)
	if a[m.Rel] != "Auto play" || r[m.Rel].ID != 42 {
		t.Fatal(a, r)
	}
	if e = target.toggle(m); e != nil {
		t.Fatal(e)
	}
	m = scanOne()
	backup, e := target.archive(m)
	if e != nil {
		t.Fatal(e)
	}
	if rows, e := scan(target); e != nil || len(rows) != 0 {
		t.Fatal(rows, e)
	}
	if e = target.restore(backup); e != nil {
		t.Fatal(e)
	}
	if scanOne().Enabled {
		t.Fatal("restore enabled a disabled backup")
	}
}
func TestParityEmulatorInvalidPackages(t *testing.T) {
	for _, v := range []struct{ file, data string }{{"exefs/subsdk9", "code"}, {"exefs/invalid.ips", "broken"}, {"cheats/test.txt", "x"}, {"romfs/install.exe", "x"}} {
		t.Run(v.file, func(t *testing.T) {
			target := emFixture(t)
			src := t.TempDir()
			nightPut(t, filepath.Join(src, "romfs", "file"), "valid")
			nightPut(t, filepath.Join(src, v.file), v.data)
			if _, e := target.install(src, nil); e == nil {
				t.Fatal("accepted invalid package")
			}
			if m, e := scan(target); e != nil || len(m) != 0 {
				t.Fatal(m, e)
			}
		})
	}
}
func TestParityEmulatorZipAndVariants(t *testing.T) {
	target := emFixture(t)
	z := filepath.Join(t.TempDir(), "variants.zip")
	variantZip(t, z, map[string]string{"First/romfs/a": "x", "Second/exefs/build.ips": patch32})
	p, c, _, e := prepareVariantFor(z, func(v []packageVariant) int {
		if len(v) != 2 || v[1].Unavailable != "" {
			t.Fatal(v)
		}
		return 1
	}, "Emulator")
	if e != nil {
		t.Fatal(e)
	}
	defer c()
	if _, e = target.install(p, nil); e != nil {
		t.Fatal(e)
	}
	m, e := scan(target)
	if e != nil || len(m) != 1 || m[0].Kind != "ExeFS / RomFS" {
		t.Fatal(m, e)
	}
}
func TestParityEmulatorCollision(t *testing.T) {
	v := emFixture(t)
	nightPut(t, filepath.Join(v.Mods, "A", "romfs", "a"), "a")
	m, _ := scan(v)
	if e := v.toggle(m[0]); e != nil {
		t.Fatal(e)
	}
	nightPut(t, filepath.Join(v.Mods, "A", "romfs", "a"), "b")
	if _, e := scan(v); e == nil {
		t.Fatal("duplicate ID accepted")
	}
}
func TestParityGIF(t *testing.T) {
	p := color.Palette{color.Black, color.RGBA{255, 0, 0, 255}, color.RGBA{0, 255, 0, 255}}
	a := image.NewPaletted(image.Rect(0, 0, 2, 2), p)
	b := image.NewPaletted(a.Bounds(), p)
	for i := range a.Pix {
		a.Pix[i] = 1
		b.Pix[i] = 2
	}
	var buf bytes.Buffer
	if e := gif.EncodeAll(&buf, &gif.GIF{Image: []*image.Paletted{a, b}, Delay: []int{10, 20}, LoopCount: 0}); e != nil {
		t.Fatal(e)
	}
	anim := decodeAnimation(buf.Bytes())
	if len(anim.Frames) != 2 || anim.Duration != 300*time.Millisecond {
		t.Fatal(anim)
	}
	if anim.frame(50 * time.Millisecond).Data[2] != 255 || anim.frame(150 * time.Millisecond).Data[1] != 255 || anim.frame(350 * time.Millisecond).Data[2] != 255 {
		t.Fatal("incorrect frame")
	}
	if boundedGIF(buf.Bytes()[:12]) {
		t.Fatal("accepted truncated header")
	}
}
func TestParityLaunchArgs(t *testing.T) {
	d := t.TempDir()
	exe := filepath.Join(d, "emulator.exe")
	game := filepath.Join(d, "Ocarina of Time.nsp")
	nightPut(t, exe, "test")
	nightPut(t, game, "test")
	e := emulatorLaunch{exe, game, "-g"}
	args, err := e.args()
	if err != nil || len(args) != 2 || args[1] != game {
		t.Fatal(args, err)
	}
	e.Mode = "unknown"
	if _, err = e.args(); err == nil {
		t.Fatal("accepted unknown syntax")
	}
}
func TestParityVariantMatch(t *testing.T) {
	vs := []packageVariant{{Label: "new.zip / Normal"}, {Label: "new.zip / No HUD"}}
	if findRecordedVariant(vs, variantIdentity("old.zip / No HUD")) != 1 {
		t.Fatal("no match")
	}
	vs = append(vs, packageVariant{Label: "other.zip / No HUD"})
	if findRecordedVariant(vs, "no hud") != -1 {
		t.Fatal("ambiguous match")
	}
	vs[2].Unavailable = "blocked"
	if findRecordedVariant(vs, "no hud") != 1 {
		t.Fatal("unavailable match not ignored")
	}
}
func TestParityRank(t *testing.T) {
	a, b, c := 3, 30, 10
	rows := []gbMod{{ID: 1, Downloads: &a}, {ID: 2, Downloads: &b}, {ID: 3}, {ID: 4, Downloads: &c}}
	if rankOrdered(rows, "MostDownloaded") {
		t.Fatal("false order")
	}
	r := rankCatalog(rows, "MostDownloaded")
	if r[0].ID != 2 || r[1].ID != 4 || r[2].ID != 1 || r[3].ID != 3 || !rankOrdered(r, "MostDownloaded") {
		t.Fatal(r)
	}
}
func TestParityChangedVariantRequiresConfirmation(t *testing.T) {
	z := filepath.Join(t.TempDir(), "updated.zip")
	variantZip(t, z, map[string]string{"Different/romfs/a": "x"})
	called := false
	var id string
	_, c, _, e := prepareVariantRecorded(z, func(v []packageVariant) int { called = true; return -1 }, "Emulator", &id, "old variant")
	defer c()
	if !called || e != errVariantCancelled {
		t.Fatal(called, e)
	}
}
func TestParityGalleryOriginals(t *testing.T) {
	var m gbMod
	m.Media.Images = []gbImage{{Base: "https://images.gamebanana.com/img/ss/mods", File: "one.gif", Small: "still.png", Medium: "still530.png"}, {Base: "https://images.gamebanana.com/img/ss/mods", File: "two.png", Medium: "two530.png"}}
	a, b := m.galleryURLs(), m.originalGalleryURLs()
	if len(a) != 2 || len(b) != 2 || a[0] != b[0] || a[1] == b[1] {
		t.Fatal(a, b)
	}
}
